//go:build darwin && cgo

package actions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Usa la papelera real de macOS, que no se puede cambiar de lugar, con archivos creados
// por la prueba. Al terminar los regresa a su carpeta temporal.
func TestMoveToTrashRoundTrip(t *testing.T) {
	dir := tempDir(t)
	for _, name := range []string{"el-buscador-prueba.txt", "el-buscador prueba ñ 100%.txt", "el-buscador-prueba"} {
		path := filepath.Join(dir, name)
		content := path
		if filepath.Ext(name) == "" {
			content = filepath.Join(path, "dentro.txt")
		}
		writeFile(t, content, name)

		trashed, err := MoveToTrash(path, never)
		if err != nil {
			t.Fatal(err)
		}
		if !InTrash(trashed) {
			t.Fatalf("quedó en %s", trashed)
		}
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("sigue en su lugar: %v", err)
		}
		if err := os.Rename(trashed, path); err != nil {
			t.Fatalf("regresarlo de la papelera: %v", err)
		}
		if data, err := os.ReadFile(content); err != nil || string(data) != name {
			t.Fatalf("%q, %v", data, err)
		}
	}
}

func TestMoveToTrashFailuresTouchNothing(t *testing.T) {
	dir := tempDir(t)
	if _, err := MoveToTrash(filepath.Join(dir, "no-existe"), never); err == nil {
		t.Fatal("debía fallar")
	}
	path := filepath.Join(dir, "cerrada", "a.txt")
	writeFile(t, path, "importante")
	if _, err := MoveToTrash(path, func() bool { return true }); !errors.Is(err, ErrCanceled) {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(path), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(filepath.Dir(path), 0o755) })
	if trashed, err := MoveToTrash(path, never); err == nil {
		t.Fatalf("quedó en %s", trashed)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "importante" {
		t.Fatalf("%q, %v", data, err)
	}
}

func TestProtectedInsidePackages(t *testing.T) {
	env := fakeEnv("/Users/ana")
	for _, path := range []string{
		"/Users/ana/Pictures/Fotos.photoslibrary/originals/a.heic", "/Users/ana/Juego.app/Contents/x",
		"/Users/ana/Library", "/Users/ana/Library/Containers", "/Users/ana/Library/Caches", "/Users/ana/library/caches",
		"/Users/ana/Library/Keychains/x", "/System/x", "/Applications/Safari.app", "/private/var/db/x",
	} {
		if !isProtected(env, path) {
			t.Errorf("%s debía estar protegida", path)
		}
	}
	if isProtected(env, "/Users/ana/Library/Caches/Yarn") {
		t.Error("la caché de una herramienta sí se puede limpiar")
	}
}
