package actions

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows"

	"el-buscador/internal/rules"
)

// isPlainPath acepta solo rutas absolutas limpias tipo C:\a\b. Rechaza rutas de
// red o de dispositivo y flujos alternos (archivo.txt:oculto).
func isPlainPath(path string) bool {
	if len(path) < 3 || path[1] != ':' || path[2] != '\\' {
		return false
	}
	letter := path[0] | 0x20
	if letter < 'a' || letter > 'z' || filepath.Clean(path) != path {
		return false
	}
	return !strings.ContainsAny(path[2:], `:*?"<>|/`)
}

// rootFolders son nombres que nunca se tocan, ni lo que tienen dentro, en la raíz de
// cualquier disco: un programa instalado en D: se rompe igual que en C:.
var rootFolders = []string{
	"$recycle.bin", "system volume information", "recovery", "boot", "efi",
	"pagefile.sys", "swapfile.sys", "hiberfil.sys",
	"windows", "program files", "program files (x86)", "programdata",
}

// systemFolders son las carpetas de este Windows, estén donde estén.
func systemFolders(env rules.Env) []string {
	folders := []string{env.Windir, env.ProgramData}
	return append(folders, env.ProgramFiles...)
}

var homeFolders = []string{"appdata", "desktop", "documents", "downloads", "music", "pictures", "videos"}

// isProtected bloquea las rutas de sistema. Sin los datos del sistema no se puede
// saber qué es seguro, así que bloquea todo.
func isProtected(env rules.Env, path string) bool {
	if env.SystemDrive == "" || env.Windir == "" || env.Home == "" {
		return true
	}
	norm := strings.ToLower(path)
	root := filepath.VolumeName(norm) + `\`
	if norm == root {
		return true
	}

	relative := norm[len(root):]
	first, _, _ := strings.Cut(relative, `\`)
	if slices.Contains(rootFolders, first) {
		return true
	}
	// La carpeta sincronizada completa nunca: borrarla se propaga a toda la nube.
	if first == relative && (first == "users" || rules.IsSyncFolderName(first)) {
		return true
	}

	folders := systemFolders(env)
	for _, folder := range folders {
		if folder == "" {
			continue
		}
		base := strings.ToLower(filepath.Clean(folder))
		if norm == base || strings.HasPrefix(norm, base+`\`) {
			return true
		}
	}

	// Una carpeta que contiene algo vital tampoco se puede borrar.
	vitals := append(folders, env.Home, env.LocalAppData, env.AppData)
	for _, vital := range append(vitals, env.SyncRoots...) {
		if vital != "" && strings.HasPrefix(strings.ToLower(filepath.Clean(vital))+`\`, norm+`\`) {
			return true
		}
	}

	home := strings.ToLower(filepath.Clean(env.Home))
	switch filepath.Dir(norm) {
	case filepath.Dir(home), filepath.Join(home, "appdata"):
		return true // un perfil de usuario, o AppData\Local y similares
	case home:
		name := filepath.Base(norm)
		return slices.Contains(homeFolders, name) || rules.IsSyncFolderName(name)
	}
	return false
}

const (
	reparseTagCloudMask = 0xFFFF0FFF
	reparseTagCloud     = 0x9000001A
	reparseTagOneDrive  = 0x80000021
)

// inspect solo consulta atributos, así que no descarga archivos que están en la nube.
func inspect(path string) (pathInfo, error) {
	wide, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return pathInfo{}, refuse(CodeInvalidPath)
	}
	var data windows.Win32finddata
	handle, err := windows.FindFirstFile(wide, &data)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return pathInfo{}, refuse(CodeMissing)
		}
		return pathInfo{}, fmt.Errorf("leer %q: %w", path, err)
	}
	windows.FindClose(handle)

	info := pathInfo{isDir: data.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0}
	if data.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		// Solo se aceptan los marcadores de archivos en la nube. Lo demás se trata
		// como enlace: symlinks, junctions y etiquetas desconocidas.
		tag := data.Reserved0
		info.link = tag&reparseTagCloudMask != reparseTagCloud && tag != reparseTagOneDrive
	}
	return info, nil
}

// finalPath resuelve la ruta real sin seguir el último enlace ni abrir su contenido.
func finalPath(path string) (string, error) {
	wide, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", refuse(CodeInvalidPath)
	}
	handle, err := windows.CreateFile(wide, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return "", fmt.Errorf("abrir %q: %w", path, err)
	}
	defer windows.CloseHandle(handle)

	buffer := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], uint32(len(buffer)), 0)
	if err != nil {
		return "", fmt.Errorf("resolver %q: %w", path, err)
	}
	return strings.TrimPrefix(windows.UTF16ToString(buffer[:n]), `\\?\`), nil
}

// isFixedDrive descarta discos de red y extraíbles: no tienen papelera confiable.
func isFixedDrive(path string) bool {
	wide, err := windows.UTF16PtrFromString(filepath.VolumeName(path) + `\`)
	if err != nil {
		return false
	}
	return windows.GetDriveType(wide) == windows.DRIVE_FIXED
}
