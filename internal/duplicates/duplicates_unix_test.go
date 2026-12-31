//go:build darwin || linux

package duplicates

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"el-buscador/internal/actions"
)

func TestVerifyRefusesKeepInTrash(t *testing.T) {
	_, other, hash := verifyFixture(t)
	for _, folder := range []string{".Trash", ".Trash-1000/files"} {
		keep := put(t, filepath.Join(filepath.Dir(other.Path), folder, "a.bin"), content('a'))
		wantCode(t, VerifyCopy(context.Background(), keep.Path, other.Path, hash, other.Size), actions.CodeNoCopyLeft)
	}
}

// Un enlace a la copia que se conserva no es otra copia.
func TestVerifyRefusesSymlinks(t *testing.T) {
	keep, _, hash := verifyFixture(t)
	link := filepath.Join(filepath.Dir(keep.Path), "enlace.bin")
	if err := os.Symlink(keep.Path, link); err != nil {
		t.Fatal(err)
	}
	wantCode(t, VerifyCopy(context.Background(), keep.Path, link, hash, keep.Size), actions.CodeNotDuplicate)
	wantCode(t, VerifyCopy(context.Background(), link, keep.Path, hash, keep.Size), actions.CodeNoCopyLeft)
}

// Los nombres que solo cambian en mayúsculas son dos archivos en Linux y uno en un Mac
// común. En ningún caso se queda el usuario sin copia.
func TestVerifyCaseVariants(t *testing.T) {
	keep, _, hash := verifyFixture(t)
	upper := filepath.Join(filepath.Dir(keep.Path), "CONSERVAR.BIN")
	_, err := os.Lstat(upper)
	sameName := err == nil
	put(t, upper, content('a'))
	err = VerifyCopy(context.Background(), keep.Path, upper, hash, keep.Size)
	if sameName {
		wantCode(t, err, actions.CodeNoCopyLeft)
	} else if err != nil {
		t.Fatal(err)
	}
}

// Abrir una tubería sin nadie del otro lado se quedaría esperando para siempre.
func TestUnreadableFilesDoNotStop(t *testing.T) {
	dir := tempDir(t)
	a := put(t, filepath.Join(dir, "a.bin"), content('a'))
	b := put(t, filepath.Join(dir, "b.bin"), content('a'))
	pipe := File{Path: filepath.Join(dir, "tubería"), Size: testSize}
	if err := unix.Mkfifo(pipe.Path, 0o600); err != nil {
		t.Fatal(err)
	}
	result := find(pipe, a, b)
	if result.Unreadable != 1 || len(result.Groups) != 1 || len(result.Groups[0].Files) != 2 {
		t.Fatalf("%+v", result)
	}
}
