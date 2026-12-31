//go:build darwin || linux

package disk

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSystem(t *testing.T) {
	usage, err := System()
	if err != nil {
		t.Fatal(err)
	}
	if usage.Drive != "/" || !usage.System || usage.Total == 0 || usage.Free > usage.Total {
		t.Fatalf("%+v", usage)
	}
	// Un error de unidad daría un disco de miles de TB o de unos cuantos MB.
	if usage.Total < 1<<30 || usage.Total > 1<<50 {
		t.Fatalf("Total = %d", usage.Total)
	}
}

func TestFixedListsSystemFirst(t *testing.T) {
	drives, err := Fixed()
	if err != nil {
		t.Fatal(err)
	}
	if len(drives) == 0 || !drives[0].System {
		t.Fatalf("%+v", drives)
	}
	seen := map[string]bool{}
	for _, usage := range drives {
		if seen[usage.Drive] {
			t.Fatalf("%s repetido: %+v", usage.Drive, drives)
		}
		seen[usage.Drive] = true
	}
	if !IsFixed("/") || IsFixed("") || IsFixed("/dev") || IsFixed("no es un disco") {
		t.Fatal("IsFixed aceptó algo que no es un disco")
	}
}

func TestOfRefusesRelativePath(t *testing.T) {
	for _, drive := range []string{"", ".", "C:"} {
		if _, err := Of(drive); err == nil {
			t.Errorf("%q debía fallar", drive)
		}
	}
}

func TestDriveOfPicksTheDeepestMount(t *testing.T) {
	mounts := []string{"/", "/datos", "/datos/fotos"}
	for path, want := range map[string]string{
		"/casa/a":         "/",
		"/datos/a":        "/datos",
		"/datos2/a":       "/",
		"/datos/fotos/a":  "/datos/fotos",
		"/datos/fotos2/a": "/datos",
		"/datos":          "/datos",
	} {
		if got := driveOf(path, mounts); got != want {
			t.Errorf("driveOf(%q) = %q, quiero %q", path, got, want)
		}
	}
}

func TestOnFixed(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !OnFixed(path) {
		t.Fatal("un archivo temporal está en un disco del equipo")
	}
	// /dev es un disco virtual, y además un punto de montaje.
	if OnFixed("/dev") || OnFixed("/dev/null") || OnFixed(filepath.Join(dir, "no-existe")) {
		t.Fatal("aceptó algo que no está en un disco del equipo")
	}
}
