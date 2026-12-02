// Package search busca texto dentro de los archivos del índice del escaneo. Solo
// lee, y nunca abre un archivo que está solo en la nube: abrirlo lo descargaría.
package search

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// MaxFileSize es el mayor archivo que se abre para buscar contenido.
	MaxFileSize = 64 << 20
	// MaxResults son los archivos con coincidencias que se guardan.
	MaxResults = 200
	// MaxHitsPerFile son las coincidencias que se guardan por archivo. El conteo
	// sí es completo: solo se recortan los fragmentos que se muestran.
	MaxHitsPerFile = 10
	// previewLen es el largo máximo del fragmento de línea que se guarda.
	previewLen = 160
	// probeLen son los primeros bytes que delatan un archivo binario.
	probeLen = 8 * 1024
	// chunkLen es cuánto se lee por vez.
	chunkLen = 1 << 20
	// readWorkers son las lecturas en paralelo. Pocas: en un disco mecánico,
	// muchos lectores a la vez van más lento.
	readWorkers = 4
)

// TextExtensions son las extensiones que se buscan por defecto: texto plano,
// datos y código. Sin punto y en minúsculas.
var TextExtensions = []string{
	"txt", "md", "log", "csv", "tsv", "json", "jsonc", "xml", "yaml", "yml",
	"toml", "ini", "cfg", "conf", "env", "properties",
	"html", "htm", "css", "scss", "less", "js", "mjs", "cjs", "ts", "tsx",
	"jsx", "vue", "svelte", "astro",
	"go", "py", "rb", "rs", "java", "kt", "c", "h", "cpp", "hpp", "cs", "php",
	"sh", "bash", "zsh", "ps1", "bat", "cmd", "sql", "swift", "dart", "lua",
}

// Spec es un archivo candidato que viene del índice del escaneo.
type Spec struct {
	// Path es la ruta completa y Size el tamaño del contenido.
	Path string
	Size int64
	// CloudOnly marca lo que está solo en la nube: nunca se abre.
	CloudOnly bool
}

// Options ajusta una búsqueda de contenido.
type Options struct {
	// Query es el texto a buscar dentro del contenido.
	Query string
	// Exts limita las extensiones, con o sin punto. Vacío con AnyFile en false
	// usa TextExtensions.
	Exts []string
	// AnyFile busca en archivos de cualquier extensión. Los binarios se siguen
	// saltando.
	AnyFile bool
	// MaxFileSize y MaxResults con 0 usan MaxFileSize y MaxResults.
	MaxFileSize int64
	MaxResults  int
}

// Hit es una coincidencia dentro de un archivo. Preview es el fragmento de la
// línea, recortado alrededor del texto encontrado.
type Hit struct {
	Line    int    `json:"line"`
	Preview string `json:"preview"`
}

// FileMatches junta las coincidencias de un archivo. Count es el total de la
// búsqueda en todo el archivo, aunque Hits traiga solo las primeras.
type FileMatches struct {
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	Count int64  `json:"count"`
	Hits  []Hit  `json:"hits"`
}

// Report es lo que encontró una búsqueda, con lo que no se revisó y por qué.
type Report struct {
	Matches   []FileMatches `json:"matches"`
	TotalHits int64         `json:"totalHits"`
	// FilesTotal son los candidatos que recibió la búsqueda y FilesSearched los
	// que se revisaron de verdad.
	FilesTotal    int64 `json:"filesTotal"`
	FilesSearched int64 `json:"filesSearched"`
	BytesRead     int64 `json:"bytesRead"`
	// Skipped* cuenta lo que no se revisó por cada motivo.
	SkippedCloud    int64 `json:"skippedCloud"`
	SkippedTooBig   int64 `json:"skippedTooBig"`
	SkippedWrongExt int64 `json:"skippedWrongExt"`
	SkippedBinary   int64 `json:"skippedBinary"`
	Unreadable      int64 `json:"unreadable"`
	// Truncated avisa que se llegó al tope de resultados y la búsqueda se detuvo
	// ahí. Canceled avisa que lo detuvo el usuario.
	Truncated  bool  `json:"truncated"`
	Canceled   bool  `json:"canceled"`
	DurationMs int64 `json:"durationMs"`
}

// Progress es una foto del avance de una búsqueda.
type Progress struct {
	Files   int64  `json:"files"`
	Total   int64  `json:"total"`
	Bytes   int64  `json:"bytes"`
	Current string `json:"current"`
}

// Tracker expone el avance de una búsqueda en curso.
type Tracker struct {
	done, total, bytes atomic.Int64
	current            atomic.Pointer[string]
}

// Snapshot devuelve el avance actual.
func (t *Tracker) Snapshot() Progress {
	progress := Progress{Files: t.done.Load(), Total: t.total.Load(), Bytes: t.bytes.Load()}
	if current := t.current.Load(); current != nil {
		progress.Current = *current
	}
	return progress
}

// outcome es lo que salió de revisar un archivo.
type outcome struct {
	file    FileMatches
	found   bool
	binary  bool
	aborted bool
	err     error
	bytes   int64
}

// Search busca el texto dentro de los archivos indicados, del más pesado al más
// ligero, leyendo en paralelo. Se detiene al llegar al tope de resultados, y lo
// alcanzado sobrevive a una cancelación.
func Search(ctx context.Context, specs []Spec, options Options, tracker *Tracker) (Report, error) {
	if strings.TrimSpace(options.Query) == "" {
		return Report{}, errors.New("falta el texto a buscar")
	}
	if tracker == nil {
		tracker = &Tracker{}
	}
	started := time.Now()
	maxFileSize, maxResults := options.MaxFileSize, options.MaxResults
	if maxFileSize <= 0 {
		maxFileSize = MaxFileSize
	}
	if maxResults <= 0 {
		maxResults = MaxResults
	}
	exts := optionExts(options)

	var report Report
	report.Matches = []FileMatches{}
	report.FilesTotal = int64(len(specs))

	var candidates []Spec
	for _, spec := range specs {
		switch {
		case spec.CloudOnly:
			report.SkippedCloud++
		case spec.Size <= 0:
			// Vacío: no puede contener nada. No merece contador.
		case spec.Size > maxFileSize:
			report.SkippedTooBig++
		case len(exts) > 0 && !exts[extOf(spec.Path)]:
			report.SkippedWrongExt++
		default:
			candidates = append(candidates, spec)
		}
	}
	slices.SortFunc(candidates, func(a, b Spec) int {
		switch {
		case a.Size > b.Size:
			return -1
		case a.Size < b.Size:
			return 1
		}
		return 0
	})
	tracker.total.Store(int64(len(candidates)))

	// inner se cancela también al llegar al tope, para distinguirlo de una
	// cancelación del usuario, que viaja en ctx.
	inner, cancel := context.WithCancel(ctx)
	defer cancel()
	finder := newMatcher(options.Query)

	jobs := make(chan Spec)
	outcomes := make(chan outcome)
	var wg sync.WaitGroup
	for range readWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for spec := range jobs {
				outcomes <- searchFile(inner, spec, finder, tracker)
			}
		}()
	}
	go func() {
		wg.Wait()
		close(outcomes)
	}()
	go func() {
		defer close(jobs)
		for _, spec := range candidates {
			select {
			case jobs <- spec:
			case <-inner.Done():
				return
			}
		}
	}()

	for out := range outcomes {
		report.BytesRead += out.bytes
		switch {
		case out.aborted:
			// Se cortó por tope o cancelación: no cuenta como revisado.
		case out.binary:
			report.SkippedBinary++
		case out.err != nil:
			report.Unreadable++
		case out.found:
			report.FilesSearched++
			if len(report.Matches) < maxResults {
				report.Matches = append(report.Matches, out.file)
				report.TotalHits += out.file.Count
				if len(report.Matches) >= maxResults {
					report.Truncated = true
					cancel()
				}
			}
		default:
			report.FilesSearched++
		}
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		report.Canceled = true
	}
	report.DurationMs = time.Since(started).Milliseconds()
	return report, nil
}

// optionExts arma el filtro de extensiones. Con AnyFile no filtra nada; con
// ninguna extensión y sin AnyFile usa TextExtensions.
func optionExts(options Options) map[string]bool {
	if options.AnyFile {
		return nil
	}
	exts := make(map[string]bool, max(len(options.Exts), len(TextExtensions)))
	if len(options.Exts) == 0 {
		for _, ext := range TextExtensions {
			exts[ext] = true
		}
		return exts
	}
	for _, ext := range options.Exts {
		exts[strings.ToLower(strings.TrimPrefix(ext, "."))] = true
	}
	return exts
}

// extOf devuelve la extensión de un nombre o ruta, sin punto y en minúsculas.
func extOf(path string) string {
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
}
