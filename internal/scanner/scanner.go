// Package scanner recorre un disco y calcula qué ocupa espacio, sin abrir ni
// modificar archivos.
package scanner

import (
	"bytes"
	"container/heap"
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"el-buscador/internal/paths"
)

const (
	topFilesLimit = 100
	topDirsLimit  = 30
	dirFilesLimit = 20
	// Una carpeta casi igual a su mayor subcarpeta no aporta nada a la lista.
	passThroughRatio = 0.9
	unreadableSample = 20
	// MinCandidateSize es lo mínimo para buscar copias: lo menor es mucho ruido y poco
	// espacio.
	MinCandidateSize = 1024 * 1024
	// maxTreeChildren limita cada nivel del mapa: lo demás no se distinguiría a simple
	// vista y se junta en Other.
	maxTreeChildren = 40

	// De dónde salió el árbol: el recorrido normal o la lectura directa del MFT.
	methodWalk = "walk"
	methodMft  = "mft"
)

// Entry es un archivo o carpeta. Size es lo que ocupa en disco y Cloud lo que
// solo está en la nube.
type Entry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	Cloud int64  `json:"cloud"`
	Files int64  `json:"files"`
	IsDir bool   `json:"isDir"`
	// Unreadable indica una carpeta que no se pudo abrir: su tamaño es desconocido.
	Unreadable bool `json:"unreadable"`
}

// Candidate es un archivo que podría tener copias. Solo se guardan los que importan,
// porque el escaneo descarta casi todos los archivos.
type Candidate struct {
	dir  *node
	name string
	// Size es el tamaño real del contenido y Allocated lo que ocupa en disco.
	Size      int64
	Allocated int64
	// Modified es la última modificación en intervalos de 100 ns desde 1601, como la da
	// Windows. Detecta cambios de menos de un segundo.
	Modified  int64
	CloudOnly bool
}

// Path devuelve la ruta del archivo.
func (c Candidate) Path() string { return c.dir.join(c.name) }

// TreeNode es un elemento del mapa del disco. Other suma lo que no se lista aparte.
type TreeNode struct {
	Name     string     `json:"name"`
	Path     string     `json:"path"`
	Size     int64      `json:"size"`
	IsDir    bool       `json:"isDir"`
	Other    int64      `json:"other"`
	Children []TreeNode `json:"children"`
}

// Options ajusta un escaneo.
type Options struct {
	// SkipCandidates dice qué carpetas no aportan candidatos, por nombre. Se siguen
	// midiendo igual.
	SkipCandidates func(name string) bool
}

// Summary resume un escaneo terminado.
type Summary struct {
	Root       string `json:"root"`
	Size       int64  `json:"size"`
	Cloud      int64  `json:"cloud"`
	Files      int64  `json:"files"`
	Dirs       int64  `json:"dirs"`
	HardLinks  int64  `json:"hardLinks"`
	Links      int64  `json:"links"`
	Unreadable int64  `json:"unreadable"`
	// Samples trae ejemplos de carpetas que no se pudieron leer, si hubo.
	Samples    []string `json:"samples"`
	Elevated   bool     `json:"elevated"`
	DurationMs int64    `json:"durationMs"`
	// Method dice cómo se levantó el árbol: "walk" recorriendo carpetas o "mft"
	// leyendo el índice de NTFS directo.
	Method   string  `json:"method"`
	TopFiles []Entry `json:"topFiles"`
	TopDirs  []Entry `json:"topDirs"`
}

// Listing es el contenido de una carpeta. Solo guarda sus archivos más grandes;
// el resto se resume en OtherFiles y OtherSize.
type Listing struct {
	Entry
	Parent     string  `json:"parent"`
	Dirs       []Entry `json:"dirs"`
	FileItems  []Entry `json:"fileItems"`
	OtherFiles int64   `json:"otherFiles"`
	OtherSize  int64   `json:"otherSize"`
}

// Progress es una foto del avance de un escaneo. Phase dice en qué está: ""
// es el recorrido normal de carpetas, "index" es la lectura del índice NTFS y
// "build" el armado del árbol con él. Los bytes van llenos solo en "index" y
// son los que dan el porcentaje real de la lectura.
type Progress struct {
	Files   int64  `json:"files"`
	Dirs    int64  `json:"dirs"`
	Size    int64  `json:"size"`
	Current string `json:"current"`
	Phase   string `json:"phase"`
	// Bytes leídos y por leer del índice NTFS: solo llenos en phase "index",
	// y son los que dan el porcentaje real.
	BytesRead  int64 `json:"bytesRead"`
	BytesTotal int64 `json:"bytesTotal"`
}

// Fases del escaneo que no recorre carpetas.
const (
	PhaseIndex = "index"
	PhaseBuild = "build"
)

// Tracker expone el avance de un escaneo en curso.
type Tracker struct {
	files, dirs, size atomic.Int64
	current           atomic.Pointer[string]
	phase             atomic.Pointer[string]
	bytesRead         atomic.Int64
	bytesTotal        atomic.Int64
}

// Snapshot devuelve el avance actual.
func (t *Tracker) Snapshot() Progress {
	p := Progress{Files: t.files.Load(), Dirs: t.dirs.Load(), Size: t.size.Load()}
	if current := t.current.Load(); current != nil {
		p.Current = *current
	}
	if phase := t.phase.Load(); phase != nil {
		p.Phase = *phase
	}
	p.BytesRead = t.bytesRead.Load()
	p.BytesTotal = t.bytesTotal.Load()
	return p
}

// Count registra lo que va apareciendo: una carpeta o un archivo con su espacio
// en disco. Lo usa la lectura del MFT, que avanza registro a registro.
func (t *Tracker) Count(isDir bool, size int64) {
	if isDir {
		t.dirs.Add(1)
		return
	}
	t.files.Add(1)
	t.size.Add(size)
}

// SetCurrent fija la ruta que se muestra mientras avanza.
func (t *Tracker) SetCurrent(path string) {
	t.current.Store(&path)
}

// SetPhase marca la fase del escaneo: la lectura del índice NTFS o el armado
// del árbol con él. La fase vacía es el recorrido normal de carpetas.
func (t *Tracker) SetPhase(phase string) {
	t.phase.Store(&phase)
}

// SetBytes anota cuánto del índice NTFS va leído, para el porcentaje real.
func (t *Tracker) SetBytes(read, total int64) {
	t.bytesRead.Store(read)
	t.bytesTotal.Store(total)
}

// Result guarda el árbol de un escaneo para poder navegarlo.
type Result struct {
	candidates []Candidate
	root       *node
	summary    Summary
}

// Candidates devuelve los archivos que podrían tener copias.
func (r *Result) Candidates() []Candidate { return r.candidates }

// Summary devuelve el resumen del escaneo.
func (r *Result) Summary() Summary { return r.summary }

// Listing devuelve el contenido de la carpeta indicada.
func (r *Result) Listing(path string) (Listing, error) {
	n := r.root.find(path)
	if n == nil {
		return Listing{}, fmt.Errorf("carpeta no encontrada: %s", path)
	}

	listing := Listing{
		Entry:      n.entry(),
		Dirs:       make([]Entry, 0, len(n.children)),
		FileItems:  make([]Entry, 0, min(len(n.files), dirFilesLimit)),
		OtherFiles: n.otherFiles,
		OtherSize:  n.otherSize,
	}
	if n.parent != nil {
		listing.Parent = n.parent.path()
	}
	for _, child := range n.children {
		listing.Dirs = append(listing.Dirs, child.entry())
	}
	for _, file := range n.files[:min(len(n.files), dirFilesLimit)] {
		listing.FileItems = append(listing.FileItems, Entry{
			Name:  file.name,
			Path:  n.join(file.name),
			Size:  file.size,
			Cloud: file.cloud,
			Files: 1,
		})
	}
	return listing, nil
}

// Tree devuelve una carpeta con depth niveles de contenido, de mayor a menor.
func (r *Result) Tree(path string, depth int) (TreeNode, string, error) {
	n := r.root.find(path)
	if n == nil {
		return TreeNode{}, "", fmt.Errorf("carpeta no encontrada: %s", path)
	}
	parent := ""
	if n.parent != nil {
		parent = n.parent.path()
	}
	return n.tree(depth), parent, nil
}

func (n *node) tree(depth int) TreeNode {
	result := TreeNode{Name: n.name, Path: n.path(), Size: n.totalSize, IsDir: true, Children: []TreeNode{}}
	if depth <= 0 {
		return result
	}
	children := make([]TreeNode, 0, len(n.children)+len(n.files))
	for _, child := range n.children {
		if child.totalSize == 0 {
			continue
		}
		// Una carpeta que es casi todo su padre no aporta nada que ver: no gasta nivel.
		// Así C:\ muestra lo que hay en tu perfil, y no solo Users y tu nombre.
		next := depth - 1
		if float64(child.totalSize) >= passThroughRatio*float64(n.totalSize) {
			next = depth
		}
		children = append(children, child.tree(next))
	}
	// Lo que pasa de dirFilesLimit ya viene sumado en otherSize.
	for _, file := range n.files[:min(len(n.files), dirFilesLimit)] {
		if file.size > 0 {
			children = append(children, TreeNode{Name: file.name, Path: n.join(file.name), Size: file.size})
		}
	}
	slices.SortFunc(children, func(a, b TreeNode) int { return compareDesc(a.Size, b.Size) })

	result.Other = n.otherSize
	if len(children) > maxTreeChildren {
		for _, rest := range children[maxTreeChildren:] {
			result.Other += rest.Size
		}
		children = children[:maxTreeChildren]
	}
	result.Children = children
	return result
}

// WalkDirs recorre las carpetas bajo la raíz, sin incluirla. Si visit devuelve
// false, no entra en esa carpeta.
func (r *Result) WalkDirs(visit func(Entry) bool) {
	var walk func(*node)
	walk = func(n *node) {
		for _, child := range n.children {
			if visit(child.entry()) {
				walk(child)
			}
		}
	}
	walk(r.root)
}

// FileSpec es un archivo del índice, para quien vaya a leer su contenido después.
type FileSpec struct {
	// Path es la ruta completa, Size el tamaño del contenido, Allocated lo que
	// ocupa en disco y Modified la última modificación en segundos Unix.
	Path string
	Size int64
	Allocated int64
	Modified int64
	// Accessed es el último acceso en segundos Unix; 0 es sin dato. En muchos
	// discos Windows deja de actualizarlo, así que puede parecerse a Modified.
	Accessed int64
	// CloudOnly marca lo que Windows reporta como solo en la nube: abrirlo lo
	// descargaría, así que quien lea contenido debe saltarlo.
	CloudOnly bool
}

// WalkFiles recorre todos los archivos del índice, también los que un Listing no
// muestra. Si visit devuelve false, se detiene.
func (r *Result) WalkFiles(visit func(FileSpec) bool) {
	var walk func(*node) bool
	walk = func(n *node) bool {
		for _, file := range n.files {
			if !visit(FileSpec{
				Path:      n.join(file.name),
				Size:      file.size + file.cloud,
				Allocated: file.size,
				Modified:  file.modified,
				Accessed:  file.accessed,
				CloudOnly: file.cloudOnly,
			}) {
				return false
			}
		}
		for _, child := range n.children {
			if !walk(child) {
				return false
			}
		}
		return true
	}
	walk(r.root)
}

// defaultNameLimit es el tope de resultados de una búsqueda por nombre. Con más,
// la lista deja de caber en la pantalla y no aporta nada.
const defaultNameLimit = 200

// NameFilter ajusta una búsqueda por nombre sobre el índice.
type NameFilter struct {
	// Query es el texto que debe contener el nombre; vacío vale cualquier nombre.
	Query string
	// MinSize deja fuera lo que pesa igual o menos: su tamaño en disco más la parte
	// que falta por descargar.
	MinSize int64
	// Exts son extensiones, con o sin punto, en cualquier mayúscula. Solo filtra
	// archivos: con un filtro de extensión no aparecen carpetas.
	Exts []string
	// Limit es el tope de resultados; 0 usa defaultNameLimit.
	Limit int
}

// NameMatch es el resultado de una búsqueda por nombre.
type NameMatch struct {
	Results []Entry `json:"results"`
	// Total es cuántas coincidencias hay en total, incluidas las que no caben.
	Total     int64 `json:"total"`
	Truncated bool  `json:"truncated"`
}

// SearchName busca archivos y carpetas por nombre en el índice del escaneo, del más
// pesado al más ligero. No distingue mayúsculas de minúsculas; los acentos y otros
// signos fuera del ASCII sí cuentan. Solo lee: el árbol no cambia después del
// escaneo, así que puede correr sin candado.
func (r *Result) SearchName(filter NameFilter) NameMatch {
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultNameLimit
	}
	foldedQuery, nonASCII := asciiFold(nil, filter.Query)
	queryASCII := !nonASCII
	var lowerQuery string
	if nonASCII {
		// Con acentos u otros signos en la consulta, la comparación usa el pliegue
		// completo de Unicode, que es más lento pero preciso.
		lowerQuery = strings.ToLower(filter.Query)
	}
	exts := make(map[string]bool, len(filter.Exts))
	for _, ext := range filter.Exts {
		exts[strings.ToLower(strings.TrimPrefix(ext, "."))] = true
	}
	onlyFiles := len(exts) > 0

	match := NameMatch{}
	best := make(entryHeap, 0, limit)
	scratch := make([]byte, 0, 256)
	nameMatches := func(name string) bool {
		if filter.Query == "" {
			return true
		}
		// Camino rápido: igual al texto tal cual.
		if strings.Contains(name, filter.Query) {
			return true
		}
		folded, _ := asciiFold(scratch, name)
		if queryASCII {
			return bytes.Contains(folded, foldedQuery)
		}
		return strings.Contains(strings.ToLower(name), lowerQuery)
	}

	var walk func(*node)
	walk = func(n *node) {
		for _, child := range n.children {
			key := child.totalSize + child.totalCloud
			if !onlyFiles && key >= filter.MinSize && nameMatches(child.name) {
				match.Total++
				heap.Push(&best, child.entry())
				if len(best) > limit {
					heap.Pop(&best)
				}
			}
			walk(child)
		}
		for _, file := range n.files {
			key := file.size + file.cloud
			if key < filter.MinSize {
				continue
			}
			if onlyFiles {
				ext := strings.TrimPrefix(filepath.Ext(file.name), ".")
				if !exts[strings.ToLower(ext)] {
					continue
				}
			}
			if !nameMatches(file.name) {
				continue
			}
			match.Total++
			heap.Push(&best, Entry{
				Name: file.name, Path: n.join(file.name),
				Size: file.size, Cloud: file.cloud, Files: 1,
			})
			if len(best) > limit {
				heap.Pop(&best)
			}
		}
	}
	walk(r.root)

	match.Results = make([]Entry, len(best))
	for i := len(best) - 1; i >= 0; i-- {
		match.Results[i] = heap.Pop(&best).(Entry)
	}
	slices.SortFunc(match.Results, func(a, b Entry) int {
		return compareDesc(a.Size+a.Cloud, b.Size+b.Cloud)
	})
	match.Truncated = match.Total > int64(len(match.Results))
	return match
}

// OldFiles es lo que quedó fuera de la vida: archivos cuyo último acceso es
// anterior al corte, del más pesado al más ligero. Total cuenta todos los que
// cumplen, incluso los que no caben en la lista.
type OldFiles struct {
	Results   []Entry `json:"results"`
	Total     int64   `json:"total"`
	Truncated bool    `json:"truncated"`
}

// OldFiles busca los archivos cuyo último acceso es anterior al corte, del más
// pesado al más ligero. Solo archivos: para una carpeta, el acceso de su
// contenido no dice si la abres. Con accessed en cero (sin dato) no se ofrece:
// no se adivina. Como SearchName, solo lee el árbol armado.
func (r *Result) OldFiles(cutoff int64, limit int) OldFiles {
	if limit <= 0 {
		limit = defaultNameLimit
	}
	match := OldFiles{}
	best := make(entryHeap, 0, limit)

	var walk func(*node)
	walk = func(n *node) {
		for _, child := range n.children {
			walk(child)
		}
		for _, file := range n.files {
			if file.accessed == 0 || file.accessed > cutoff {
				continue
			}
			match.Total++
			heap.Push(&best, Entry{
				Name: file.name, Path: n.join(file.name),
				Size: file.size, Cloud: file.cloud, Files: 1,
			})
			if len(best) > limit {
				heap.Pop(&best)
			}
		}
	}
	walk(r.root)

	match.Results = make([]Entry, len(best))
	for i := len(best) - 1; i >= 0; i-- {
		match.Results[i] = heap.Pop(&best).(Entry)
	}
	slices.SortFunc(match.Results, func(a, b Entry) int {
		return compareDesc(a.Size+a.Cloud, b.Size+b.Cloud)
	})
	match.Truncated = match.Total > int64(len(match.Results))
	return match
}

// asciiFold escribe en dst una copia de s con las mayúsculas ASCII en minúsculas,
// sin distinguir acentos ni otros signos. Devuelve el búfer y si s quedó fuera del
// ASCII: en ese caso el pliegue no es completo y quien compara debe decidir qué hacer.
func asciiFold(dst []byte, s string) ([]byte, bool) {
	dst = dst[:0]
	nonASCII := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= utf8.RuneSelf {
			nonASCII = true
		} else if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		dst = append(dst, c)
	}
	return dst, nonASCII
}

// entryHeap guarda los mejores por tamaño: montículo de mínimos sobre lo que pesa
// en disco más la parte que falta por descargar.
type entryHeap []Entry

func (h entryHeap) Len() int           { return len(h) }
func (h entryHeap) Less(i, j int) bool { return h[i].Size+h[i].Cloud < h[j].Size+h[j].Cloud }
func (h entryHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *entryHeap) Push(x any)        { *h = append(*h, x.(Entry)) }
func (h *entryHeap) Pop() any {
	old := *h
	last := old[len(old)-1]
	*h = old[:len(old)-1]
	return last
}

// Lookup devuelve la carpeta indicada, si el escaneo la encontró.
func (r *Result) Lookup(path string) (Entry, bool) {
	n := r.root.find(path)
	if n == nil {
		return Entry{}, false
	}
	return n.entry(), true
}

// Find devuelve el archivo o la carpeta indicados, si el escaneo los registró. De
// cada carpeta solo se conservan sus archivos más grandes y el top global.
func (r *Result) Find(path string) (Entry, bool) {
	if entry, ok := r.Lookup(path); ok {
		return entry, true
	}
	if n := r.root.find(filepath.Dir(path)); n != nil {
		for _, file := range n.files {
			if candidate := n.join(file.name); paths.Same(candidate, path) {
				return Entry{Name: file.name, Path: candidate, Size: file.size, Cloud: file.cloud, Files: 1}, true
			}
		}
	}
	for _, file := range r.summary.TopFiles {
		if paths.Same(file.Path, path) {
			return file, true
		}
	}
	return Entry{}, false
}

// LastActivity devuelve la última modificación dentro de una carpeta, en segundos
// Unix, sin contar las subcarpetas directas que exclude descarta. Devuelve 0 si no
// la conoce.
func (r *Result) LastActivity(path string, exclude func(name string) bool) int64 {
	n := r.root.find(path)
	if n == nil {
		return 0
	}
	latest := n.ownLatest
	for _, child := range n.children {
		if !exclude(child.name) {
			latest = max(latest, child.totalLatest)
		}
	}
	return latest
}

type fileEntry struct {
	name        string
	size, cloud int64
	// cloudOnly marca lo que Windows reporta como solo en la nube: abrirlo lo
	// descargaría, así que quien lea contenido debe saltarlo.
	cloudOnly bool
	// modified es la última modificación en segundos Unix, como llave de caché.
	modified int64
	// accessed es el último acceso en segundos Unix; 0 es sin dato. En muchos
	// discos Windows deja de actualizarlo, así que puede parecerse a modified.
	accessed int64
}

type node struct {
	name       string
	parent     *node
	children   []*node
	files      []fileEntry
	otherFiles int64
	otherSize  int64
	ownFiles   int64
	ownSize    int64
	ownCloud   int64
	totalFiles int64
	totalSize  int64
	totalCloud int64
	// ownLatest y totalLatest son la última modificación de un archivo, en
	// segundos Unix.
	ownLatest   int64
	totalLatest int64
	unreadable  bool
	// noCandidates viene de la carpeta o de alguna de arriba.
	noCandidates bool
}

func (n *node) path() string {
	if n.parent == nil {
		return n.name
	}
	return n.parent.join(n.name)
}

func (n *node) join(name string) string {
	return paths.Join(n.path(), name)
}

func (n *node) entry() Entry {
	return Entry{
		Name:  n.name,
		Path:  n.path(),
		Size:  n.totalSize,
		Cloud: n.totalCloud,
		Files: n.totalFiles,
		IsDir: true,

		Unreadable: n.unreadable,
	}
}

func (n *node) find(path string) *node {
	root := n.path()
	if len(path) < len(root) || !paths.Same(path[:len(root)], root) {
		return nil
	}

	current := n
	for _, part := range strings.Split(strings.Trim(path[len(root):], paths.Separator), paths.Separator) {
		if part == "" {
			continue
		}
		var next *node
		for _, child := range current.children {
			if paths.Same(child.name, part) {
				next = child
				break
			}
		}
		if next == nil {
			return nil
		}
		current = next
	}
	return current
}

// sum calcula los totales de abajo hacia arriba y ordena los hijos por tamaño.
func (n *node) sum() {
	n.totalFiles, n.totalSize, n.totalCloud, n.totalLatest = n.ownFiles, n.ownSize, n.ownCloud, n.ownLatest
	for _, child := range n.children {
		child.sum()
		n.totalFiles += child.totalFiles
		n.totalSize += child.totalSize
		n.totalCloud += child.totalCloud
		n.totalLatest = max(n.totalLatest, child.totalLatest)
	}
	slices.SortFunc(n.children, func(a, b *node) int { return compareDesc(a.totalSize, b.totalSize) })
}

func (n *node) collectTopDirs(out *[]*node) {
	for _, child := range n.children {
		isPassThrough := len(child.children) > 0 &&
			float64(child.children[0].totalSize) >= float64(child.totalSize)*passThroughRatio
		if child.totalSize > 0 && !isPassThrough {
			*out = append(*out, child)
		}
		child.collectTopDirs(out)
	}
}

func compareDesc(a, b int64) int {
	switch {
	case a > b:
		return -1
	case a < b:
		return 1
	}
	return 0
}

type walker struct {
	ctx     context.Context
	tracker *Tracker
	readDir dirReader
	sem     chan struct{}
	wg      sync.WaitGroup

	hardLinks, links, unreadable atomic.Int64

	seenMu sync.Mutex
	seen   map[fileID]struct{}

	topMu    sync.Mutex
	top      fileHeap
	topFloor atomic.Int64

	samplesMu sync.Mutex
	samples   []string

	skipCandidates func(name string) bool
	candidatesMu   sync.Mutex
	candidates     []Candidate
}

// Scan recorre root y devuelve su árbol. Devuelve el error del contexto si se
// cancela. tracker recibe el avance y puede ser nil.
func Scan(ctx context.Context, root string, tracker *Tracker) (*Result, error) {
	return ScanWith(ctx, root, tracker, Options{})
}

// ScanWith es Scan con opciones.
func ScanWith(ctx context.Context, root string, tracker *Tracker, options Options) (*Result, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("ruta %q: %w", root, err)
	}
	if tracker == nil {
		tracker = &Tracker{}
	}

	started := time.Now()
	w := &walker{
		ctx:     ctx,
		tracker: tracker,
		sem:     make(chan struct{}, max(4, min(runtime.NumCPU(), 16))),
		seen:    make(map[fileID]struct{}),
		readDir: newDirReader(abs),

		skipCandidates: options.SkipCandidates,
	}
	rootNode := &node{name: abs}
	w.visit(rootNode)
	w.wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	rootNode.sum()

	var dirs []*node
	rootNode.collectTopDirs(&dirs)
	slices.SortFunc(dirs, func(a, b *node) int { return compareDesc(a.totalSize, b.totalSize) })
	dirs = dirs[:min(len(dirs), topDirsLimit)]
	topDirs := make([]Entry, 0, len(dirs))
	for _, dir := range dirs {
		topDirs = append(topDirs, dir.entry())
	}

	topFiles := make([]Entry, len(w.top))
	copy(topFiles, w.top)
	slices.SortFunc(topFiles, func(a, b Entry) int { return compareDesc(a.Size, b.Size) })

	return &Result{
		root:       rootNode,
		candidates: w.candidates,
		summary: Summary{
			Root:       abs,
			Size:       rootNode.totalSize,
			Cloud:      rootNode.totalCloud,
			Files:      rootNode.totalFiles,
			Dirs:       tracker.dirs.Load(),
			HardLinks:  w.hardLinks.Load(),
			Links:      w.links.Load(),
			Unreadable: w.unreadable.Load(),
			Samples:    w.samples,
			Elevated:   isElevated(),
			DurationMs: time.Since(started).Milliseconds(),
			Method:     methodWalk,
			TopFiles:   topFiles,
			TopDirs:    topDirs,
		},
	}, nil
}

// visit lee una carpeta y reparte sus subcarpetas: en una goroutine nueva si hay
// cupo, o en la actual si no, para no esperar un cupo que nunca se libere.
func (w *walker) visit(n *node) {
	if w.ctx.Err() != nil {
		return
	}
	w.read(n)
	for _, child := range n.children {
		select {
		case w.sem <- struct{}{}:
			w.wg.Add(1)
			go func() {
				defer w.wg.Done()
				defer func() { <-w.sem }()
				w.visit(child)
			}()
		default:
			w.visit(child)
		}
	}
}

func (w *walker) read(n *node) {
	path := n.path()
	w.tracker.current.Store(&path)
	w.tracker.dirs.Add(1)

	var files []fileEntry
	err := w.readDir(path, func(e rawEntry) {
		switch classify(e.attrs, e.tag) {
		case kindDir:
			skip := n.noCandidates || (w.skipCandidates != nil && w.skipCandidates(e.name))
			n.children = append(n.children, &node{name: e.name, parent: n, noCandidates: skip})
		case kindLink:
			w.links.Add(1)
		case kindFile:
			n.ownLatest = max(n.ownLatest, e.lastWrite)
			if w.isRepeated(e.id) {
				w.hardLinks.Add(1)
				return
			}
			size, cloud := measure(e.attrs, e.endOfFile, e.allocated)
			files = append(files, fileEntry{name: e.name, size: size, cloud: cloud, cloudOnly: e.attrs&cloudOnlyAttrs != 0, modified: e.lastWrite, accessed: e.accessed})
			n.ownFiles++
			n.ownSize += size
			n.ownCloud += cloud
			w.tracker.files.Add(1)
			w.tracker.size.Add(size)
			w.offerTop(n, e.name, size, cloud)
			if !n.noCandidates && e.endOfFile >= MinCandidateSize && comparable(e.attrs, e.tag) {
				w.addCandidate(Candidate{
					dir: n, name: e.name, Size: e.endOfFile, Allocated: e.allocated,
					Modified: e.modified, CloudOnly: e.attrs&cloudOnlyAttrs != 0,
				})
			}
		}
	})
	if err != nil && !isGone(err) {
		n.unreadable = true
		w.unreadable.Add(1)
		w.samplesMu.Lock()
		if len(w.samples) < unreadableSample {
			w.samples = append(w.samples, path)
		}
		w.samplesMu.Unlock()
	}

	// La lista completa se conserva para buscar por nombre y por contenido. Solo la
	// vista la recorta: lo demás queda resumido en otherFiles y otherSize.
	slices.SortFunc(files, func(a, b fileEntry) int { return compareDesc(a.size+a.cloud, b.size+b.cloud) })
	n.files = files
	if len(files) > dirFilesLimit {
		for _, file := range files[dirFilesLimit:] {
			n.otherFiles++
			n.otherSize += file.size
		}
	}
}

func (w *walker) addCandidate(candidate Candidate) {
	w.candidatesMu.Lock()
	defer w.candidatesMu.Unlock()
	w.candidates = append(w.candidates, candidate)
}

// isRepeated indica si el ID ya se vio: es otro hard link del mismo archivo.
func (w *walker) isRepeated(id fileID) bool {
	if !id.reliable() {
		return false
	}
	w.seenMu.Lock()
	defer w.seenMu.Unlock()
	if _, ok := w.seen[id]; ok {
		return true
	}
	w.seen[id] = struct{}{}
	return false
}

func (w *walker) offerTop(n *node, name string, size, cloud int64) {
	if size == 0 || size <= w.topFloor.Load() {
		return
	}
	entry := Entry{Name: name, Path: n.join(name), Size: size, Cloud: cloud, Files: 1}

	w.topMu.Lock()
	defer w.topMu.Unlock()
	heap.Push(&w.top, entry)
	if len(w.top) > topFilesLimit {
		heap.Pop(&w.top)
	}
	if len(w.top) == topFilesLimit {
		w.topFloor.Store(w.top[0].Size)
	}
}

// fileHeap es un montículo de mínimos: la raíz es el archivo que sale primero.
type fileHeap []Entry

func (h fileHeap) Len() int           { return len(h) }
func (h fileHeap) Less(i, j int) bool { return h[i].Size < h[j].Size }
func (h fileHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *fileHeap) Push(x any)        { *h = append(*h, x.(Entry)) }
func (h *fileHeap) Pop() any {
	old := *h
	last := old[len(old)-1]
	*h = old[:len(old)-1]
	return last
}
