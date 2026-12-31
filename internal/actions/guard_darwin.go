package actions

import (
	"path/filepath"

	"el-buscador/internal/paths"
)

// homeFolders son las carpetas del usuario que nunca se borran completas.
var homeFolders = []string{
	"Applications", "Desktop", "Documents", "Downloads", "Library", "Movies", "Music", "Pictures", "Public", "Sites",
	".cache", ".config", ".local", ".local/bin", ".local/share", ".Trash",
}

// keyFolders tienen llaves y contraseñas: tampoco se toca lo que hay dentro.
var keyFolders = []string{".ssh", ".gnupg", "Library/Keychains"}

// isAppFolder protege las carpetas donde macOS guarda lo de todas las apps, como
// Library/Containers. Lo de cada app, más adentro, sí se puede limpiar.
func isAppFolder(home, parent string) bool {
	return paths.Same(parent, filepath.Join(home, "Library"))
}
