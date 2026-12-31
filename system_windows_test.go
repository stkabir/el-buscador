package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// echoCommand es un comando inofensivo que siempre existe.
var echoCommand = []string{"cmd", "/c", "echo hola"}

// at devuelve una ruta de ejemplo con la forma de este sistema.
func at(path string) string { return path }

// isolateBin no hace falta: restoreFromBin devuelve el archivo a su lugar.
func isolateBin(*testing.T) {}

// restoreFromBin busca por carpeta original porque la papelera oculta extensiones.
func restoreFromBin(t *testing.T, original string) {
	t.Helper()
	script := fmt.Sprintf(`
$bin = (New-Object -ComObject Shell.Application).Namespace(10)
$bin.Items() | Where-Object { $bin.GetDetailsOf($_, 1) -eq '%s' } | ForEach-Object { $_.InvokeVerb('undelete') }`,
		strings.ReplaceAll(filepath.Dir(original), "'", "''"))
	if out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput(); err != nil {
		t.Fatalf("restaurar: %v: %s", err, out)
	}
	if _, err := os.Lstat(original); err != nil {
		t.Fatalf("no se restauró %s: %v", original, err)
	}
}
