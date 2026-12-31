package actions

import (
	"context"
	"net/url"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/godbus/dbus/v5"

	"el-buscador/internal/paths"
)

const fileManagerTimeout = 5 * time.Second

func fileURL(path string) string { return (&url.URL{Scheme: "file", Path: path}).String() }

// reveal pide al administrador de archivos que seleccione path. Si no conoce ese pedido,
// abre la carpeta que lo contiene.
func reveal(path string) error {
	if bus, err := dbus.SessionBus(); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), fileManagerTimeout)
		defer cancel()
		manager := bus.Object("org.freedesktop.FileManager1", "/org/freedesktop/FileManager1")
		if manager.CallWithContext(ctx, "org.freedesktop.FileManager1.ShowItems", 0, []string{fileURL(path)}, "").Err == nil {
			return nil
		}
	}
	return openWith(filepath.Dir(path))
}

// OpenRecycleBin abre la papelera. Nunca la vacía.
func OpenRecycleBin() error { return openWith("trash:///") }

// OpenPage abre una página web en el navegador.
func OpenPage(address string) error { return openWith(address) }

func openWith(target string) error {
	path, err := exec.LookPath("xdg-open")
	if err != nil {
		return refuse(CodeToolMissing)
	}
	cmd := exec.Command(path, target)
	cmd.Env = paths.CommandEnv()
	return cmd.Run()
}
