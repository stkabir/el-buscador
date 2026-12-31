//go:build darwin || linux

package actions

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"el-buscador/internal/disk"
	"el-buscador/internal/paths"
	"el-buscador/internal/rules"
)

// isPlainPath acepta solo rutas absolutas limpias, sin ".." ni diagonales dobles.
func isPlainPath(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path && !strings.ContainsRune(path, 0)
}

// containers son carpetas que agrupan discos o usuarios. Lo de adentro sí se puede
// limpiar.
var containers = []string{"/home", "/Users", "/Volumes", "/media", "/mnt", "/run/media", "/srv"}

// diskFolders son de cada disco, y nunca se tocan ni ellas ni lo que tienen dentro.
var diskFolders = []string{
	"lost+found", ".Trashes", ".Spotlight-V100", ".fseventsd", ".DocumentRevisions-V100", ".TemporaryItems",
	// Un disco compartido con Windows.
	"$RECYCLE.BIN", "System Volume Information", "Windows", "Program Files", "Program Files (x86)", "ProgramData",
}

// isProtected bloquea las rutas de sistema. Sin los datos del sistema no se puede
// saber qué es seguro, así que bloquea todo.
func isProtected(env rules.Env, path string) bool {
	if env.SystemDrive == "" || !filepath.IsAbs(env.Home) || env.Home == "/" {
		return true
	}
	if path == "/" || InTrash(path) || rules.InsidePackage(path) || rules.InSystemFolder(env, path) {
		return true
	}

	home := filepath.Clean(env.Home)
	if !paths.Inside(path, home) {
		drive := "/"
		for _, candidate := range env.Drives {
			if len(candidate) > len(drive) && paths.Inside(path, candidate) {
				drive = candidate
			}
		}
		relative := strings.TrimPrefix(path[len(drive):], "/")
		first, _, _ := strings.Cut(relative, "/")
		if slices.ContainsFunc(diskFolders, func(name string) bool { return strings.EqualFold(name, first) }) {
			return true
		}
		// La carpeta sincronizada completa nunca: borrarla se propaga a toda la nube.
		if first == relative && rules.IsSyncFolderName(strings.ToLower(first)) {
			return true
		}
	}

	for _, tree := range keyFolders {
		folder := filepath.Join(home, tree)
		if paths.Same(path, folder) || paths.Inside(path, folder) {
			return true
		}
	}

	// Una carpeta vital, o que contiene algo vital, no se puede borrar.
	vitals := slices.Concat(rules.SystemFolders(), containers, env.Drives, env.TempDirs, env.Personal, env.SyncRoots,
		[]string{home, env.LocalAppData, env.AppData})
	for _, name := range homeFolders {
		vitals = append(vitals, filepath.Join(home, name))
	}
	for _, name := range keyFolders {
		vitals = append(vitals, filepath.Join(home, name))
	}
	for _, vital := range vitals {
		if vital != "" && (paths.Same(path, vital) || paths.Inside(vital, path)) {
			return true
		}
	}

	switch parent := filepath.Dir(path); {
	case paths.Same(parent, filepath.Dir(home)):
		return true // la carpeta de otro usuario
	case paths.Same(parent, home):
		return rules.IsSyncFolderName(strings.ToLower(filepath.Base(path)))
	default:
		return isAppFolder(home, parent)
	}
}

// inspect solo consulta los datos del elemento, así que no descarga archivos que están
// en la nube.
func inspect(path string) (pathInfo, error) {
	var stat unix.Stat_t
	if err := unix.Lstat(path, &stat); err != nil {
		if errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENOTDIR) {
			return pathInfo{}, refuse(CodeMissing)
		}
		return pathInfo{}, fmt.Errorf("leer %q: %w", path, err)
	}
	switch stat.Mode & unix.S_IFMT {
	case unix.S_IFDIR:
		return pathInfo{isDir: true}, nil
	case unix.S_IFREG:
		return pathInfo{}, nil
	case unix.S_IFLNK:
		return pathInfo{link: true}, nil
	}
	// Un socket o una tubería es de un programa que está abierto.
	return pathInfo{}, refuse(CodeInvalidPath)
}

// finalPath resuelve los enlaces de las carpetas de arriba, sin seguir el último.
func finalPath(path string) (string, error) {
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", fmt.Errorf("resolver %q: %w", path, err)
	}
	return paths.Join(parent, filepath.Base(path)), nil
}

// isFixedDrive descarta los discos de red y los virtuales: no tienen papelera confiable.
func isFixedDrive(path string) bool { return disk.OnFixed(path) }
