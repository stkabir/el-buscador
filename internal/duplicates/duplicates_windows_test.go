package duplicates

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"el-buscador/internal/actions"
)

func TestOpenRefusesCloudAttributeOnRealFile(t *testing.T) {
	dir := tempDir(t)
	path := filepath.Join(dir, "offline.bin")
	put(t, path, []byte("x"))
	wide, _ := windows.UTF16PtrFromString(path)
	// FILE_ATTRIBUTE_OFFLINE es uno de los atributos de "solo en la nube", y se puede
	// poner sin proveedor. Un placeholder real queda para prueba manual.
	if err := windows.SetFileAttributes(wide, windows.FILE_ATTRIBUTE_OFFLINE); err != nil {
		t.Fatal(err)
	}
	_, _, err := openForRead(path)
	if !errors.Is(err, ErrCloudOnly) {
		t.Fatalf("err = %v", err)
	}
}

func TestLockedFileIsCountedAndDoesNotStop(t *testing.T) {
	dir := tempDir(t)
	same := content('a')
	locked := put(t, filepath.Join(dir, "bloqueado.bin"), same)
	a := put(t, filepath.Join(dir, "a.bin"), same)
	b := put(t, filepath.Join(dir, "b.bin"), same)

	wide, _ := windows.UTF16PtrFromString(locked.Path)
	handle, err := windows.CreateFile(wide, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(handle)

	result := find(locked, a, b)
	if result.Unreadable != 1 {
		t.Fatalf("Unreadable = %d", result.Unreadable)
	}
	if got := groupPaths(result); len(got) != 1 || len(got[0]) != 2 {
		t.Fatalf("grupos: %v", got)
	}
}

func TestVerifyRefusesKeepInRecycleBin(t *testing.T) {
	_, other, hash := verifyFixture(t)
	wantCode(t, VerifyCopy(context.Background(), `C:\$Recycle.Bin\S-1-5\$Rabc.bin`, other.Path, hash, other.Size), actions.CodeNoCopyLeft)
}

func TestVerifyIgnoresCase(t *testing.T) {
	keep, _, hash := verifyFixture(t)
	wantCode(t, VerifyCopy(context.Background(), keep.Path, filepath.Join(filepath.Dir(keep.Path), "CONSERVAR.BIN"), hash, keep.Size), actions.CodeNoCopyLeft)
}
