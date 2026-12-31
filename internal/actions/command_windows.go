package actions

import (
	"errors"
	"os/exec"
	"strconv"
	"syscall"

	"golang.org/x/sys/windows"
)

func hiddenWindow() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// isolate oculta la consola y hace que cancelar detenga también a los procesos hijos.
func isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = hiddenWindow()
	// npm y similares son .cmd: matar solo ese proceso dejaría vivo a node.
	cmd.Cancel = func() error {
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		kill.SysProcAttr = hiddenWindow()
		return kill.Run()
	}
}

// Reveal abre el Explorador con path seleccionado. Solo lee.
func Reveal(path string) error {
	if !isPlainPath(path) {
		return refuse(CodeInvalidPath)
	}
	if _, err := inspect(path); err != nil {
		return err
	}
	cmd := exec.Command("explorer.exe")
	// Explorer no entiende las comillas que genera Go alrededor del argumento.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: revealCmdLine(path)}
	return ignoreExit(cmd.Run())
}

func revealCmdLine(path string) string {
	return `explorer.exe /select,"` + path + `"`
}

// OpenRecycleBin abre la papelera. Nunca la vacía.
func OpenRecycleBin() error {
	return ignoreExit(exec.Command("explorer.exe", "shell:RecycleBinFolder").Run())
}

// ignoreExit existe porque Explorer devuelve 1 aunque funcione.
func ignoreExit(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return nil
	}
	return err
}
