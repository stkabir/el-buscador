//go:build darwin && !cgo

package actions

import "errors"

// trashItem se niega: sin cgo no hay cómo llamar a la papelera de macOS. Los paquetes que
// se publican siempre se compilan con cgo.
func trashItem(string) (string, error) {
	return "", errors.New("esta compilación no incluye la papelera de macOS")
}
