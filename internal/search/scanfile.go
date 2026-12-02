package search

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	encPlain = iota
	encUTF16LE
	encUTF16BE
)

// searchFile busca la consulta dentro de un archivo, línea por línea. El búfer de
// línea crece hasta el archivo más largo: MaxFileSize lo acota.
func searchFile(ctx context.Context, spec Spec, finder *matcher, tracker *Tracker) (out outcome) {
	tracker.current.Store(&spec.Path)
	defer tracker.done.Add(1)

	path := spec.Path
	if !strings.HasPrefix(path, `\\`) {
		// El índice puede traer rutas más largas que el límite clásico de Windows.
		path = `\\?\` + path
	}
	file, err := os.Open(path)
	if err != nil {
		return outcome{err: err}
	}
	defer file.Close()

	report := FileMatches{Path: spec.Path, Size: spec.Size, Hits: []Hit{}}
	var (
		line         []byte
		lineNo       int
		enc          = encPlain
		encodingDone bool
		probeLeft    = probeLen
		haveCarry    bool
		carry        byte
	)
	chunk := make([]byte, chunkLen)

	// process recibe una línea completa, sin el salto, ya decodificada.
	process := func(raw []byte) {
		lineNo++
		if len(raw) > 0 && raw[len(raw)-1] == '\r' {
			raw = raw[:len(raw)-1]
		}
		if len(raw) == 0 {
			return
		}
		report.Count += finder.scan(raw, lineNo, &report.Hits)
	}

	for {
		if ctx.Err() != nil {
			return outcome{aborted: true, bytes: out.bytes}
		}
		n, err := file.Read(chunk)
		if n > 0 {
			out.bytes += int64(n)
			tracker.bytes.Add(int64(n))
			data := chunk[:n]
			if !encodingDone {
				// Un primer Read corto no deja conocer el BOM; como os.File sobre
				// un archivo regular entrega el búfer completo, esto basta.
				encodingDone = true
				var skip int
				skip, enc = detectBOM(data)
				data = data[min(skip, len(data)):]
			}
			if enc == encPlain && probeLeft > 0 {
				probed := data[:min(len(data), probeLeft)]
				probeLeft -= len(probed)
				if bytes.IndexByte(probed, 0) >= 0 {
					// Bytes nulos donde el texto no los pone: es binario.
					return outcome{binary: true, bytes: out.bytes}
				}
			}
			if enc != encPlain {
				data = decodeUTF16(data, enc == encUTF16BE, &haveCarry, &carry)
			}
			line = append(line, data...)
			for {
				idx := bytes.IndexByte(line, '\n')
				if idx < 0 {
					break
				}
				process(line[:idx])
				line = line[idx+1:]
			}
		}
		if err == io.EOF {
			if len(line) > 0 {
				process(line)
			}
			break
		}
		if err != nil {
			return outcome{err: err, bytes: out.bytes}
		}
	}
	out.found = report.Count > 0
	out.file = report
	return out
}

// detectBOM lee el BOM del inicio del bloque. Un UTF-16 sin BOM se cae en el
// sondeo de binarios por sus bytes nulos: es un límite conocido.
func detectBOM(data []byte) (skip, enc int) {
	switch {
	case len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF:
		return 3, encPlain
	case len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE:
		// UTF-32 LE comparte el BOM; es tan raro que se lee como UTF-16.
		return 2, encUTF16LE
	case len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF:
		return 2, encUTF16BE
	}
	return 0, encPlain
}

// decodeUTF16 convierte un bloque UTF-16 a UTF-8. El byte sobrante de un bloque
// impar viaja al siguiente; una pareja de surrogates que se corta justo en la
// frontera del bloque se pierde, y eso es un límite conocido.
func decodeUTF16(data []byte, bigEndian bool, haveCarry *bool, carry *byte) []byte {
	if *haveCarry {
		data = append([]byte{*carry}, data...)
		*haveCarry = false
	}
	if len(data)%2 == 1 {
		*carry = data[len(data)-1]
		*haveCarry = true
		data = data[:len(data)-1]
	}
	out := make([]byte, 0, len(data)/2*3)
	for i := 0; i < len(data); i += 2 {
		var unit rune
		if bigEndian {
			unit = rune(uint16(data[i])<<8 | uint16(data[i+1]))
		} else {
			unit = rune(uint16(data[i+1])<<8 | uint16(data[i]))
		}
		if !utf16.IsSurrogate(unit) {
			out = utf8.AppendRune(out, unit)
			continue
		}
		if i+3 < len(data) {
			var next rune
			if bigEndian {
				next = rune(uint16(data[i+2])<<8 | uint16(data[i+3]))
			} else {
				next = rune(uint16(data[i+3])<<8 | uint16(data[i+2]))
			}
			if combined := utf16.DecodeRune(unit, next); combined != utf8.RuneError {
				out = utf8.AppendRune(out, combined)
				i += 2
				continue
			}
		}
		out = utf8.AppendRune(out, utf8.RuneError)
	}
	return out
}

// matcher busca la consulta en líneas ya decodificadas, sin distinguir mayúsculas.
// El pliegue es completo cuando la consulta trae acentos u otros signos; si no,
// usa un pliegue ASCII más rápido que respeta los byte offsets de la línea original.
type matcher struct {
	queryASCII  bool
	foldedQuery []byte
	lowerQuery  string
	scratch     []byte
}

func newMatcher(query string) *matcher {
	folded, nonASCII := asciiFold(nil, []byte(query))
	m := &matcher{queryASCII: !nonASCII, foldedQuery: folded}
	if nonASCII {
		m.lowerQuery = strings.ToLower(query)
	}
	return m
}

// scan cuenta las coincidencias en una línea y guarda en hits las primeras,
// con su fragmento de línea.
func (m *matcher) scan(line []byte, lineNo int, hits *[]Hit) int64 {
	var total int64
	if m.queryASCII {
		needle := m.foldedQuery
		if len(needle) == 0 {
			return 0
		}
		hay, _ := asciiFold(m.scratch, line)
		for i := 0; ; {
			idx := bytes.Index(hay[i:], needle)
			if idx < 0 {
				break
			}
			total++
			if len(*hits) < MaxHitsPerFile {
				*hits = append(*hits, Hit{Line: lineNo, Preview: previewAt(line, i+idx, len(needle))})
			}
			i = i + idx + len(needle)
		}
		return total
	}
	if m.lowerQuery == "" {
		return 0
	}
	// Con acentos u otros signos en la consulta, los offsets viven en la línea
	// minúscula: el fragmento sale de ahí, ya en minúsculas.
	hay := strings.ToLower(string(line))
	for i := 0; ; {
		idx := strings.Index(hay[i:], m.lowerQuery)
		if idx < 0 {
			break
		}
		total++
		if len(*hits) < MaxHitsPerFile {
			*hits = append(*hits, Hit{Line: lineNo, Preview: previewAt([]byte(hay), i+idx, len(m.lowerQuery))})
		}
		i = i + idx + len(m.lowerQuery)
	}
	return total
}

// previewAt recorta el texto alrededor de una coincidencia, a frontera de runes,
// con puntos suspensivos cuando el fragmento quedó recortado.
func previewAt(text []byte, at, needleLen int) string {
	start := max(0, at-40)
	end := min(len(text), at+needleLen+120)
	for start > 0 && text[start]&0xC0 == 0x80 {
		start--
	}
	for end < len(text) && text[end]&0xC0 == 0x80 {
		end++
	}
	preview := string(text[start:end])
	if start > 0 {
		preview = "…" + preview
	}
	if end < len(text) {
		preview += "…"
	}
	if runes := []rune(preview); len(runes) > previewLen {
		preview = string(runes[:previewLen])
	}
	return preview
}

// asciiFold escribe en dst una copia de s con las mayúsculas ASCII en minúsculas,
// sin tocar acentos ni otros signos. Devuelve el búfer y si s quedó fuera del
// ASCII: en ese caso el pliegue no es completo y quien compara debe decidir qué hacer.
func asciiFold(dst []byte, s []byte) ([]byte, bool) {
	dst = dst[:0]
	nonASCII := false
	for _, c := range s {
		if c >= utf8.RuneSelf {
			nonASCII = true
		} else if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		dst = append(dst, c)
	}
	return dst, nonASCII
}
