//go:build darwin || linux

package actions

import (
	"errors"
	"os"
	"os/exec"

	"golang.org/x/sys/unix"
)

// isolate hace que cancelar detenga también a los procesos hijos.
func isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &unix.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		// El número negativo es todo el grupo.
		err := unix.Kill(-cmd.Process.Pid, unix.SIGKILL)
		if errors.Is(err, unix.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
}

// Reveal muestra path en el administrador de archivos. Solo lee.
func Reveal(path string) error {
	if !isPlainPath(path) {
		return refuse(CodeInvalidPath)
	}
	if _, err := inspect(path); err != nil {
		return err
	}
	return reveal(path)
}
