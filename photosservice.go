package main

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"el-buscador/internal/actions"
	"el-buscador/internal/photos"
	"el-buscador/internal/rules"
)

const (
	photosIdle      = "idle"
	photosSearching = "searching"
	photosDone      = "done"
)

// PhotoCopy es una foto dentro de un grupo. Locked no vacío significa que se
// puede conservar, pero no se ofrece para borrar.
type PhotoCopy struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Locked string `json:"locked"`
	Synced bool   `json:"synced"`
}

// PhotoGroup son fotos que se parecen entre sí. Reclaimable es lo máximo que se
// puede liberar conservando al menos una.
type PhotoGroup struct {
	Photos      []PhotoCopy `json:"photos"`
	Size        int64       `json:"size"`
	Reclaimable int64       `json:"reclaimable"`
}

// PhotosReport es el resultado de una búsqueda, con lo que no se revisó y por qué.
type PhotosReport struct {
	Groups        []PhotoGroup `json:"groups"`
	Reclaimable   int64        `json:"reclaimable"`
	Hashed        int64        `json:"hashed"`
	SkippedCloud  int64        `json:"skippedCloud"`
	SkippedFormat int64        `json:"skippedFormat"`
	SkippedSize   int64        `json:"skippedSize"`
	Unreadable    int64        `json:"unreadable"`
	TooBig        int64        `json:"tooBig"`
	Truncated     bool         `json:"truncated"`
	Canceled      bool         `json:"canceled"`
}

// PhotosStatus es lo que el frontend consulta durante una búsqueda.
type PhotosStatus struct {
	State    string          `json:"state"`
	Progress photos.Progress `json:"progress"`
}

// PhotosChoice es la decisión sobre un grupo: qué foto queda como garantía y
// cuáles se borran.
type PhotosChoice struct {
	Keep   string   `json:"keep"`
	Delete []string `json:"delete"`
}

// PhotosService busca fotos parecidas sobre el último escaneo y limpia las que
// el usuario elige.
type PhotosService struct {
	scan *ScanService
	job  cleanJob

	mu         sync.Mutex
	state      string
	tracker    *photos.Tracker
	cancel     context.CancelFunc
	report     PhotosReport
	generation int

	// files/index son los candidatos de la búsqueda vigente: index mapea la
	// ruta (en minúsculas) a su lugar en files, para las miniaturas.
	files []photos.File
	index map[string]int
}

// errNoLongerSimilar marca que al verificar ya no se parecen: no se toca nada.
var errNoLongerSimilar = errors.New("las fotos ya no se parecen")

// Start busca en segundo plano, en todo lo escaneado. Si ya hay una búsqueda en
// curso, no hace nada.
func (s *PhotosService) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == photosSearching {
		return nil
	}
	if s.scan.isBusy() {
		return errors.New("hay un escaneo en curso")
	}
	files, generation, err := s.scan.photoCandidates()
	if err != nil {
		return err
	}
	catalog := s.scan.currentCatalog()

	ctx, cancel := context.WithCancel(context.Background())
	tracker := &photos.Tracker{}
	s.state, s.tracker, s.cancel, s.generation = photosSearching, tracker, cancel, generation
	s.report = PhotosReport{Groups: []PhotoGroup{}}
	// El índice para las miniaturas: ruta en minúsculas → lugar en files.
	index := make(map[string]int, len(files))
	for i, file := range files {
		index[strings.ToLower(file.Path)] = i
	}
	s.files, s.index = files, index

	go func() {
		defer cancel()
		cache := photos.OpenCache(photoCachePath())
		defer cache.Close()
		found := photos.Find(ctx, files, photos.DiskDecoder{}, cache, tracker)
		report := buildPhotosReport(context.Background(), found, catalog)

		s.mu.Lock()
		defer s.mu.Unlock()
		// Un escaneo nuevo pudo empezar mientras tanto: este resultado ya no sirve.
		if s.generation != generation {
			return
		}
		s.state, s.report = photosDone, report
	}()
	return nil
}

func photoCachePath() string {
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "el-buscador")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return filepath.Join(os.TempDir(), "el-buscador-phashes.db")
	}
	return filepath.Join(dir, "phashes.db")
}

// ThumbResult es la miniatura de una foto para el mosaico. Data trae un data
// URL PNG; State dice "ok", "cloud" (está solo en la nube: no se abre) o
// "error".
type ThumbResult struct {
	Path  string `json:"path"`
	Data  string `json:"data"`
	State string `json:"state"`
}

// Thumbnails arma las miniaturas de un lote de fotos, con 4 decodificadores en
// paralelo. Nunca abre un archivo solo en la nube: abrirlo lo descargaría.
func (s *PhotosService) Thumbnails(paths []string, px int) []ThumbResult {
	if px < 64 {
		px = 64
	}
	if px > 512 {
		px = 512
	}
	s.mu.Lock()
	files, index := s.files, s.index
	s.mu.Unlock()

	results := make([]ThumbResult, len(paths))
	if files == nil || index == nil {
		for i, path := range paths {
			results[i] = ThumbResult{Path: path, State: "error"}
		}
		return results
	}
	dir := photoThumbsDir()
	photos.TrimThumbs(dir)

	jobs := make(chan int)
	var wg sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				path := paths[i]
				fileIndex, ok := index[strings.ToLower(path)]
				if !ok {
					results[i] = ThumbResult{Path: path, State: "error"}
					continue
				}
				file := files[fileIndex]
				if file.CloudOnly {
					results[i] = ThumbResult{Path: path, State: "cloud"}
					continue
				}
				thumb, err := photos.Thumb(file, px, dir)
				if err != nil {
					results[i] = ThumbResult{Path: path, State: "error"}
					continue
				}
				results[i] = ThumbResult{
					Path:  path,
					State: "ok",
					Data:  "data:image/png;base64," + base64.StdEncoding.EncodeToString(thumb),
				}
			}
		}()
	}
	for i := range paths {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return results
}

func photoThumbsDir() string {
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "el-buscador", "thumbs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return filepath.Join(os.TempDir(), "el-buscador-thumbs")
	}
	return dir
}

// buildPhotosReport decide qué fotos se ofrecen y cuánto se puede liberar. Toda
// copia es Revisar: lo rastreado por git, No tocar o Manual se puede conservar,
// pero no se ofrece para borrar.
func buildPhotosReport(ctx context.Context, found photos.Result, catalog *rules.Catalog) PhotosReport {
	report := PhotosReport{
		Groups: []PhotoGroup{}, Canceled: found.Canceled, Truncated: found.Truncated,
		Hashed: found.Hashed, SkippedCloud: found.SkippedCloud, SkippedFormat: found.SkippedFormat,
		SkippedSize: found.SkippedSize, Unreadable: found.Unreadable, TooBig: found.TooBig,
	}
	for _, group := range found.Groups {
		copies := make([]PhotoCopy, len(group.Photos))
		for i, photo := range group.Photos {
			copies[i] = PhotoCopy{Path: photo.Path, Size: photo.Size, Width: photo.Width, Height: photo.Height}
			copies[i].Locked = lockReason(ctx, photo.Path, catalog)
			copies[i].Synced = catalog != nil && catalog.IsSynced(photo.Path)
		}
		photoGroup := PhotoGroup{Photos: copies, Size: group.Size}
		photoGroup.Reclaimable = photoReclaimable(photoGroup)
		if photoGroup.Reclaimable > 0 {
			report.Groups = append(report.Groups, photoGroup)
			report.Reclaimable += photoGroup.Reclaimable
		}
	}
	return report
}

// photoReclaimable siempre deja una copia: si todas se pueden borrar, se queda la
// más grande (la de mejor calidad) y el resto cuenta como recuperable.
func photoReclaimable(group PhotoGroup) int64 {
	var sum, biggest int64
	free := 0
	for _, copy := range group.Photos {
		if copy.Locked != "" {
			continue
		}
		free++
		sum += copy.Size
		if copy.Size > biggest {
			biggest = copy.Size
		}
	}
	if free == len(group.Photos) {
		sum -= biggest
	}
	return sum
}

// photoTask es lo decidido para una foto. Si err no es nil, se rechaza sin tocarla.
type photoTask struct {
	keep string
	err  error
}

// planPhotos valida las decisiones contra el reporte. Nunca se fía de la
// interfaz: la foto que queda y las que se borran deben ser del mismo grupo, y
// cada grupo tiene una sola garantía. Sin esto, "conservar A, borrar B" más
// "conservar B, borrar A" sumarían para borrar todo.
func planPhotos(report PhotosReport, choices []PhotosChoice) ([]actions.Request, map[string]photoTask) {
	type member struct {
		group *PhotoGroup
		index int
	}
	members := make(map[string]member)
	for i := range report.Groups {
		group := &report.Groups[i]
		for j, copy := range group.Photos {
			members[strings.ToLower(copy.Path)] = member{group, j}
		}
	}

	work := []actions.Request{}
	tasks := make(map[string]photoTask)
	guaranteed := make(map[*PhotoGroup]string)
	for _, choice := range choices {
		keepLower := strings.ToLower(choice.Keep)
		kept, keepKnown := members[keepLower]
		conflict := slices.ContainsFunc(choice.Delete, func(path string) bool { return strings.EqualFold(path, choice.Keep) })
		if keepKnown {
			if previous, decided := guaranteed[kept.group]; decided && previous != keepLower {
				conflict = true
			} else {
				guaranteed[kept.group] = keepLower
			}
		}

		for _, path := range choice.Delete {
			lower := strings.ToLower(path)
			if _, seen := tasks[lower]; seen {
				continue
			}
			task := photoTask{keep: choice.Keep}
			target, known := members[lower]
			switch {
			case !known || !keepKnown || target.group != kept.group:
				task.err = actions.Refuse(actions.CodeNotDuplicate)
			case conflict:
				task.err = actions.Refuse(actions.CodeNoCopyLeft)
			case target.group.Photos[target.index].Locked != "":
				task.err = actions.Refuse(actions.CodeKeep)
			default:
				task.keep = choice.Keep
			}
			tasks[lower] = task
			work = append(work, actions.Request{Path: path, Method: actions.MethodTrash, ConfirmedReview: true})
		}
	}
	return work, tasks
}

// Clean manda a la papelera las fotos elegidas, verificando cada una antes.
func (s *PhotosService) Clean(choices []PhotosChoice) error {
	s.mu.Lock()
	if s.state != photosDone {
		s.mu.Unlock()
		return errors.New("no hay búsqueda terminada")
	}
	s.syncGeneration()
	report := s.report
	generation := s.generation
	s.mu.Unlock()
	if s.scan.isBusy() || s.scan.currentGeneration() != generation {
		return errNoScan
	}

	work, tasks := planPhotos(report, choices)
	ctx, ok := s.job.begin(len(work))
	if !ok {
		return nil
	}

	catalog := s.scan.currentCatalog()
	decoder := photos.DiskDecoder{}
	keepHashes := map[string]photos.Photo{}
	cleaner := actions.Cleaner{
		Guard: actions.Guard{
			Env: rules.EnvFromOS(),
			Scanned: func(path string) (bool, bool) {
				_, known := tasks[strings.ToLower(path)]
				return false, known
			},
			Classify: func(path string, _ bool) (rules.Advice, bool) {
				switch lockReason(ctx, path, catalog) {
				case lockKeep, lockTracked:
					return rules.Advice{Level: rules.LevelKeep}, true
				case lockManual:
					return rules.Advice{Level: rules.LevelReview, Manual: true}, true
				}
				return rules.Advice{Level: rules.LevelReview}, true
			},
		},
		Trash: func(path string, canceled func() bool) (string, error) {
			task := tasks[strings.ToLower(path)]
			if task.err != nil {
				return "", task.err
			}
			// Antes de mover cada foto se comprueba que siga parecida a la que se
			// conserva. La que se conserva se decodifica una sola vez por limpieza
			// y la huella queda en memo: re-decodificarla por cada borrada era
			// trabajo doble.
			kept, ok := keepHashes[task.keep]
			if !ok {
				var err error
				kept, err = decoder.Hash(task.keep)
				if err != nil {
					return "", err
				}
				keepHashes[task.keep] = kept
			}
			deleted, err := decoder.Hash(path)
			if err != nil {
				return "", err
			}
			if photos.Distance(kept.Hash, deleted.Hash) > photos.PhotoThreshold {
				return "", errNoLongerSimilar
			}
			return actions.MoveToTrash(path, canceled)
		},
		Output: cleanOutput{&s.job},
		Room:   binRoom,
	}
	s.job.run(ctx, cleaner, work, s.forgetCleaned)
	return nil
}

// syncGeneration invalida lo calculado si hubo un escaneo nuevo.
func (s *PhotosService) syncGeneration() {
	if s.state == "" || s.state == photosIdle {
		return
	}
	if s.generation != s.scan.currentGeneration() {
		if s.cancel != nil {
			s.cancel()
		}
		s.state, s.report = photosIdle, PhotosReport{Groups: []PhotoGroup{}}
	}
}

// Status devuelve el estado y el avance actuales.
func (s *PhotosService) Status() PhotosStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncGeneration()
	status := PhotosStatus{State: s.state}
	if status.State == "" {
		status.State = photosIdle
	}
	if s.tracker != nil {
		status.Progress = s.tracker.Snapshot()
	}
	return status
}

// Cancel detiene la búsqueda. Lo calculado se conserva y se reporta.
func (s *PhotosService) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == photosSearching {
		s.cancel()
	}
}

// Report devuelve el resultado de la última búsqueda.
func (s *PhotosService) Report() PhotosReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncGeneration()
	if s.report.Groups == nil {
		s.report.Groups = []PhotoGroup{}
	}
	return s.report
}

// forgetCleaned quita del reporte lo que ya se fue a la papelera.
func (s *PhotosService) forgetCleaned(outcomes []actions.Outcome) {
	gone := make(map[string]bool)
	for _, outcome := range outcomes {
		if outcome.Status == actions.StatusDone {
			gone[strings.ToLower(outcome.Path)] = true
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	groups := []PhotoGroup{}
	var total int64
	for _, group := range s.report.Groups {
		kept := PhotoGroup{Photos: slices.DeleteFunc(slices.Clone(group.Photos), func(copy PhotoCopy) bool {
			return gone[strings.ToLower(copy.Path)]
		})}
		// El tamaño del grupo se recalcula con lo que queda: el viejo contaba a
		// las que ya se fueron.
		var size int64
		for _, copy := range kept.Photos {
			size += copy.Size
		}
		kept.Size = size
		kept.Reclaimable = photoReclaimable(kept)
		if len(kept.Photos) > 1 && kept.Reclaimable > 0 {
			groups = append(groups, kept)
			total += kept.Reclaimable
		}
	}
	s.report.Groups, s.report.Reclaimable = groups, total
}

// BinSpace mide la papelera, para avisar antes de confirmar.
func (s *PhotosService) BinSpace() actions.BinSpace { return binSpaceOf(s.scan.scannedDrive()) }

// CleanStatus devuelve el avance de la limpieza.
func (s *PhotosService) CleanStatus() CleanStatus { return s.job.snapshot() }

// CancelClean detiene la limpieza. Lo que ya llegó a la papelera ahí se queda.
func (s *PhotosService) CancelClean() { s.job.stop() }

// Reveal muestra en el Explorador una foto del reporte. Solo lee.
func (s *PhotosService) Reveal(path string) error {
	s.mu.Lock()
	known := false
	for _, group := range s.report.Groups {
		if slices.ContainsFunc(group.Photos, func(copy PhotoCopy) bool { return strings.EqualFold(copy.Path, path) }) {
			known = true
			break
		}
	}
	s.mu.Unlock()
	if !known {
		return errNoScan
	}
	return actions.Reveal(path)
}
