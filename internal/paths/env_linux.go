package paths

import (
	"os"
	"slices"
	"strings"
)

// CommandEnv son las variables para ejecutar otros programas. El AppImage agrega sus
// carpetas a varias listas, como LD_LIBRARY_PATH, y con ellas git o el navegador
// cargarían las bibliotecas de esta app en vez de las suyas.
func CommandEnv() []string { return withoutAppImage(os.Environ(), os.Getenv("APPDIR")) }

func withoutAppImage(env []string, appDir string) []string {
	if appDir == "" {
		return env
	}
	clean := make([]string, 0, len(env))
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		switch name {
		case "APPDIR", "APPIMAGE", "ARGV0", "OWD":
			continue
		}
		if strings.Contains(value, appDir) {
			kept := slices.DeleteFunc(strings.Split(value, ":"), func(item string) bool {
				return Same(item, appDir) || Inside(item, appDir)
			})
			if len(kept) == 0 {
				continue
			}
			entry = name + "=" + strings.Join(kept, ":")
		}
		clean = append(clean, entry)
	}
	return clean
}
