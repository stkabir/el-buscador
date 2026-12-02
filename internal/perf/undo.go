package perf

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Undo guarda en un archivo cómo estaba cada ajuste antes de tocarlo, para poder
// revertirlo incluso después de cerrar la app.
type Undo struct {
	path string
	mu   sync.Mutex
}

func OpenUndo(path string) *Undo {
	return &Undo{path: path}
}

type undoFile struct {
	Entries map[string]Before `json:"entries"`
}

// Record anota el estado previo de un ajuste, pisando el anterior.
func (u *Undo) Record(id string, before Before) error {
	if u == nil {
		return nil
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	file, err := u.load()
	if err != nil {
		return err
	}
	if file.Entries == nil {
		file.Entries = map[string]Before{}
	}
	file.Entries[id] = before
	return u.save(file)
}

// Before devuelve el estado previo anotado para un ajuste.
func (u *Undo) Before(id string) (Before, bool, error) {
	if u == nil {
		return Before{}, false, nil
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	file, err := u.load()
	if err != nil {
		return Before{}, false, err
	}
	before, ok := file.Entries[id]
	return before, ok, nil
}

// Forget quita la anotación de un ajuste ya revertido.
func (u *Undo) Forget(id string) error {
	if u == nil {
		return nil
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	file, err := u.load()
	if err != nil {
		return err
	}
	if _, ok := file.Entries[id]; !ok {
		return nil
	}
	delete(file.Entries, id)
	return u.save(file)
}

func (u *Undo) load() (undoFile, error) {
	var file undoFile
	data, err := os.ReadFile(u.path)
	if err != nil {
		if os.IsNotExist(err) {
			return undoFile{Entries: map[string]Before{}}, nil
		}
		return file, err
	}
	if err := json.Unmarshal(data, &file); err != nil {
		// Un diario roto no detiene la app: se empieza de nuevo.
		return undoFile{Entries: map[string]Before{}}, nil
	}
	return file, nil
}

func (u *Undo) save(file undoFile) error {
	if err := os.MkdirAll(filepath.Dir(u.path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(file)
	if err != nil {
		return err
	}
	return os.WriteFile(u.path, data, 0o644)
}
