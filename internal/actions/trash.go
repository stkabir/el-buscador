package actions

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
)

// ErrWouldDeletePermanently significa que el sistema no podía usar la papelera y
// que se detuvo la operación antes de borrar.
var ErrWouldDeletePermanently = errors.New("la papelera no acepta este elemento")

// ErrInUse significa que otro programa tiene abierto el elemento.
var ErrInUse = errors.New("elemento en uso")

// ErrCanceled significa que la operación se canceló antes de tocar el elemento.
var ErrCanceled = errors.New("cancelado")

// BinSpace describe la papelera de un disco. Room es lo que cabe sin que el sistema
// descarte, de forma permanente, lo más viejo que ya tiene.
type BinSpace struct {
	Capacity int64 `json:"capacity"`
	Used     int64 `json:"used"`
	Room     int64 `json:"room"`
	Known    bool  `json:"known"`
}

// measure suma lo que hay en path sin seguir enlaces y sin abrir archivos.
func measure(ctx context.Context, path string) (int64, error) {
	var total int64
	err := filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			return nil // lo ilegible no cambia la decisión: el veto sigue activo
		}
		if entry.Type().IsRegular() {
			if info, err := entry.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	if errors.Is(err, context.Canceled) {
		return 0, err
	}
	return total, nil
}
