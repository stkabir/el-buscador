package search

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func writeBytes(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeText(t *testing.T, path, content string) {
	t.Helper()
	writeBytes(t, path, []byte(content))
}

// specStat manda el archivo con el tamaño real del disco.
func specStat(t *testing.T, path string) Spec {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return Spec{Path: path, Size: info.Size()}
}

func run(t *testing.T, query string, specs []Spec, options Options) Report {
	t.Helper()
	if options.Query == "" {
		options.Query = query
	}
	report, err := Search(context.Background(), specs, options, nil)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func utf16LE(s string) []byte {
	out := []byte{0xFF, 0xFE}
	for _, unit := range utf16.Encode([]rune(s)) {
		out = append(out, byte(unit), byte(unit>>8))
	}
	return out
}

func utf16BE(s string) []byte {
	out := []byte{0xFE, 0xFF}
	for _, unit := range utf16.Encode([]rune(s)) {
		out = append(out, byte(unit>>8), byte(unit))
	}
	return out
}

func TestSearchFindsCaseInsensitiveUTF8(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "notas.txt")
	writeText(t, path, "hola mundo\nsegunda línea con HOLA adentro\nsin nada aquí\n")
	// Dos coincidencias en la misma línea: el índice de búsqueda debe avanzar.
	sameLine := filepath.Join(root, "repetido.txt")
	writeText(t, sameLine, "dime hola y HOLA otra vez\n")

	report := run(t, "hola", []Spec{specStat(t, path), specStat(t, sameLine)}, Options{})
	if len(report.Matches) != 2 {
		t.Fatalf("archivos = %d, quiero 2", len(report.Matches))
	}
	for _, match := range report.Matches {
		if strings.HasSuffix(match.Path, "repetido.txt") {
			if match.Count != 2 {
				t.Fatalf("en la misma línea: %d, quiero 2", match.Count)
			}
			if match.Hits[0].Preview != "dime hola y HOLA otra vez" || match.Hits[1].Preview != "dime hola y HOLA otra vez" {
				t.Fatalf("previews: %q y %q", match.Hits[0].Preview, match.Hits[1].Preview)
			}
		}
	}
	if report.TotalHits != 4 {
		t.Fatalf("TotalHits = %d, quiero 4", report.TotalHits)
	}
	match := func() FileMatches {
		for _, item := range report.Matches {
			if strings.HasSuffix(item.Path, "notas.txt") {
				return item
			}
		}
		t.Fatal("faltó notas.txt")
		return FileMatches{}
	}()
	if match.Count != 2 {
		t.Fatalf("coincidencias = %d, quiero 2", match.Count)
	}
	if len(match.Hits) != 2 {
		t.Fatalf("fragments = %d, quiero 2", len(match.Hits))
	}
	if match.Hits[0].Line != 1 || match.Hits[1].Line != 2 {
		t.Fatalf("líneas = %d y %d", match.Hits[0].Line, match.Hits[1].Line)
	}
	if match.Hits[0].Preview != "hola mundo" {
		t.Fatalf("preview = %q", match.Hits[0].Preview)
	}
	if !strings.Contains(match.Hits[1].Preview, "HOLA") {
		t.Fatalf("preview de la segunda = %q", match.Hits[1].Preview)
	}
	if report.FilesSearched != 2 || report.TotalHits != 4 || report.Truncated || report.Canceled {
		t.Fatalf("reporte: %+v", report)
	}
}

func TestSearchSkipsByReason(t *testing.T) {
	root := t.TempDir()
	cloud := filepath.Join(root, "nube.txt")
	writeText(t, cloud, "hola")
	big := filepath.Join(root, "grande.txt")
	writeText(t, big, strings.Repeat("hola ", 100))
	bin := filepath.Join(root, "prog.bin")
	writeBytes(t, bin, append([]byte("comienzo de "), make([]byte, 64)...))
	bin2 := filepath.Join(root, "prog.exe")
	writeBytes(t, bin2, []byte("MZ\x00\x00 hola"))

	report := run(t, "hola", []Spec{
		{Path: cloud, Size: 4, CloudOnly: true},
		{Path: big, Size: 500, CloudOnly: false},
		specStat(t, bin),
		specStat(t, bin2),
	}, Options{MaxFileSize: 100})
	if report.SkippedCloud != 1 || report.SkippedTooBig != 1 {
		t.Fatalf("saltos: %+v", report)
	}
	// Sin extensión de texto, los binarios no se abren por extensión.
	if report.SkippedWrongExt != 2 {
		t.Fatalf("por extensión: %+v", report)
	}
	if len(report.Matches) != 0 || report.FilesSearched != 0 {
		t.Fatalf("no debía revisar nada: %+v", report)
	}

	// Con AnyFile sí se abren, y el sondeo los deja fuera por binarios.
	report = run(t, "hola", []Spec{specStat(t, bin), specStat(t, bin2)}, Options{AnyFile: true})
	if report.SkippedBinary != 2 || report.FilesSearched != 0 {
		t.Fatalf("binarios: %+v", report)
	}

	// Con extensión a medida sí entra el .bin… pero el sondeo lo salta igual,
	// porque su contenido trae bytes nulos.
	binClean := filepath.Join(root, "dato.bin")
	writeText(t, binClean, "hola en binario")
	report = run(t, "hola", []Spec{specStat(t, binClean)}, Options{Exts: []string{"bin"}})
	if len(report.Matches) != 1 || report.Matches[0].Count != 1 {
		t.Fatalf("extensión a medida: %+v", report)
	}
}

func TestSearchReadsUTF16WithBOM(t *testing.T) {
	root := t.TempDir()
	le := filepath.Join(root, "unicode-le.txt")
	writeBytes(t, le, utf16LE("año: hola\r\nsegunda: HOLA\r\n"))
	be := filepath.Join(root, "unicode-be.txt")
	writeBytes(t, be, utf16BE("año: hola\n"))

	report := run(t, "hola", []Spec{specStat(t, le), specStat(t, be)}, Options{})
	if len(report.Matches) != 2 {
		t.Fatalf("archivos = %d, quiero 2: %+v", len(report.Matches), report)
	}
	for _, match := range report.Matches {
		if strings.HasSuffix(match.Path, "unicode-le.txt") {
			if match.Count != 2 || match.Hits[0].Line != 1 || match.Hits[1].Line != 2 {
				t.Fatalf("LE: %+v", match)
			}
		} else {
			if match.Count != 1 {
				t.Fatalf("BE: %+v", match)
			}
		}
	}
	// La consulta con acento también funciona sobre UTF-16 decodificado.
	report = run(t, "año", []Spec{specStat(t, le)}, Options{})
	if len(report.Matches) != 1 || report.Matches[0].Count != 1 {
		t.Fatalf("con acento: %+v", report)
	}
}

func TestSearchMatchesAcrossChunks(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "grande.log")
	// La consulta cruza la frontera del bloque de 1 MB.
	padding := strings.Repeat("a", chunkLen-3)
	writeText(t, path, padding+"XBuscadorY"+padding)

	report := run(t, "xbuscadory", []Spec{specStat(t, path)}, Options{})
	if len(report.Matches) != 1 || report.Matches[0].Count != 1 {
		t.Fatalf("cruce de bloque: %+v", report)
	}
	preview := report.Matches[0].Hits[0].Preview
	if !strings.Contains(preview, "XBuscadorY") {
		t.Fatalf("preview = %q", preview)
	}
	if report.Matches[0].Hits[0].Line != 1 {
		t.Fatalf("línea = %d, quiero 1", report.Matches[0].Hits[0].Line)
	}
}

func TestSearchLimitsAndStops(t *testing.T) {
	root := t.TempDir()
	var specs []Spec
	for i := range 3 {
		path := filepath.Join(root, "a"+string(rune('a'+i))+".txt")
		writeText(t, path, "hola\n")
		specs = append(specs, specStat(t, path))
	}
	report := run(t, "hola", specs, Options{MaxResults: 2})
	if len(report.Matches) != 2 || !report.Truncated {
		t.Fatalf("tope: %+v", report)
	}

	// Cancelada de arranque: nada se revisa y se avisa.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	report, err := Search(ctx, specs, Options{Query: "hola"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Canceled || report.FilesSearched != 0 {
		t.Fatalf("cancelada: %+v", report)
	}

	// Sin texto no hay búsqueda.
	if _, err := Search(context.Background(), specs, Options{}, nil); err == nil {
		t.Fatal("la consulta vacía debía fallar")
	}
}

func TestSearchKeepsWorkingAfterUnreadable(t *testing.T) {
	root := t.TempDir()
	locked := filepath.Join(root, "bloqueado.txt")
	writeText(t, locked, "hola")
	const everyone = "*S-1-1-0"
	if out, err := exec.Command("icacls", locked, "/deny", everyone+":(F)").CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v: %s", err, out)
	}
	t.Cleanup(func() {
		if out, err := exec.Command("icacls", locked, "/remove:d", everyone).CombinedOutput(); err != nil {
			t.Errorf("restaurar permisos: %v: %s", err, out)
		}
	})
	if _, err := os.ReadFile(locked); err == nil {
		t.Skip("este usuario ignora la denegación (administrador): no se puede simular un archivo bloqueado")
	}

	good := filepath.Join(root, "bueno.txt")
	writeText(t, good, "hola")

	report := run(t, "hola", []Spec{specStat(t, locked), specStat(t, good)}, Options{})
	if report.Unreadable != 1 || len(report.Matches) != 1 {
		t.Fatalf("bloqueado: %+v", report)
	}
}

func TestSearchPreviewRespectsRunes(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "utf8.txt")
	// El acento y el japonés son de 3 bytes: un recorte torpe los rompería.
	writeText(t, path, strings.Repeat("ñ", 100)+"日本語で書かれた文章です"+strings.Repeat("ñ", 100))
	report := run(t, "日本語", []Spec{specStat(t, path)}, Options{})
	if len(report.Matches) != 1 {
		t.Fatalf("sin resultado: %+v", report)
	}
	preview := report.Matches[0].Hits[0].Preview
	if !strings.Contains(preview, "日本語で書かれた") {
		t.Fatalf("preview = %q", preview)
	}
	if !strings.HasPrefix(preview, "…") || !strings.HasSuffix(preview, "…") {
		t.Fatalf("preview sin elipsis = %q", preview)
	}
}
