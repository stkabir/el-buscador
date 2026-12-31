// Package localfile abre archivos para leerlos sin traer nada de la nube.
package localfile

import (
	"os"
	"strings"
)

// Open abre un archivo para leerlo. Quien llama ya descartó los que están solo en la
// nube con lo que vio el escaneo.
func Open(path string) (*os.File, error) { return os.Open(longPath(path)) }

// longPath evita el límite de 260 caracteres de Windows.
func longPath(path string) string {
	if strings.HasPrefix(path, `\\`) {
		return path
	}
	return `\\?\` + path
}
