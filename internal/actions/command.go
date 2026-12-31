package actions

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"

	"el-buscador/internal/paths"
)

// ToolInstalled indica si el programa está en el PATH.
func ToolInstalled(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// RunCommand ejecuta un comando oficial sin shell y manda su salida a output. Corre
// en dir para no leer la configuración de ningún proyecto.
func RunCommand(ctx context.Context, argv []string, dir string, output io.Writer) error {
	if len(argv) == 0 {
		return refuse(CodeFailed)
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return refuse(CodeToolMissing)
	}

	cmd := exec.CommandContext(ctx, path, argv[1:]...)
	cmd.Dir = dir
	cmd.Env = paths.CommandEnv()
	cmd.Stdout = output
	cmd.Stderr = output
	isolate(cmd)
	cmd.WaitDelay = 5 * time.Second

	err = cmd.Run()
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return refuse(CodeCanceled)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		fmt.Fprintf(output, "\nexit %d\n", exit.ExitCode())
		return refuse(CodeToolFailed)
	}
	return err
}
