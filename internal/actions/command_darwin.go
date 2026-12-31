package actions

import (
	"os/exec"
	"path/filepath"

	"el-buscador/internal/rules"
)

const openTool = "/usr/bin/open"

func reveal(path string) error { return exec.Command(openTool, "-R", path).Run() }

// OpenRecycleBin abre la papelera. Nunca la vacía.
func OpenRecycleBin() error {
	home := rules.EnvFromOS().Home
	if home == "" {
		return refuse(CodeFailed)
	}
	return exec.Command(openTool, filepath.Join(home, ".Trash")).Run()
}
