package disk

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func systemDrive() string {
	if drive := os.Getenv("SystemDrive"); drive != "" {
		return drive
	}
	return "C:"
}

// System devuelve el espacio del disco donde está instalado Windows.
func System() (Usage, error) { return Of(systemDrive()) }

// Of devuelve el espacio de un disco, como "D:".
func Of(drive string) (Usage, error) {
	path, err := windows.UTF16PtrFromString(drive + `\`)
	if err != nil {
		return Usage{}, fmt.Errorf("ruta de disco %q: %w", drive, err)
	}

	var free, total uint64
	if err := windows.GetDiskFreeSpaceEx(path, &free, &total, nil); err != nil {
		return Usage{}, fmt.Errorf("leer disco %q: %w", drive, err)
	}

	return Usage{Drive: drive, Total: total, Free: free, System: strings.EqualFold(drive, systemDrive())}, nil
}

// Fixed lista los discos fijos, con el del sistema primero. Deja fuera los de red y
// los extraíbles: no tienen papelera confiable y se pueden ir a medio escaneo.
func Fixed() ([]Usage, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, fmt.Errorf("listar discos: %w", err)
	}
	drives := []Usage{}
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		drive := string(rune('A'+i)) + ":"
		root, err := windows.UTF16PtrFromString(drive + `\`)
		if err != nil || windows.GetDriveType(root) != windows.DRIVE_FIXED {
			continue
		}
		// Un disco fijo sin montar no es motivo para fallar: se omite.
		if usage, err := Of(drive); err == nil {
			drives = append(drives, usage)
		}
	}
	systemFirst(drives)
	return drives, nil
}

// Root es la carpeta raíz de un disco: "D:\" para "D:".
func Root(drive string) string { return drive + `\` }

// DriveOf devuelve el disco donde está path, como "D:".
func DriveOf(path string) string { return filepath.VolumeName(path) }
