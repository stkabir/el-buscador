package actions

import "strings"

func inHomeTrash(string) bool { return false }

// MoveToTrash manda path a la papelera y devuelve dónde quedó. Usa la función oficial de
// macOS, que nunca borra: si el disco no tiene papelera, falla y el elemento sigue en su
// lugar.
func MoveToTrash(path string, canceled func() bool) (string, error) {
	if canceled() {
		return "", ErrCanceled
	}
	if strings.ContainsRune(path, 0) {
		return "", refuse(CodeInvalidPath)
	}
	trashed, err := trashItem(path)
	if err != nil {
		return "", trashError(err)
	}
	return confirmTrashed(path, trashed)
}
