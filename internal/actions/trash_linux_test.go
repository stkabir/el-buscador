package actions

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// ownBin pone la papelera del usuario en una carpeta temporal.
func ownBin(t *testing.T) string {
	t.Helper()
	data := tempDir(t)
	t.Setenv("XDG_DATA_HOME", data)
	return filepath.Join(data, "Trash")
}

func readInfo(t *testing.T, trashed string) string {
	t.Helper()
	name := filepath.Base(trashed)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(trashed)), "info", name+".trashinfo"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestMoveToTrashRoundTrip(t *testing.T) {
	bin := ownBin(t)
	dir := tempDir(t)
	for _, name := range []string{"a.txt", "con espacio y ñ 100%.txt", "carpeta"} {
		path := filepath.Join(dir, name)
		content := path
		if name == "carpeta" {
			content = filepath.Join(path, "dentro.txt")
		}
		writeFile(t, content, name)

		trashed, err := MoveToTrash(path, never)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Dir(trashed) != filepath.Join(bin, "files") {
			t.Fatalf("quedó en %s", trashed)
		}
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("sigue en su lugar: %v", err)
		}
		// La ficha es lo que permite restaurarlo desde el escritorio.
		lines := strings.Split(readInfo(t, trashed), "\n")
		original, err := url.PathUnescape(strings.TrimPrefix(lines[1], "Path="))
		if lines[0] != "[Trash Info]" || err != nil || original != path || !strings.HasPrefix(lines[2], "DeletionDate=20") {
			t.Fatalf("%q", lines)
		}
		if err := os.Rename(trashed, original); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(content); err != nil || string(data) != name {
			t.Fatalf("%q, %v", data, err)
		}
	}
}

func TestMoveToTrashNeverReplaces(t *testing.T) {
	ownBin(t)
	dir := tempDir(t)
	seen := map[string]string{}
	for _, folder := range []string{"uno", "dos", "tres"} {
		path := filepath.Join(dir, folder, "foto.jpg")
		writeFile(t, path, folder)
		trashed, err := MoveToTrash(path, never)
		if err != nil {
			t.Fatal(err)
		}
		if _, repeated := seen[trashed]; repeated {
			t.Fatalf("%s repetido", trashed)
		}
		seen[trashed] = folder
	}
	for trashed, folder := range seen {
		if data, err := os.ReadFile(trashed); err != nil || string(data) != folder {
			t.Errorf("%s: %q, %v", trashed, data, err)
		}
	}
}

// Un archivo sin ficha en la papelera, como lo dejan algunos programas, tampoco se pisa.
func TestMoveToTrashKeepsOrphans(t *testing.T) {
	bin := ownBin(t)
	orphan := filepath.Join(bin, "files", "a.txt")
	if err := prepareTrash(bin); err != nil {
		t.Fatal(err)
	}
	writeFile(t, orphan, "huérfano")
	path := filepath.Join(tempDir(t), "a.txt")
	writeFile(t, path, "nuevo")
	trashed, err := MoveToTrash(path, never)
	if err != nil || trashed == orphan {
		t.Fatalf("%s, %v", trashed, err)
	}
	if data, _ := os.ReadFile(orphan); string(data) != "huérfano" {
		t.Fatalf("pisó lo que había: %q", data)
	}
	if _, err := os.Lstat(filepath.Join(bin, "info", "a.txt.trashinfo")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("dejó una ficha que apunta al archivo equivocado")
	}
}

// Sin papelera en el mismo disco se niega. Nunca copia y borra.
func TestMoveToTrashFailsWithoutBin(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("el administrador puede crear la papelera de la raíz")
	}
	data := tempDir(t)
	t.Setenv("XDG_DATA_HOME", data)
	// Un enlace podría mandar los archivos a cualquier parte.
	if err := os.Symlink(tempDir(t), filepath.Join(data, "Trash")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(tempDir(t), "a.txt")
	writeFile(t, path, "importante")
	if trashed, err := MoveToTrash(path, never); err == nil {
		t.Fatalf("quedó en %s", trashed)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "importante" {
		t.Fatalf("%q, %v", got, err)
	}
}

func TestMoveToTrashAcrossDisksRefuses(t *testing.T) {
	ownBin(t)
	shared, err := os.MkdirTemp("/dev/shm", "el-buscador-prueba-")
	if err != nil {
		t.Skipf("sin otro disco para probar: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(shared) })
	path := filepath.Join(shared, "a.txt")
	writeFile(t, path, "importante")
	if trashed, err := MoveToTrash(path, never); err == nil {
		t.Fatalf("quedó en %s", trashed)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "importante" {
		t.Fatalf("%q, %v", got, err)
	}
	// Y la validación general ni siquiera llega a la papelera.
	_, err = realGuard().Check(path, true)
	wantCode(t, err, CodeProtected)
}

func TestFolderOfReadOnlyParentStays(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("el administrador ignora los permisos")
	}
	ownBin(t)
	dir := tempDir(t)
	path := filepath.Join(dir, "cerrada", "a.txt")
	writeFile(t, path, "x")
	if err := os.Chmod(filepath.Dir(path), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(filepath.Dir(path), 0o755) })
	if _, err := MoveToTrash(path, never); codeFor(err) != CodeNoPermission {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(filepath.Join(os.Getenv("XDG_DATA_HOME"), "Trash", "info")); len(entries) != 0 {
		t.Fatalf("dejó fichas sueltas: %v", entries)
	}
}

func TestMoveToTrashCanceledTouchesNothing(t *testing.T) {
	ownBin(t)
	path := filepath.Join(tempDir(t), "a.txt")
	writeFile(t, path, "x")
	if _, err := MoveToTrash(path, func() bool { return true }); !errors.Is(err, ErrCanceled) {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatal(err)
	}
}

func TestCleanerRealTrash(t *testing.T) {
	bin := ownBin(t)
	path := filepath.Join(tempDir(t), "a.txt")
	writeFile(t, path, "12345")
	cleaner := Cleaner{Guard: realGuard(), Trash: MoveToTrash}
	if got := runOne(context.Background(), cleaner, Request{Path: path, Method: MethodTrash}); got.Status != StatusDone || got.Trashed != 5 {
		t.Fatalf("%+v", got)
	}
	trashed := filepath.Join(bin, "files", "a.txt")
	if _, err := os.Lstat(trashed); err != nil {
		t.Fatal(err)
	}
	// Lo que ya está en la papelera no se vuelve a limpiar.
	_, err := realGuard().Check(trashed, true)
	wantCode(t, err, CodeProtected)
}

func TestNumberedName(t *testing.T) {
	for base, want := range map[string]string{"foto.jpg": "foto.2.jpg", "carpeta": "carpeta.2", ".oculto": ".oculto.2"} {
		if got := numberedName(base, 2); got != want {
			t.Errorf("%s = %s, quiero %s", base, got, want)
		}
	}
}

func TestTrashErrorsNeverSuggestDeleting(t *testing.T) {
	if !errors.Is(trashError(unix.EXDEV), ErrWouldDeletePermanently) || !errors.Is(trashError(unix.EPERM), os.ErrPermission) {
		t.Fatal("trashError")
	}
}
