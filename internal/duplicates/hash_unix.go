//go:build darwin || linux

package duplicates

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"

	"el-buscador/internal/actions"
	"el-buscador/internal/localfile"
)

// ErrCloudOnly significa que leer el archivo dispararía una descarga.
var ErrCloudOnly = localfile.ErrCloudOnly

// openInfo son los datos de un archivo abierto.
type openInfo = unix.Stat_t

// openForRead abre sin seguir enlaces y sin traer nada de la nube.
func openForRead(path string) (*os.File, openInfo, error) {
	file, info, err := localfile.OpenStat(path)
	if errors.Is(err, localfile.ErrNotRegular) {
		return nil, info, ErrLink
	}
	return file, info, err
}

func sizeOf(info openInfo) int64 { return info.Size }

func sameFile(a, b openInfo) bool { return a.Dev == b.Dev && a.Ino == b.Ino }

// inTrash indica si path ya está en la papelera.
func inTrash(path string) bool { return actions.InTrash(path) }
