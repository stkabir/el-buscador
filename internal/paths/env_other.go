//go:build !linux

package paths

import "os"

// CommandEnv son las variables para ejecutar otros programas: las de la propia app.
func CommandEnv() []string { return os.Environ() }
