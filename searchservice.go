package main

import (
	"context"
	"errors"
	"strings"
	"sync"

	"el-buscador/internal/actions"
	"el-buscador/internal/rules"
	"el-buscador/internal/scanner"
	"el-buscador/internal/search"
)

const (
	searchIdle      = "idle"
	searchSearching = "searching"
	searchDone      = "done"
	searchFailed    = "failed"
)

// NameSearch es el resultado de una búsqueda por nombre, con el consejo de cada
// ruta.
type NameSearch struct {
	scanner.NameMatch
	Advice map[string]rules.Advice `json:"advice"`
}

// ContentStatus es el estado que el frontend consulta durante una búsqueda de
// contenido.
type ContentStatus struct {
	State    string          `json:"state"`
	Error    string          `json:"error"`
	Progress search.Progress `json:"progress"`
}

// ContentReport es el resultado de una búsqueda de contenido, con el consejo de
// cada archivo con coincidencias.
type ContentReport struct {
	search.Report
	Advice map[string]rules.Advice `json:"advice"`
}

// SearchService busca por nombre al instante y por contenido en segundo plano,
// siempre sobre el índice del último escaneo.
type SearchService struct {
	scan *ScanService

	mu         sync.Mutex
	state      string
	err        string
	cancel     context.CancelFunc
	tracker    *search.Tracker
	report     search.Report
	generation int
}

// Name busca por nombre en el índice del último escaneo. Es síncrono: la lista
// vive en memoria y no hay progreso que seguir.
func (s *SearchService) Name(query string, minSize int64, exts []string, limit int) (NameSearch, error) {
	match, advice, err := s.scan.searchName(scanner.NameFilter{
		Query: query, MinSize: minSize, Exts: exts, Limit: limit,
	})
	if err != nil {
		return NameSearch{}, err
	}
	return NameSearch{NameMatch: match, Advice: advice}, nil
}

// StartContent busca un texto dentro de los archivos del último escaneo, en segundo
// plano. Si ya hay una búsqueda en curso, no hace nada.
func (s *SearchService) StartContent(query string, exts []string, anyFile bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Si hubo un escaneo nuevo, la búsqueda anterior ya no cuenta como en curso.
	s.syncGeneration()
	if s.state == searchSearching {
		return nil
	}
	if strings.TrimSpace(query) == "" {
		return errors.New("escribe el texto a buscar")
	}
	if s.scan.isBusy() {
		return errors.New("hay un escaneo en curso")
	}
	specs, generation, err := s.scan.fileSpecs()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	tracker := &search.Tracker{}
	options := search.Options{Query: query, Exts: exts, AnyFile: anyFile}
	s.state, s.err, s.cancel, s.tracker = searchSearching, "", cancel, tracker
	s.report = search.Report{}
	s.generation = generation

	go func() {
		defer cancel()
		report, err := search.Search(ctx, specs, options, tracker)

		s.mu.Lock()
		defer s.mu.Unlock()
		// Un escaneo nuevo pudo empezar mientras tanto: este resultado ya no sirve.
		if s.generation != generation {
			return
		}
		if err != nil {
			s.state, s.err = searchFailed, err.Error()
			return
		}
		s.state, s.report = searchDone, report
	}()
	return nil
}

// syncGeneration invalida lo calculado si hubo un escaneo nuevo.
func (s *SearchService) syncGeneration() {
	if s.state == "" || s.state == searchIdle {
		return
	}
	if s.generation != s.scan.currentGeneration() {
		if s.cancel != nil {
			s.cancel()
		}
		s.state, s.report = searchIdle, search.Report{}
	}
}

// ContentStatus devuelve el estado y el avance actuales.
func (s *SearchService) ContentStatus() ContentStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncGeneration()
	status := ContentStatus{State: s.state, Error: s.err}
	if status.State == "" {
		status.State = searchIdle
	}
	if s.tracker != nil {
		status.Progress = s.tracker.Snapshot()
	}
	return status
}

// CancelContent detiene la búsqueda en curso. Lo alcanzado se reporta.
func (s *SearchService) CancelContent() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == searchSearching && s.cancel != nil {
		s.cancel()
	}
}

// ContentReport devuelve el resultado de la última búsqueda de contenido.
func (s *SearchService) ContentReport() (ContentReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncGeneration()
	if s.state != searchDone {
		return ContentReport{}, errNoScan
	}
	advice := make(map[string]rules.Advice, len(s.report.Matches))
	for _, match := range s.report.Matches {
		if explained, ok := s.scan.explainAt(match.Path); ok {
			advice[match.Path] = explained
		}
	}
	return ContentReport{Report: s.report, Advice: advice}, nil
}

// Reveal muestra un resultado en el Explorador. Solo lee.
func (s *SearchService) Reveal(path string) error {
	return actions.Reveal(path)
}
