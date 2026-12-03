package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"el-buscador/internal/devtrash"
	"el-buscador/internal/disk"
	"el-buscador/internal/mft"
	"el-buscador/internal/perf"
	"el-buscador/internal/photos"
	"el-buscador/internal/rules"
	"el-buscador/internal/scanner"
	"el-buscador/internal/search"
)

const (
	stateIdle      = "idle"
	stateScanning  = "scanning"
	stateAnalyzing = "analyzing"
	stateDone      = "done"
	stateCanceled  = "canceled"
	stateFailed    = "failed"
)

// ScanStatus es el estado que el frontend consulta durante un escaneo.
type ScanStatus struct {
	State    string           `json:"state"`
	Error    string           `json:"error"`
	Progress scanner.Progress `json:"progress"`
}

// ScanReport es el resultado de un escaneo con sus recomendaciones por ruta. Una
// ruta sin recomendación queda sin clasificar.
type ScanReport struct {
	scanner.Summary
	Advice map[string]rules.Advice `json:"advice"`
	Dev    devtrash.Report         `json:"dev"`
}

// FolderView es el contenido de una carpeta con sus recomendaciones por ruta.
type FolderView struct {
	scanner.Listing
	Advice map[string]rules.Advice `json:"advice"`
}

// TreeView es el mapa de una carpeta con sus recomendaciones por ruta.
type TreeView struct {
	Node   scanner.TreeNode        `json:"node"`
	Parent string                  `json:"parent"`
	Advice map[string]rules.Advice `json:"advice"`
}

// treeDepth son los niveles del mapa: uno solo no deja ver qué hay dentro de cada
// carpeta, y más se vuelve ilegible.
const treeDepth = 2

// ScanService ejecuta un escaneo a la vez y guarda el último resultado.
type ScanService struct {
	mu       sync.Mutex
	state    string
	err      string
	tracker  *scanner.Tracker
	cancel   context.CancelFunc
	result   *scanner.Result
	catalog  *rules.Catalog
	report   devtrash.Report
	findings map[string]devtrash.Finding
	// generation cambia con cada escaneo: invalida lo calculado sobre el anterior.
	generation int
	// drive es el disco del último escaneo pedido, como "D:".
	drive string
	// previous guarda el árbol del escaneo anterior para comparar, y completed la
	// hora en que terminó el escaneo vigente.
	previous  *previousScan
	completed time.Time
	// growth guarda la comparación ya hecha, por generación del escaneo.
	growth growthCache
}

// previousScan es el árbol de un escaneo anterior, con cuándo terminó.
type previousScan struct {
	result *scanner.Result
	at     time.Time
}

// growthCache guarda la comparación de una generación para no repetirla.
type growthCache struct {
	generation int
	computed   bool
	report     GrowthReport
}

func (s *ScanService) isRunning() bool {
	return s.state == stateScanning || s.state == stateAnalyzing
}

// Start escanea un disco en segundo plano; sin indicar uno, el del sistema. Si ya hay
// un escaneo en curso, no hace nada.
func (s *ScanService) Start(drive string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.isRunning() {
		return nil
	}

	usage, err := disk.System()
	if err != nil {
		return err
	}
	if drive != "" {
		// Solo discos fijos de este equipo: nunca una ruta que mande la interfaz.
		if !disk.IsFixed(drive) {
			return fmt.Errorf("disco no disponible: %s", drive)
		}
		if usage, err = disk.Of(drive); err != nil {
			return err
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	tracker := &scanner.Tracker{}
	catalog := rules.New(rules.EnvFromOS())
	// El resultado vigente se vuelve el escaneo anterior: con el próximo terminado
	// se puede comparar qué creció.
	if s.result != nil {
		s.previous = &previousScan{result: s.result, at: s.completed}
	}
	s.state, s.err, s.tracker, s.cancel, s.result = stateScanning, "", tracker, cancel, nil
	s.generation++
	s.drive = usage.Drive

	go func() {
		defer cancel()
		root := usage.Drive + `\`
		if scanRootOverride != "" {
			root = scanRootOverride
		}
		// Si la lectura del índice NTFS no se pudo completar y hubo que empezar
		// de nuevo, la interfaz consulta otro tracker: se cambia por debajo.
		result, err := scanResult(ctx, usage.Drive, root, tracker, func(next *scanner.Tracker) {
			s.mu.Lock()
			s.tracker = next
			s.mu.Unlock()
		})

		var report devtrash.Report
		if err == nil {
			s.setState(stateAnalyzing)
			report, err = devtrash.Analyze(ctx, result, catalog)
		}

		s.mu.Lock()
		defer s.mu.Unlock()
		switch {
		case errors.Is(err, context.Canceled):
			s.state = stateCanceled
		case err != nil:
			s.state, s.err = stateFailed, err.Error()
		default:
			findings := make(map[string]devtrash.Finding, len(report.Findings))
			for _, finding := range report.Findings {
				findings[finding.Path] = finding
			}
			s.state, s.result, s.catalog, s.report, s.findings = stateDone, result, catalog, report, findings
			s.completed = time.Now()
		}
	}()
	return nil
}

// scanResult levanta el árbol del disco: primero intenta leer el índice NTFS (MFT)
// directo, que es mucho más rápido; si no está disponible (sin administrador, disco
// que no es NTFS, volumen que no se abre) o falla a la mitad, recorre el disco como
// siempre.
func scanResult(ctx context.Context, drive, root string, tracker *scanner.Tracker, swap func(*scanner.Tracker)) (*scanner.Result, error) {
	if scanRootOverride == "" && mft.Available(drive) {
		if result, err := scanFromMft(ctx, drive, tracker); err == nil {
			return result, nil
		}
		// El avance empezó de nuevo: la interfaz consulta el tracker nuevo.
		tracker = &scanner.Tracker{}
		swap(tracker)
	}
	return scanner.ScanWith(ctx, root, tracker, scanner.Options{SkipCandidates: devtrash.SkipForDuplicates})
}

// scanFromMft lee la MFT del disco y arma el árbol con ella. Marca las fases
// para que la interfaz muestre qué está pasando: la lectura del índice trae su
// porcentaje real (se sabe cuánto mide la tabla), y el armado del árbol se
// anuncia aparte porque es lo que tarda después de leer.
func scanFromMft(ctx context.Context, drive string, tracker *scanner.Tracker) (*scanner.Result, error) {
	path := drive + `\`
	tracker.SetCurrent(path)
	tracker.SetPhase(scanner.PhaseIndex)
	records, err := mft.Read(ctx, drive, func(rec mft.Record) {
		tracker.Count(rec.IsDir, rec.Allocated)
	}, func(read, total int64) {
		tracker.SetBytes(read, total)
	})
	if err != nil {
		return nil, err
	}
	tracker.SetPhase(scanner.PhaseBuild)
	result := scanner.Build(records, path, tracker, scanner.Options{SkipCandidates: devtrash.SkipForDuplicates})
	tracker.SetPhase("")
	return result, nil
}

func (s *ScanService) setState(state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = state
}

// Cancel detiene el escaneo en curso.
func (s *ScanService) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.isRunning() {
		s.cancel()
	}
}

// Status devuelve el estado y el avance actuales.
func (s *ScanService) Status() ScanStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	status := ScanStatus{State: s.state, Error: s.err}
	if status.State == "" {
		status.State = stateIdle
	}
	if s.tracker != nil {
		status.Progress = s.tracker.Snapshot()
	}
	return status
}

// Summary devuelve el resumen del último escaneo terminado.
func (s *ScanService) Summary() (ScanReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result == nil {
		return ScanReport{}, errNoScan
	}

	summary := s.result.Summary()
	advice := make(map[string]rules.Advice)
	s.addAdvice(advice, summary.TopFiles)
	s.addAdvice(advice, summary.TopDirs)
	return ScanReport{Summary: summary, Advice: advice, Dev: s.report}, nil
}

// oldFilesLimit es el tope de la lista de archivos sin abrir: con más, la
// lista deja de caber en la pantalla y no aporta nada.
const oldFilesLimit = 200

// OldFiles lista los archivos que no se abren desde hace days días, del más
// pesado al más ligero. Los días vienen de una lista fija de la interfaz; se
// acotan por si acaso.
func (s *ScanService) OldFiles(days int64) (scanner.OldFiles, error) {
	if days < 1 {
		days = 1
	}
	if days > 3650 {
		days = 3650
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result == nil {
		return scanner.OldFiles{}, errNoScan
	}
	cutoff := time.Now().Unix() - days*24*3600
	return s.result.OldFiles(cutoff, oldFilesLimit), nil
}

// Listing devuelve el contenido de una carpeta del último escaneo.
func (s *ScanService) Listing(path string) (FolderView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result == nil {
		return FolderView{}, errNoScan
	}

	listing, err := s.result.Listing(path)
	if err != nil {
		return FolderView{}, err
	}
	advice := make(map[string]rules.Advice)
	s.addAdvice(advice, listing.Dirs)
	s.addAdvice(advice, listing.FileItems)
	return FolderView{Listing: listing, Advice: advice}, nil
}

// Tree devuelve el mapa de una carpeta del último escaneo.
func (s *ScanService) Tree(path string) (TreeView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result == nil {
		return TreeView{}, errNoScan
	}
	node, parent, err := s.result.Tree(path, treeDepth)
	if err != nil {
		return TreeView{}, err
	}
	advice := make(map[string]rules.Advice)
	var collect func(scanner.TreeNode)
	collect = func(item scanner.TreeNode) {
		s.addAdvice(advice, []scanner.Entry{{Path: item.Path, IsDir: item.IsDir}})
		for _, child := range item.Children {
			collect(child)
		}
	}
	collect(node)
	return TreeView{Node: node, Parent: parent, Advice: advice}, nil
}

var errNoScan = errors.New("no hay escaneo terminado")

// addAdvice agrega lo que se sabe de cada ruta. Lo detectado como basura dev manda
// sobre el catálogo general porque ya revisó git y el proyecto.
func (s *ScanService) addAdvice(advice map[string]rules.Advice, entries []scanner.Entry) {
	for _, entry := range entries {
		if finding, ok := s.findings[entry.Path]; ok {
			advice[entry.Path] = finding.Advice
		} else if explained, ok := s.catalog.Explain(entry.Path, entry.IsDir); ok {
			advice[entry.Path] = explained
		}
	}
}

func (s *ScanService) isBusy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.isRunning()
}

// scannedIsDir dice si el último escaneo vio la ruta y si era una carpeta.
func (s *ScanService) scannedIsDir(path string) (isDir, known bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result == nil {
		return false, false
	}
	entry, ok := s.result.Find(path)
	return entry.IsDir, ok
}

func (s *ScanService) scannedSize(path string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result == nil {
		return 0
	}
	entry, _ := s.result.Find(path)
	return entry.Size
}

func (s *ScanService) finding(path string) (devtrash.Finding, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	finding, ok := s.findings[path]
	return finding, ok
}

// classify devuelve el semáforo actual de una ruta. Consulta git de nuevo, así que
// corre sin el candado.
func (s *ScanService) classify(ctx context.Context, path string, isDir bool) (rules.Advice, bool) {
	s.mu.Lock()
	finding, isFinding := s.findings[path]
	catalog := s.catalog
	s.mu.Unlock()
	if catalog == nil {
		return rules.Advice{}, false
	}
	if isFinding {
		return devtrash.Recheck(ctx, finding, catalog)
	}
	return catalog.Explain(path, isDir)
}

// candidates devuelve los archivos que podrían tener copias y de qué escaneo son.
func (s *ScanService) candidates() ([]scanner.Candidate, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.result == nil {
		return nil, s.generation, errNoScan
	}
	return s.result.Candidates(), s.generation, nil
}

// searchName busca por nombre en el índice del último escaneo. La búsqueda corre
// fuera del candado porque el árbol ya no cambia; el consejo se lee del reporte
// vigente, y un escaneo nuevo lo invalida por generación.
func (s *ScanService) searchName(filter scanner.NameFilter) (scanner.NameMatch, map[string]rules.Advice, error) {
	s.mu.Lock()
	result := s.result
	findings, catalog := s.findings, s.catalog
	s.mu.Unlock()
	if result == nil {
		return scanner.NameMatch{}, nil, errNoScan
	}
	match := result.SearchName(filter)
	advice := make(map[string]rules.Advice, len(match.Results))
	for _, entry := range match.Results {
		if finding, ok := findings[entry.Path]; ok {
			advice[entry.Path] = finding.Advice
		} else if explained, ok := catalog.Explain(entry.Path, entry.IsDir); ok {
			advice[entry.Path] = explained
		}
	}
	return match, advice, nil
}

// fileSpecs lista todos los archivos del último escaneo, para buscar en su
// contenido. El árbol no cambia después del escaneo, así que puede correr sin candado.
func (s *ScanService) fileSpecs() ([]search.Spec, int, error) {
	s.mu.Lock()
	result := s.result
	generation := s.generation
	s.mu.Unlock()
	if result == nil {
		return nil, generation, errNoScan
	}
	specs := make([]search.Spec, 0, 1024)
	result.WalkFiles(func(file scanner.FileSpec) bool {
		specs = append(specs, search.Spec{Path: file.Path, Size: file.Size, CloudOnly: file.CloudOnly})
		return true
	})
	return specs, generation, nil
}

// photoCandidates lista todos los archivos del último escaneo con lo que las
// fotos necesitan. El filtrado fino vive en photos.Find, que cuenta los que
// salta y por qué.
func (s *ScanService) photoCandidates() ([]photos.File, int, error) {
	s.mu.Lock()
	result := s.result
	generation := s.generation
	s.mu.Unlock()
	if result == nil {
		return nil, generation, errNoScan
	}
	files := make([]photos.File, 0, 1024)
	result.WalkFiles(func(spec scanner.FileSpec) bool {
		files = append(files, photos.File{
			Path: spec.Path, Size: spec.Allocated, Modified: spec.Modified, CloudOnly: spec.CloudOnly,
		})
		return true
	})
	return files, generation, nil
}

// explainAt dice el consejo vigente de una ruta, sin volver a consultar git.
// Sirve para anotar resultados de búsqueda con el mismo semáforo del escaneo.
func (s *ScanService) explainAt(path string) (rules.Advice, bool) {
	s.mu.Lock()
	findings, catalog := s.findings, s.catalog
	s.mu.Unlock()
	if catalog == nil {
		return rules.Advice{}, false
	}
	if finding, ok := findings[path]; ok {
		return finding.Advice, true
	}
	return catalog.Explain(path, false)
}

func (s *ScanService) currentGeneration() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.generation
}

func (s *ScanService) currentCatalog() *rules.Catalog {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.catalog
}

func (s *ScanService) scannedDrive() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.drive
}

// Elevated dice si la app va con permisos de administrador, que abren la
// lectura del índice NTFS: el escaneo rápido.
func (s *ScanService) Elevated() bool {
	return perf.Elevated()
}

// Umbrales de la comparación: los cambios de menos que esto no aparecen, para que
// la lista no se llene de ruido.
const (
	growthMinimum = 1024 * 1024
	growthLimit   = 200
)

// ScanChange es un archivo que apareció, creció, bajó o se fue entre el escaneo
// anterior y el actual. Delta es el cambio en lo que ocupa en disco.
type ScanChange struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Kind   string `json:"kind"` // "new" | "grew" | "shrank" | "gone"
	Delta  int64  `json:"delta"`
	Size   int64  `json:"size"`
	Before int64  `json:"before"`
}

// GrowthReport es la comparación entre dos escaneos del mismo disco.
type GrowthReport struct {
	Available  bool                    `json:"available"`
	PreviousAt int64                   `json:"previousAt"`
	Total      int64                   `json:"total"`
	Changes    []ScanChange            `json:"changes"`
	Advice     map[string]rules.Advice `json:"advice"`
	MoreCount  int64                   `json:"moreCount"`
}

// Changes compara el escaneo vigente con el anterior, archivo por archivo por
// ruta. La comparación corre fuera del candado: los árboles ya no cambian, y el
// resultado se guarda por generación para no repetirla.
func (s *ScanService) Changes() GrowthReport {
	s.mu.Lock()
	if s.result == nil || s.previous == nil {
		s.mu.Unlock()
		return GrowthReport{}
	}
	if s.growth.computed && s.growth.generation == s.generation {
		report := s.growth.report
		s.mu.Unlock()
		return report
	}
	before := s.previous.result
	previousAt := s.previous.at
	current := s.result
	generation := s.generation
	findings, catalog := s.findings, s.catalog
	s.mu.Unlock()

	report := GrowthReport{Available: true, Changes: []ScanChange{}, Advice: map[string]rules.Advice{}}
	if before.Summary().Root != current.Summary().Root {
		// Compararon discos o carpetas distintas: no hay comparación posible.
		report.Available = false
	} else {
		report.PreviousAt = previousAt.Unix()
		beforeSizes := make(map[string]int64, before.Summary().Files)
		before.WalkFiles(func(spec scanner.FileSpec) bool {
			beforeSizes[strings.ToLower(spec.Path)] = spec.Allocated
			return true
		})

		var total, count int64
		var shown []ScanChange
		keep := func(change ScanChange) {
			total += change.Delta
			count++
			if len(shown) < growthLimit {
				shown = append(shown, change)
			}
		}
		current.WalkFiles(func(spec scanner.FileSpec) bool {
			key := strings.ToLower(spec.Path)
			old, ok := beforeSizes[key]
			if !ok {
				if spec.Allocated >= growthMinimum {
					keep(ScanChange{
						Path: spec.Path, Name: filepath.Base(spec.Path), Kind: "new",
						Delta: spec.Allocated, Size: spec.Allocated,
					})
				}
				return true
			}
			delete(beforeSizes, key)
			if delta := spec.Allocated - old; delta != 0 && abs(delta) >= growthMinimum {
				kind := "grew"
				if delta < 0 {
					kind = "shrank"
				}
				keep(ScanChange{
					Path: spec.Path, Name: filepath.Base(spec.Path), Kind: kind,
					Delta: delta, Size: spec.Allocated, Before: old,
				})
			}
			return true
		})
		// Lo que quedó en el mapa del escaneo anterior ya no está: se fue.
		for path, old := range beforeSizes {
			if old >= growthMinimum {
				keep(ScanChange{Path: path, Name: filepath.Base(path), Kind: "gone", Delta: -old, Before: old})
			}
		}
		slices.SortFunc(shown, func(a, b ScanChange) int {
			switch {
			case abs(a.Delta) > abs(b.Delta):
				return -1
			case abs(a.Delta) < abs(b.Delta):
				return 1
			}
			return 0
		})
		report.Total = total
		report.Changes = shown
		report.MoreCount = count - int64(len(shown))
		entries := make([]scanner.Entry, len(shown))
		for i, change := range shown {
			entries[i] = scanner.Entry{Name: change.Name, Path: change.Path, Size: change.Size, Files: 1}
		}
		for _, entry := range entries {
			if finding, ok := findings[entry.Path]; ok {
				report.Advice[entry.Path] = finding.Advice
			} else if explained, ok := catalog.Explain(entry.Path, entry.IsDir); ok {
				report.Advice[entry.Path] = explained
			}
		}
	}

	s.mu.Lock()
	s.growth = growthCache{generation: generation, computed: true, report: report}
	s.mu.Unlock()
	return report
}

func abs(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}
