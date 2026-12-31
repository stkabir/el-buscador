//go:build darwin || linux

package devtrash

import (
	"os/exec"

	"golang.org/x/sys/unix"

	"el-buscador/internal/localfile"
)

// isCloudOnly indica si abrir el archivo dispararía una descarga. Ante la duda
// responde true.
func isCloudOnly(path string) bool {
	var stat unix.Stat_t
	return unix.Lstat(path, &stat) != nil || localfile.IsCloudOnly(&stat)
}

// hideWindow solo hace falta en Windows.
func hideWindow(*exec.Cmd) {}
