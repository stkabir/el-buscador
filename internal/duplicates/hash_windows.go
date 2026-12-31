package duplicates

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

const (
	// Pide leer sin traer el archivo desde almacenamiento remoto.
	fileFlagOpenNoRecall = 0x00100000

	cloudOnlyAttrs = windows.FILE_ATTRIBUTE_RECALL_ON_OPEN |
		windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS |
		windows.FILE_ATTRIBUTE_OFFLINE

	reparseTagCloudMask = 0xFFFF0FFF
	reparseTagCloud     = 0x9000001A
	reparseTagOneDrive  = 0x80000021
)

// ErrCloudOnly significa que leer el archivo dispararía una descarga.
var ErrCloudOnly = errors.New("archivo solo en la nube")

// openInfo son los datos de un archivo abierto.
type openInfo = windows.ByHandleFileInformation

func longPath(path string) string {
	if strings.HasPrefix(path, `\\`) {
		return path
	}
	return `\\?\` + path
}

// checkReadable solo consulta atributos, así que no descarga nada.
func checkReadable(path string) error {
	wide, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return err
	}
	var data windows.Win32finddata
	handle, err := windows.FindFirstFile(wide, &data)
	if err != nil {
		return fmt.Errorf("leer %q: %w", path, err)
	}
	windows.FindClose(handle)

	if data.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return ErrLink
	}
	if data.FileAttributes&cloudOnlyAttrs != 0 {
		return ErrCloudOnly
	}
	if data.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		tag := data.Reserved0
		if tag&reparseTagCloudMask != reparseTagCloud && tag != reparseTagOneDrive {
			return ErrLink
		}
	}
	return nil
}

// openForRead abre sin bloquear a otros programas, sin seguir enlaces y sin traer
// nada de la nube. Revisa atributos antes y después de abrir: el archivo pudo cambiar
// de estado desde el escaneo.
func openForRead(path string) (*os.File, windows.ByHandleFileInformation, error) {
	var info windows.ByHandleFileInformation
	if err := checkReadable(path); err != nil {
		return nil, info, err
	}
	wide, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return nil, info, err
	}
	handle, err := windows.CreateFile(wide, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_SEQUENTIAL_SCAN|windows.FILE_FLAG_OPEN_REPARSE_POINT|fileFlagOpenNoRecall, 0)
	if err != nil {
		return nil, info, fmt.Errorf("abrir %q: %w", path, err)
	}
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		windows.CloseHandle(handle)
		return nil, info, fmt.Errorf("leer %q: %w", path, err)
	}
	if info.FileAttributes&cloudOnlyAttrs != 0 {
		windows.CloseHandle(handle)
		return nil, info, ErrCloudOnly
	}
	return os.NewFile(uintptr(handle), path), info, nil
}

func sizeOf(info windows.ByHandleFileInformation) int64 {
	return int64(info.FileSizeHigh)<<32 | int64(info.FileSizeLow)
}

func sameFile(a, b openInfo) bool {
	return a.VolumeSerialNumber == b.VolumeSerialNumber &&
		a.FileIndexHigh == b.FileIndexHigh && a.FileIndexLow == b.FileIndexLow
}

// inTrash indica si path ya está en la papelera.
func inTrash(path string) bool { return strings.Contains(strings.ToLower(path), `\$recycle.bin\`) }
