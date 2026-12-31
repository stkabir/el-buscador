//go:build darwin || linux

package paths

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// dataRoot es ~/Library/Application Support en Mac y ~/.config en Linux, o lo que diga
// XDG_CONFIG_HOME.
func dataRoot() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return os.TempDir()
	}
	return dir
}

// ExtendPATH agrega las carpetas donde suelen instalarse las herramientas de desarrollo.
// Una app abierta desde el Finder o el menú no hereda el PATH de la terminal, y sin esto
// parecería que pnpm o git no están instalados. Se agregan al final, para no cambiar cuál
// se usa cuando ya hay una.
func ExtendPATH() {
	home, _ := os.UserHomeDir()
	os.Setenv("PATH", extendPATH(os.Getenv("PATH"), home))
}

func extendPATH(current, home string) string {
	list := filepath.SplitList(current)
	for _, folder := range toolFolders {
		if !filepath.IsAbs(folder) {
			if !filepath.IsAbs(home) {
				continue
			}
			folder = filepath.Join(home, folder)
		}
		if !slices.Contains(list, folder) {
			list = append(list, folder)
		}
	}
	return strings.Join(list, string(os.PathListSeparator))
}
