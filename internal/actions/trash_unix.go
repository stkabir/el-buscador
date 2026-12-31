//go:build darwin || linux

package actions

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// InTrash indica si path ya está en la papelera de algún disco.
func InTrash(path string) bool {
	parts := strings.Split(path, "/")
	return slices.ContainsFunc(parts, func(name string) bool {
		return name == ".Trash" || name == ".Trashes" || strings.HasPrefix(name, ".Trash-")
	}) || inHomeTrash(path)
}

// trashError traduce un error del sistema a algo que la interfaz sabe explicar.
func trashError(err error) error {
	switch {
	case errors.Is(err, unix.EACCES), errors.Is(err, unix.EPERM), errors.Is(err, unix.EROFS):
		return fmt.Errorf("sin permiso: %w (%v)", os.ErrPermission, err)
	case errors.Is(err, unix.EBUSY), errors.Is(err, unix.ETXTBSY):
		return ErrInUse
	}
	// Incluye EXDEV: la papelera quedó en otro disco. Copiar y luego borrar sería un
	// borrado permanente, así que no se hace.
	return fmt.Errorf("%w (%v)", ErrWouldDeletePermanently, err)
}

// confirmTrashed mira el disco después de mover: es lo único que dice qué pasó de verdad.
func confirmTrashed(path, trashed string) (string, error) {
	if _, err := os.Lstat(path); err == nil {
		return "", fmt.Errorf("%q sigue en su lugar", path)
	}
	if _, err := os.Lstat(trashed); err != nil {
		return "", fmt.Errorf("%q ya no está y no se pudo comprobar que quedó en la papelera: %w", path, err)
	}
	return trashed, nil
}
