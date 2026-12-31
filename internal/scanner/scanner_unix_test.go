//go:build darwin || linux

package scanner

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"el-buscador/internal/paths"
)

func writeFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i) // sin ceros, para que el disco no lo guarde como hueco
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.Write(data); err != nil {
		t.Fatal(err)
	}
	// Sin esto, el espacio que ocupa puede cambiar mientras corre la prueba.
	if err := file.Sync(); err != nil {
		t.Fatal(err)
	}
}

func scan(t *testing.T, root string) *Result {
	t.Helper()
	result, err := Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func diskSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return int64(info.Sys().(*syscall.Stat_t).Blocks) * 512
}

func TestScanSumsFilesAcrossFolders(t *testing.T) {
	root := t.TempDir()
	want := int64(0)
	for _, name := range []string{"a.bin", "uno/b.bin", "uno/dos/c.bin", "con espacio/ñandú.bin", `raro/con\diagonal.bin`} {
		path := filepath.Join(root, name)
		writeFile(t, path, 100_000)
		want += diskSize(t, path)
	}
	result := scan(t, root)
	if summary := result.Summary(); summary.Files != 5 || summary.Size != want || summary.Dirs != 5 {
		t.Fatalf("%+v, quiero %d bytes", summary, want)
	}
	// La ruta que da el escaneo es la del disco, incluso con signos raros.
	for _, name := range []string{"con espacio/ñandú.bin", `raro/con\diagonal.bin`} {
		if _, ok := result.Find(filepath.Join(root, name)); !ok {
			t.Errorf("no encontró %s", name)
		}
	}
}

func TestScanFromRootKeepsPathsClean(t *testing.T) {
	root := &node{name: "/"}
	child := &node{name: "home", parent: root}
	root.children = []*node{child}
	child.files = []fileEntry{{name: "a"}}
	if got := child.join("a"); got != "/home/a" {
		t.Fatal(got)
	}
	result := &Result{root: root}
	if _, ok := result.Find("/home/a"); !ok {
		t.Fatal("no encontró /home/a")
	}
	if entry, ok := result.Lookup("/"); !ok || entry.Path != "/" {
		t.Fatalf("%+v", entry)
	}
}

func TestScanCountsHardLinksOnce(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "a.bin")
	writeFile(t, first, 200_000)
	if err := os.Mkdir(filepath.Join(root, "otra"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, filepath.Join(root, "otra", "b.bin")); err != nil {
		t.Fatal(err)
	}
	summary := scan(t, root).Summary()
	if summary.Files != 1 || summary.HardLinks != 1 || summary.Size != diskSize(t, first) {
		t.Fatalf("%+v", summary)
	}
}

func TestScanDoesNotFollowSymlinks(t *testing.T) {
	outside, root := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(outside, "grande.bin"), 500_000)
	writeFile(t, filepath.Join(root, "a.bin"), 1000)
	for name, target := range map[string]string{"carpeta": outside, "archivo": filepath.Join(outside, "grande.bin"), "ciclo": root, "roto": "/no/existe"} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	summary := scan(t, root).Summary()
	if summary.Files != 1 || summary.Links != 4 || summary.Dirs != 1 {
		t.Fatalf("%+v", summary)
	}
}

func TestScanDoesNotCrossDevices(t *testing.T) {
	limits := boundary{root: "/", devices: map[uint64]bool{1: true, 2: true}, skip: map[string]bool{"/doble": true}}
	for _, c := range []struct {
		path   string
		device uint64
		want   entryKind
	}{
		{"/normal", 1, kindDir},
		{"/datos", 2, kindDir},
		{"/otro-disco", 3, kindLink},
		{"/doble", 1, kindLink},
	} {
		stat := unix.Stat_t{Mode: unix.S_IFDIR}
		setDevice(&stat, c.device)
		if got := classify(limits.entry(c.path, filepath.Base(c.path), &stat).attrs, 0); got != c.want {
			t.Errorf("%s = %v, quiero %v", c.path, got, c.want)
		}
	}
}

func TestSpecialFilesAreNeverCandidates(t *testing.T) {
	root := t.TempDir()
	if err := unix.Mkfifo(filepath.Join(root, "tubería"), 0o600); err != nil {
		t.Fatal(err)
	}
	result := scan(t, root)
	if len(result.Candidates()) != 0 || result.Summary().Size != 0 {
		t.Fatalf("%+v", result.Summary())
	}
	if comparable(attrSpecial, 0) || comparable(attrLink, 0) || !comparable(0, 0) || !comparable(attrCloudOnly, 0) {
		t.Fatal("comparable")
	}
}

func TestCaseRules(t *testing.T) {
	root := t.TempDir()
	upper, lower := filepath.Join(root, "Fotos"), filepath.Join(root, "fotos")
	writeFile(t, filepath.Join(upper, "A.bin"), 5000)
	if runtime.GOOS == "linux" {
		// Son dos carpetas distintas, y buscar una nunca debe dar la otra.
		writeFile(t, filepath.Join(lower, "b.bin"), 50_000)
		result := scan(t, root)
		big, _ := result.Lookup(lower)
		small, _ := result.Lookup(upper)
		if big.Path != lower || small.Path != upper || big.Size <= small.Size {
			t.Fatalf("%+v, %+v", big, small)
		}
		if _, ok := result.Find(filepath.Join(upper, "a.bin")); ok {
			t.Fatal("a.bin no existe: el que existe es A.bin")
		}
		return
	}
	if entry, ok := scan(t, root).Lookup(lower); !ok || !paths.Same(entry.Path, upper) {
		t.Fatalf("%+v", entry)
	}
}

func TestScanReportsUnreadableFolders(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("el administrador puede leer todo")
	}
	root := t.TempDir()
	locked := filepath.Join(root, "cerrada")
	writeFile(t, filepath.Join(locked, "a.bin"), 1000)
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	result := scan(t, root)
	if entry, ok := result.Lookup(locked); !ok || !entry.Unreadable || result.Summary().Unreadable != 1 {
		t.Fatalf("%+v", result.Summary())
	}
}

func TestDates(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "a.bin")
	writeFile(t, path, MinCandidateSize)
	accessed, modified := time.Unix(1_600_000_000, 0), time.Unix(1_500_000_000, 700)
	if err := os.Chtimes(path, accessed, modified); err != nil {
		t.Fatal(err)
	}
	result := scan(t, root)
	result.WalkFiles(func(file FileSpec) bool {
		if file.Modified != modified.Unix() || file.Accessed != accessed.Unix() {
			t.Errorf("%+v", file)
		}
		return true
	})
	candidates := result.Candidates()
	if len(candidates) != 1 || candidates[0].Path() != path {
		t.Fatalf("%+v", candidates)
	}
	// 700 ns son 7 intervalos de 100 ns: un cambio menor a un segundo se nota.
	if want := (int64(1_500_000_000)+11_644_473_600)*10_000_000 + 7; candidates[0].Modified != want {
		t.Fatalf("Modified = %d, quiero %d", candidates[0].Modified, want)
	}
}

func TestScanHonorsCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Scan(ctx, t.TempDir(), nil); err == nil {
		t.Fatal("debía cancelarse")
	}
}
