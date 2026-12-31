//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"el-buscador/internal/actions"
	"el-buscador/internal/perf"
)

// echoCommand es un comando inofensivo que siempre existe.
var echoCommand = []string{"echo", "hola"}

// at convierte una ruta de ejemplo de Windows: C:\a\b queda como /C/a/b.
func at(path string) string {
	drive, rest, _ := strings.Cut(path, ":")
	return "/" + strings.ToUpper(drive) + strings.ReplaceAll(rest, `\`, "/")
}

// isolateBin usa una papelera temporal en Linux. En Mac no se puede elegir.
func isolateBin(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "linux" {
		data, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("XDG_DATA_HOME", data)
	}
}

func restoreFromBin(t *testing.T, original string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		return // el archivo de prueba se queda en la papelera del usuario
	}
	trashed := filepath.Join(os.Getenv("XDG_DATA_HOME"), "Trash", "files", filepath.Base(original))
	if err := os.Rename(trashed, original); err != nil {
		t.Fatalf("restaurar: %v", err)
	}
}

// Lo que solo existe en Windows se niega, aunque la interfaz lo pidiera.
func TestWindowsOnlyFeaturesRefuse(t *testing.T) {
	info := (&SystemService{}).Info()
	if info.OS != runtime.GOOS || info.Performance || info.FreeUp || info.FastScan || info.SelfUpdate {
		t.Fatalf("%+v", info)
	}
	service := newPerformanceService(&ScanService{}, &DuplicateService{})
	if _, err := service.Recommendations(); err == nil {
		t.Fatal("no debía dar consejos de Windows")
	}
	for _, id := range []string{perf.IDTransparency, perf.IDPowerPlan, perf.IDHibernation} {
		if service.Apply(id) == nil || service.Restore(id) == nil {
			t.Fatalf("%s debía negarse", id)
		}
	}
	if enabled, err := setupUpdater(nil); enabled || err != nil {
		t.Fatalf("la app no se actualiza sola aquí: %v, %v", enabled, err)
	}
}

// Una carpeta temporal es Revisar: sin confirmar, no se toca.
func TestTempNeedsReview(t *testing.T) {
	root := fixture(t, "a.bin")
	path := filepath.Join(root, "a.bin")
	service := scannedService(t, root)
	if err := service.Start([]CleanRequest{{Path: path, Method: actions.MethodTrash}}); err != nil {
		t.Fatal(err)
	}
	if status := waitDone(t, service); status.Outcomes[0].Code != actions.CodeNeedsConfirm {
		t.Fatalf("%+v", status.Outcomes)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatal(err)
	}
}
