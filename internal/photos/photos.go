// Package photos encuentra fotos parecidas. Calcula una huella perceptual de
// cada imagen y junta las que se parecen, aunque no sean idénticas byte a byte
// (re-compresiones, tamaños distintos, exportaciones diferentes). Nunca borra, y
// no abre lo que está solo en la nube: abrirlo lo descargaría.
package photos

import (
	"context"
	"errors"
	"sort"
	"sync"
	"sync/atomic"
)

// errTooBig marca las imágenes que se saltan por su tamaño en píxeles.
var errTooBig = errors.New("demasiados píxeles para decodificar")

// errNoLongerSimilar marca que al verificar ya no se parecen: no se toca nada.
var errNoLongerSimilar = errors.New("las fotos ya no se parecen")

// isTooBig dice si un error de decodificación fue por el tamaño en píxeles.
func isTooBig(err error) bool {
	return errors.Is(err, errTooBig)
}

const (
	// photoThreshold es cuántos bits pueden diferir entre dos huellas de 64 para
	// considerarlas parecidas. 10 es estricto con cambios grandes y laxo con
	// re-compresiones y ajustes chicos.
	photoThreshold = 10
	// PhotoMinimum y PhotoMaximum acotan qué archivos se decodifican: los chicos
	// son iconos, y los gigantes podrían desbordar la memoria al decodificar.
	PhotoMinimum = 100 << 10
	PhotoMaximum = 300 << 20
	// maxPixels es el techo de píxeles por imagen: una foto de 100 MP son
	// cientos de MB en memoria al decodificarla.
	maxPixels = 25_000_000
	// PhotoLimit es el techo de fotos que se procesan en una búsqueda.
	PhotoLimit = 200_000
	// hashWorkers y compareWorkers reparten el trabajo: la decodificación gasta
	// mucha memoria (pocas a la vez) y la comparación es pura CPU.
	hashWorkers    = 4
	compareWorkers = 8

	phaseHash    = "hash"
	phaseCompare = "compare"
)

// photoExtensions son los formatos que se decodifican con la librería estándar
// y sus extensiones, sin punto y en minúsculas.
var photoExtensions = map[string]bool{
	"jpg": true, "jpeg": true, "jfif": true, "png": true, "gif": true,
	"bmp": true, "tif": true, "tiff": true, "webp": true,
}

// photoUnsupported son formatos de foto y video conocidos que este paquete aún
// no decodifica: se cuentan para avisar, no se abren.
var photoUnsupported = map[string]bool{
	"heic": true, "heif": true, "hif": true, "avif": true,
	"mov": true, "mp4": true, "avi": true, "wmv": true, "mkv": true,
	"cr2": true, "nef": true, "arw": true, "raf": true, "dng": true,
}

// Photo es una imagen con su huella perceptual.
type Photo struct {
	Path   string
	Size   int64
	Width  int
	Height int
	Hash   uint64
}

// Group junta fotos que se parecen entre sí. Size es lo que ocupan todas juntas
// en disco.
type Group struct {
	Photos []Photo
	Size   int64
}

// File es una imagen candidata que viene del índice del escaneo.
type File struct {
	Path      string
	Size      int64
	Modified  int64
	CloudOnly bool
}

// Result es lo que encontró una búsqueda.
type Result struct {
	Groups        []Group
	Hashed        int64
	SkippedCloud  int64
	SkippedFormat int64
	SkippedSize   int64
	Unreadable    int64
	TooBig        int64
	Canceled      bool
	Truncated     bool
}

// Progress es una foto del avance.
type Progress struct {
	Phase   string `json:"phase"`
	Done    int64  `json:"done"`
	Total   int64  `json:"total"`
	Current string `json:"current"`
}

// Tracker expone el avance de una búsqueda en curso.
type Tracker struct {
	phase   atomic.Pointer[string]
	done    atomic.Int64
	total   atomic.Int64
	current atomic.Pointer[string]
}

func (t *Tracker) startPhase(phase string, total int64) {
	t.phase.Store(&phase)
	t.done.Store(0)
	t.total.Store(total)
}

// Snapshot devuelve el avance actual.
func (t *Tracker) Snapshot() Progress {
	progress := Progress{Done: t.done.Load(), Total: t.total.Load()}
	if phase := t.phase.Load(); phase != nil {
		progress.Phase = *phase
	}
	if current := t.current.Load(); current != nil {
		progress.Current = *current
	}
	return progress
}

// Decoder calcula la huella de una imagen del disco. Se reemplaza en pruebas.
type Decoder interface {
	Hash(path string) (Photo, error)
}

// Find busca parecidas entre files. Lo que se alcanzó a calcular sobrevive a una
// cancelación, porque queda en la caché y en el resultado.
func Find(ctx context.Context, files []File, decoder Decoder, cache *Cache, tracker *Tracker) Result {
	if tracker == nil {
		tracker = &Tracker{}
	}
	var result Result
	var candidates []File
	for _, file := range files {
		switch {
		case file.CloudOnly:
			result.SkippedCloud++
		case isUnsupported(file.Path):
			result.SkippedFormat++
		case !isPhoto(file.Path):
			// Ni se cuenta: no es una foto fija ni un formato conocido de foto.
		case file.Size < PhotoMinimum || file.Size > PhotoMaximum:
			result.SkippedSize++
		default:
			candidates = append(candidates, file)
		}
	}
	if len(candidates) > PhotoLimit {
		candidates = candidates[:PhotoLimit]
		result.Truncated = true
	}
	tracker.startPhase(phaseHash, int64(len(candidates)))

	// Huellas: con caché por ruta+tamaño+fecha, y pocas decodificaciones a la vez.
	hashed := make([]Photo, 0, len(candidates))
	var hashedMu sync.Mutex
	var unreadable, tooBig atomic.Int64
	jobs := make(chan File)
	var wg sync.WaitGroup
	for range hashWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for file := range jobs {
				if ctx.Err() != nil {
					continue
				}
				tracker.current.Store(&file.Path)
				photo, ok, err := hashCached(cache, decoder, file)
				switch {
				case err != nil:
					if isTooBig(err) {
						tooBig.Add(1)
					} else {
						unreadable.Add(1)
					}
				case ok:
					hashedMu.Lock()
					hashed = append(hashed, photo)
					hashedMu.Unlock()
				}
				tracker.done.Add(1)
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, file := range candidates {
			select {
			case jobs <- file:
			case <-ctx.Done():
				return
			}
		}
	}()
	wg.Wait()
	cache.Flush()

	result.Hashed = int64(len(hashed))
	result.Unreadable = unreadable.Load()
	result.TooBig = tooBig.Load()
	if ctx.Err() != nil {
		result.Canceled = true
	}

	tracker.startPhase(phaseCompare, int64(len(hashed)))
	result.Groups = groupSimilar(ctx, hashed, tracker)
	return result
}

// isPhoto dice si el nombre parece una foto que se puede decodificar.
func isPhoto(path string) bool {
	return photoExtensions[extension(path)]
}

// isUnsupported dice si es un formato de foto o video conocido que no se decodifica.
func isUnsupported(path string) bool {
	return photoUnsupported[extension(path)]
}

func extension(path string) string {
	dot := -1
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '.' {
			dot = i
			break
		}
		if path[i] == '\\' || path[i] == '/' {
			break
		}
	}
	if dot < 0 {
		return ""
	}
	ext := path[dot+1:]
	// Sin distinguir mayúsculas: IMG_0677.MOV y .mov son lo mismo aquí.
	buffer := []byte(ext)
	for i := range buffer {
		if 'A' <= buffer[i] && buffer[i] <= 'Z' {
			buffer[i] += 'a' - 'A'
		}
	}
	return string(buffer)
}

// groupSimilar junta las fotos que se parecen: pares a distancia corta unidos
// como en una red (una foto parecida a otra parecida a una tercera hace un solo
// grupo), y los grupos ordenados por lo que ocupan.
func groupSimilar(ctx context.Context, photos []Photo, tracker *Tracker) []Group {
	total := len(photos)
	parent := make([]int, total)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[ra] = rb
		}
	}

	jobs := make(chan int)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range compareWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					continue
				}
				for j := i + 1; j < total; j++ {
					if distance(photos[i].Hash, photos[j].Hash) <= photoThreshold {
						// La unión se hace de inmediato y bajo candado: acumular
						// los pares en memoria reventaría con una ráfaga grande
						// de fotos casi iguales (n²/2 pares).
						mu.Lock()
						union(i, j)
						mu.Unlock()
					}
				}
				tracker.done.Add(1)
			}
		}()
	}
	go func() {
		defer close(jobs)
		for i := range total {
			select {
			case jobs <- i:
			case <-ctx.Done():
				return
			}
		}
	}()
	wg.Wait()
	if ctx.Err() != nil {
		return nil
	}

	byRoot := make(map[int][]Photo)
	for i, photo := range photos {
		root := find(i)
		byRoot[root] = append(byRoot[root], photo)
	}
	groups := make([]Group, 0, len(byRoot))
	for _, members := range byRoot {
		if len(members) < 2 {
			continue
		}
		var size int64
		for _, photo := range members {
			size += photo.Size
		}
		groups = append(groups, Group{Photos: members, Size: size})
	}
	sort.Slice(groups, func(a, b int) bool { return groups[a].Size > groups[b].Size })
	for _, group := range groups {
		sort.Slice(group.Photos, func(a, b int) bool { return group.Photos[a].Size > group.Photos[b].Size })
	}
	return groups
}

// distance es cuántos bits difieren entre dos huellas.
func distance(a, b uint64) int {
	var count int
	difference := a ^ b
	for difference != 0 {
		count++
		difference &= difference - 1
	}
	return count
}

// Distance es la distancia de Hamming entre dos huellas: cuántos bits difieren.
// Exportada para quien ya tiene las huellas en mano y no quiere redecodificar.
func Distance(a, b uint64) int {
	return distance(a, b)
}

// PhotoThreshold es cuántos bits pueden diferir para considerar dos fotos parecidas.
const PhotoThreshold = photoThreshold
