//go:build darwin || linux

package paths

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtendPATHOnlyAppends(t *testing.T) {
	got := filepath.SplitList(extendPATH("/usr/bin:/usr/local/bin", "/casa/ana"))
	if got[0] != "/usr/bin" || got[1] != "/usr/local/bin" {
		t.Fatalf("cambió el orden: %v", got)
	}
	seen := map[string]bool{}
	for _, folder := range got {
		if !filepath.IsAbs(folder) || seen[folder] {
			t.Fatalf("%q relativa o repetida en %v", folder, got)
		}
		seen[folder] = true
	}
	if !seen["/casa/ana/.cargo/bin"] {
		t.Fatalf("falta la carpeta del usuario: %v", got)
	}
	if strings.Contains(extendPATH("/usr/bin", ""), ".cargo") {
		t.Fatal("sin carpeta de usuario no debe agregar rutas relativas")
	}
}

func TestAppDataLivesInConfigDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	dir, ok := AppData("thumbs")
	if !ok || !Inside(dir, home) || filepath.Base(dir) != "thumbs" {
		t.Fatalf("%q, %v", dir, ok)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatal(err)
	}
}
