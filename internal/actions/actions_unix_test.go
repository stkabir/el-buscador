//go:build darwin || linux

package actions

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"el-buscador/internal/rules"
)

func never() bool { return false }

func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func safeAdvice(string, bool) (rules.Advice, bool) {
	return rules.Advice{Level: rules.LevelSafe}, true
}

func wantCode(t *testing.T, err error, want Code) {
	t.Helper()
	if got := CodeOf(err); got != want {
		t.Fatalf("código = %q (%v), se esperaba %q", got, err, want)
	}
}

func fakeEnv(home string) rules.Env {
	return rules.Env{
		SystemDrive: "/", Home: home, Drives: []string{"/", "/disco"},
		LocalAppData: filepath.Join(home, ".cache"), AppData: filepath.Join(home, ".config"),
		TempDirs: []string{"/temporales"}, SyncRoots: []string{"/disco/Nube"}, Personal: []string{filepath.Join(home, "Papeles")},
	}
}

func TestProtectedPaths(t *testing.T) {
	env := fakeEnv("/casa/ana")
	for _, path := range []string{
		"/", "/usr", "/usr/lib/x", "/etc/hosts", "/bin/ls", "/opt/x", "/var/lib/x", "/dev/null",
		"/home", "/Users", "/Volumes", "/mnt", "/media",
		"/casa", "/casa/ana", "/casa/luis", "/disco", "/temporales",
		"/disco/usr", "/disco/etc/x", "/disco/lost+found/x", "/disco/$RECYCLE.BIN/x", "/disco/Windows/x",
		"/disco/Dropbox", "/disco/Nube",
		"/casa/ana/Documents", "/casa/ana/Downloads", "/casa/ana/Pictures", "/casa/ana/Papeles",
		"/casa/ana/.cache", "/casa/ana/.config", "/casa/ana/.local", "/casa/ana/.local/share",
		"/casa/ana/.ssh", "/casa/ana/.ssh/id_ed25519", "/casa/ana/.gnupg/x",
		"/casa/ana/Dropbox", "/casa/ana/OneDrive",
		"/disco/.Trash-1000/files/x", "/casa/ana/.Trash/x",
	} {
		if !isProtected(env, path) {
			t.Errorf("%s debía estar protegida", path)
		}
	}
	for _, path := range []string{
		"/casa/ana/proyecto/node_modules", "/casa/ana/Documents/a.iso", "/casa/ana/.cache/pip", "/casa/ana/Papeles/a",
		"/casa/ana/Dropbox/a", "/disco/respaldo", "/disco/Nube/a", "/temporales/x",
	} {
		if isProtected(env, path) {
			t.Errorf("%s no debía estar protegida", path)
		}
	}
}

// Sin saber dónde está el usuario no se puede decidir qué es seguro.
func TestProtectedFailsClosed(t *testing.T) {
	for _, env := range []rules.Env{{}, {SystemDrive: "/"}, {SystemDrive: "/", Home: "/"}, {SystemDrive: "/", Home: "casa"}, {Home: "/casa/ana"}} {
		if !isProtected(env, "/casa/ana/proyecto/x") {
			t.Errorf("%+v debía bloquear todo", env)
		}
	}
}

func realGuard() Guard { return Guard{Env: rules.EnvFromOS(), Classify: safeAdvice} }

func TestGuardRejectsMalformedPaths(t *testing.T) {
	for _, path := range []string{"", "a", "./a", "/a/../b", "/a//b", "/a/", "/a/.", `C:\a`, "/a\x00b"} {
		_, err := realGuard().Check(path, true)
		wantCode(t, err, CodeInvalidPath)
	}
}

func TestGuardProtectsRealHomeAndRoot(t *testing.T) {
	home := rules.EnvFromOS().Home
	for _, path := range []string{"/", home, filepath.Dir(home), filepath.Join(home, "Documents"), "/usr/bin/env", "/etc/hosts"} {
		_, err := realGuard().Check(path, true)
		wantCode(t, err, CodeProtected)
	}
}

func TestGuardRejectsLinksAndSpecialFiles(t *testing.T) {
	dir := tempDir(t)
	real := filepath.Join(dir, "real")
	writeFile(t, filepath.Join(real, "a.txt"), "x")
	link, pipe := filepath.Join(dir, "enlace"), filepath.Join(dir, "tubería")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	guard := realGuard()
	_, err := guard.Check(link, true)
	wantCode(t, err, CodeLink)
	_, err = guard.Check(filepath.Join(link, "a.txt"), true) // el enlace está en una carpeta de arriba
	wantCode(t, err, CodeLink)
	_, err = guard.Check(pipe, true)
	wantCode(t, err, CodeInvalidPath)
	_, err = guard.Check(filepath.Join(dir, "no-existe"), true)
	wantCode(t, err, CodeMissing)
	if checked, err := guard.Check(filepath.Join(real, "a.txt"), true); err != nil || checked.IsDir {
		t.Fatalf("%+v, %v", checked, err)
	}
}

func TestGuardLevels(t *testing.T) {
	path := filepath.Join(tempDir(t), "a.txt")
	writeFile(t, path, "x")
	for _, c := range []struct {
		advice    rules.Advice
		known     bool
		confirmed bool
		want      Code
	}{
		{rules.Advice{Level: rules.LevelSafe}, true, false, ""},
		{rules.Advice{Level: rules.LevelReview}, true, true, ""},
		{rules.Advice{Level: rules.LevelReview}, true, false, CodeNeedsConfirm},
		{rules.Advice{Level: rules.LevelReview, Manual: true}, true, true, CodeManual},
		{rules.Advice{Level: rules.LevelKeep}, true, true, CodeKeep},
		{rules.Advice{}, false, true, CodeUnclassified},
		{rules.Advice{Level: "otro"}, true, true, CodeUnclassified},
	} {
		guard := Guard{Env: rules.EnvFromOS(), Classify: func(string, bool) (rules.Advice, bool) { return c.advice, c.known }}
		_, err := guard.Check(path, c.confirmed)
		wantCode(t, err, c.want)
	}
}

func TestGuardComparesAgainstScan(t *testing.T) {
	path := filepath.Join(tempDir(t), "a.txt")
	writeFile(t, path, "x")
	guard := realGuard()
	guard.Scanned = func(string) (bool, bool) { return false, false }
	_, err := guard.Check(path, true)
	wantCode(t, err, CodeNotScanned)
	guard.Scanned = func(string) (bool, bool) { return true, true }
	_, err = guard.Check(path, true)
	wantCode(t, err, CodeChanged)
}

func runOne(ctx context.Context, cleaner Cleaner, request Request) Outcome {
	var outcome Outcome
	cleaner.Run(ctx, []Request{request}, func(string) {}, func(got Outcome) { outcome = got })
	return outcome
}

// Cuando la papelera falla, el elemento se queda en su lugar.
func TestCleanerNeverDeletesWhenTrashFails(t *testing.T) {
	path := filepath.Join(tempDir(t), "a.txt")
	writeFile(t, path, "importante")
	for err, want := range map[error]Code{
		ErrWouldDeletePermanently: CodeBinRejected,
		trashError(unix.EXDEV):    CodeBinRejected,
		trashError(unix.EACCES):   CodeNoPermission,
		trashError(unix.EBUSY):    CodeInUse,
		ErrCanceled:               CodeCanceled,
	} {
		cleaner := Cleaner{Guard: realGuard(), Trash: func(string, func() bool) (string, error) { return "", err }}
		if got := runOne(context.Background(), cleaner, Request{Path: path, Method: MethodTrash}); got.Code != want || got.Trashed != 0 {
			t.Errorf("%v: %+v, quiero %s", err, got, want)
		}
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "importante" {
		t.Fatalf("%q, %v", data, err)
	}
}

func TestMeasureDoesNotFollowLinks(t *testing.T) {
	dir, outside := tempDir(t), tempDir(t)
	writeFile(t, filepath.Join(outside, "grande"), strings.Repeat("x", 1000))
	writeFile(t, filepath.Join(dir, "a"), "12345")
	if err := os.Symlink(outside, filepath.Join(dir, "enlace")); err != nil {
		t.Fatal(err)
	}
	if size, err := measure(context.Background(), dir); err != nil || size != 5 {
		t.Fatalf("%d, %v", size, err)
	}
}

func TestCollapseNested(t *testing.T) {
	got := CollapseNested([]string{"/a/b/c", "/a/b", "/a/bc", "/a/b"})
	if strings.Join(got, " ") != "/a/b /a/bc" {
		t.Fatalf("%v", got)
	}
}

func TestRunCommand(t *testing.T) {
	var output bytes.Buffer
	if err := RunCommand(context.Background(), []string{"echo", "$HOME;ls"}, t.TempDir(), &output); err != nil || strings.TrimSpace(output.String()) != "$HOME;ls" {
		t.Fatalf("no debe pasar por un shell: %q, %v", output.String(), err)
	}
	wantCode(t, RunCommand(context.Background(), []string{"el-buscador-no-existe"}, t.TempDir(), io.Discard), CodeToolMissing)
	wantCode(t, RunCommand(context.Background(), []string{"false"}, t.TempDir(), io.Discard), CodeToolFailed)
	wantCode(t, RunCommand(context.Background(), nil, t.TempDir(), io.Discard), CodeFailed)
}

// Cancelar también detiene lo que el comando haya abierto.
func TestRunCommandCancelStopsChildren(t *testing.T) {
	dir := tempDir(t)
	marker := filepath.Join(dir, "sigue-vivo")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	started := time.Now()
	err := RunCommand(ctx, []string{"sh", "-c", `(sleep 2; touch "$0") & wait`, marker}, dir, io.Discard)
	wantCode(t, err, CodeCanceled)
	if elapsed := time.Since(started); elapsed > 1500*time.Millisecond {
		t.Fatalf("tardó %s en detenerse", elapsed)
	}
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Lstat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("el proceso hijo siguió trabajando")
	}
}

func TestFreeUpAlwaysRefuses(t *testing.T) {
	yes := func(string) bool { return true }
	wantCode(t, CheckFreeUp("/casa/ana/Dropbox", yes), CodeNotSynced)
	if got := FreeUpSpace(context.Background(), "/x"); got.Code != CodeNotSynced || got.Requested != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestRecycleBinSpaceReadsThisSystem(t *testing.T) {
	space, err := RecycleBinSpace(tempDir(t))
	if err != nil || !space.Known || space.Room <= 0 {
		t.Fatalf("%+v, %v", space, err)
	}
}
