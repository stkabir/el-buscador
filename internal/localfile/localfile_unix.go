//go:build darwin || linux

// Package localfile abre archivos para leerlos sin traer nada de la nube.
package localfile

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// ErrCloudOnly significa que leer el archivo dispararía una descarga.
var ErrCloudOnly = errors.New("archivo solo en la nube")

// ErrNotRegular significa que la ruta es un enlace, una carpeta o un dispositivo.
var ErrNotRegular = errors.New("no es un archivo normal")

// Open abre un archivo para leerlo, sin seguir enlaces y sin traer nada de la nube.
func Open(path string) (*os.File, error) {
	file, _, err := OpenStat(path)
	return file, err
}

// OpenStat es Open y además devuelve los datos del archivo abierto. Revisa antes y
// después de abrir: el archivo pudo cambiar de estado desde el escaneo.
func OpenStat(path string) (*os.File, unix.Stat_t, error) {
	var stat unix.Stat_t
	if err := unix.Lstat(path, &stat); err != nil {
		return nil, stat, &os.PathError{Op: "lstat", Path: path, Err: err}
	}
	if err := check(&stat); err != nil {
		return nil, stat, fmt.Errorf("%q: %w", path, err)
	}
	// O_NONBLOCK evita quedarse esperando si en medio lo cambiaron por una tubería.
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, stat, &os.PathError{Op: "open", Path: path, Err: err}
	}
	if err := unix.Fstat(fd, &stat); err != nil {
		unix.Close(fd)
		return nil, stat, &os.PathError{Op: "fstat", Path: path, Err: err}
	}
	if err := check(&stat); err != nil {
		unix.Close(fd)
		return nil, stat, fmt.Errorf("%q: %w", path, err)
	}
	if err := unix.SetNonblock(fd, false); err != nil {
		unix.Close(fd)
		return nil, stat, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(fd), path), stat, nil
}

func check(stat *unix.Stat_t) error {
	if stat.Mode&unix.S_IFMT != unix.S_IFREG {
		return ErrNotRegular
	}
	if IsCloudOnly(stat) {
		return ErrCloudOnly
	}
	return nil
}
