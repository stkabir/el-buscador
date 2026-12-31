//go:build darwin || linux

package disk

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/unix"

	"el-buscador/internal/paths"
)

const systemRoot = "/"

// System devuelve el espacio del disco del sistema.
func System() (Usage, error) { return Of(systemRoot) }

// Of devuelve el espacio del disco montado en drive.
func Of(drive string) (Usage, error) {
	// Una ruta relativa dependería de dónde se abrió la app.
	if !filepath.IsAbs(drive) {
		return Usage{}, fmt.Errorf("ruta de disco %q", drive)
	}
	var stat unix.Statfs_t
	if err := unix.Statfs(drive, &stat); err != nil {
		return Usage{}, fmt.Errorf("leer disco %q: %w", drive, err)
	}
	unit := uint64(blockUnit(&stat))
	return Usage{
		Drive: drive, Total: uint64(stat.Blocks) * unit,
		// Bavail y no Bfree: lo reservado para el sistema no lo puedes usar.
		Free: uint64(stat.Bavail) * unit, System: drive == systemRoot,
	}, nil
}

// Fixed lista los discos de este equipo, con el del sistema primero. Deja fuera los de
// red, los virtuales y los extraíbles.
func Fixed() ([]Usage, error) {
	system, err := System()
	if err != nil {
		return nil, err
	}
	drives := []Usage{system}
	for _, point := range fixedMounts() {
		if point == systemRoot {
			continue
		}
		// Un disco que no responde no es motivo para fallar: se omite.
		if usage, err := Of(point); err == nil && usage.Total > 0 {
			drives = append(drives, usage)
		}
	}
	systemFirst(drives)
	return drives, nil
}

// Root es la carpeta raíz de un disco.
func Root(drive string) string { return drive }

// DriveOf devuelve el disco donde está path.
func DriveOf(path string) string { return driveOf(path, fixedMounts()) }

func driveOf(path string, mounts []string) string {
	best := systemRoot
	for _, point := range mounts {
		if len(point) > len(best) && (paths.Same(path, point) || paths.Inside(path, point)) {
			best = point
		}
	}
	return best
}
