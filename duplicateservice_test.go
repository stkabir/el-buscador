package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"el-buscador/internal/actions"
	"el-buscador/internal/devtrash"
	"el-buscador/internal/paths"
	"el-buscador/internal/rules"
	"el-buscador/internal/scanner"
)

const dupSize = 1024 * 1024

func dupBytes(fill byte) []byte {
	data := make([]byte, dupSize)
	for i := range data {
		data[i] = fill
	}
	return data
}

func dupFixture(t *testing.T, files map[string][]byte) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// searched escanea root igual que la app y hace la búsqueda real.
func searched(t *testing.T, root string, folders ...string) *DuplicateService {
	t.Helper()
	result, err := scanner.ScanWith(context.Background(), root, nil, scanner.Options{SkipCandidates: devtrash.SkipForDuplicates})
	if err != nil {
		t.Fatal(err)
	}
	scan := &ScanService{state: stateDone, result: result, catalog: rules.New(rules.EnvFromOS()), findings: map[string]devtrash.Finding{}, generation: 1}
	service := &DuplicateService{scan: scan, cachePath: filepath.Join(t.TempDir(), "hashes.db")}
	if err := service.Start(folders); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if service.Status().State == dupDone {
			return service
		}
	}
	t.Fatal("la búsqueda no terminó")
	return nil
}

func TestSearchFindsCopiesAndSkipsGeneratedFolders(t *testing.T) {
	same := dupBytes('a')
	// Cada sistema guarda en otra carpeta los datos de los programas.
	programs := "usr/share/a.jpg"
	if runtime.GOOS == "windows" {
		programs = "AppData/Local/a.jpg"
	}
	root := dupFixture(t, map[string][]byte{
		"fotos/a.jpg":                   same,
		"respaldo/a.jpg":                same,
		"proyecto/node_modules/x/a.jpg": same,
		programs:                        same,
		".oculta/a.jpg":                 same,
		"proyecto/dist/a.jpg":           same,
		"chico/uno.txt":                 []byte("chico"),
		"chico/dos.txt":                 []byte("chico"),
	})
	report := searched(t, root).Report()
	if len(report.Groups) != 1 || len(report.Groups[0].Copies) != 2 {
		t.Fatalf("%+v", report.Groups)
	}
	for _, item := range report.Groups[0].Copies {
		if !strings.Contains(item.Path, "fotos") && !strings.Contains(item.Path, "respaldo") {
			t.Fatalf("no debía compararse: %s", item.Path)
		}
	}
	if report.Reclaimable != report.Groups[0].Size {
		t.Fatalf("debe liberar n-1 copias: %d", report.Reclaimable)
	}
}

func TestHardLinksAreNotDuplicates(t *testing.T) {
	root := dupFixture(t, map[string][]byte{"a.bin": dupBytes('a')})
	if err := os.Link(filepath.Join(root, "a.bin"), filepath.Join(root, "b.bin")); err != nil {
		t.Skipf("hard link no disponible: %v", err)
	}
	if report := searched(t, root).Report(); len(report.Groups) != 0 {
		t.Fatalf("%+v", report.Groups)
	}
}

func TestGitTrackedCopyIsNotOfferedForDeletion(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git no instalado")
	}
	same := dupBytes('a')
	root := dupFixture(t, map[string][]byte{"repo/assets/logo.png": same, "suelto/logo.png": same})
	repo := filepath.Join(root, "repo")
	for _, args := range [][]string{{"init", "-q"}, {"add", "assets/logo.png"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	report := searched(t, root).Report()
	if len(report.Groups) != 1 {
		t.Fatalf("%+v", report)
	}
	for _, item := range report.Groups[0].Copies {
		tracked := strings.Contains(item.Path, "repo")
		if tracked != (item.Locked == lockTracked) {
			t.Fatalf("%+v", item)
		}
	}
	if report.Reclaimable != report.Groups[0].Size {
		t.Fatalf("Reclaimable = %d", report.Reclaimable)
	}
}

func TestReclaimableAlwaysLeavesOneCopy(t *testing.T) {
	free := DuplicateGroup{Size: 10, Copies: []DuplicateCopy{{}, {}, {}}}
	if got := reclaimable(free); got != 20 {
		t.Fatalf("%d", got)
	}
	locked := DuplicateGroup{Size: 10, Copies: []DuplicateCopy{{Locked: lockTracked}, {}, {}}}
	if got := reclaimable(locked); got != 20 {
		t.Fatalf("%d", got)
	}
	allLocked := DuplicateGroup{Size: 10, Copies: []DuplicateCopy{{Locked: lockKeep}, {Locked: lockTracked}}}
	if got := reclaimable(allLocked); got != 0 {
		t.Fatalf("%d", got)
	}
}

func testReport() DuplicateReport {
	return DuplicateReport{Groups: []DuplicateGroup{
		{Hash: "uno", Size: 10, ContentSize: 10, Copies: []DuplicateCopy{
			{Path: at(`C:\a\1.bin`)}, {Path: at(`C:\b\1.bin`)}, {Path: at(`C:\c\1.bin`), Locked: lockTracked},
		}},
		{Hash: "dos", Size: 20, ContentSize: 20, Copies: []DuplicateCopy{{Path: at(`C:\a\2.bin`)}, {Path: at(`C:\b\2.bin`)}}},
	}}
}

func planCode(tasks map[string]dupTask, path string) actions.Code {
	task, ok := tasks[paths.Key(path)]
	if !ok {
		return "sin tarea"
	}
	return actions.CodeOf(task.err)
}

func TestPlanChoicesValidatesAgainstReport(t *testing.T) {
	cases := []struct {
		name   string
		choice DuplicateChoice
		path   string
		want   actions.Code
	}{
		{"válida", DuplicateChoice{at(`C:\a\1.bin`), []string{at(`C:\b\1.bin`)}}, at(`C:\b\1.bin`), ""},
		{"conservar lo mismo que se borra", DuplicateChoice{at(`C:\a\1.bin`), []string{at(`C:\A\1.BIN`)}}, at(`C:\A\1.BIN`), actions.CodeNoCopyLeft},
		{"la lista incluye la que queda", DuplicateChoice{at(`C:\a\1.bin`), []string{at(`C:\b\1.bin`), at(`C:\a\1.bin`)}}, at(`C:\b\1.bin`), actions.CodeNoCopyLeft},
		{"de otro grupo", DuplicateChoice{at(`C:\a\1.bin`), []string{at(`C:\b\2.bin`)}}, at(`C:\b\2.bin`), actions.CodeNotDuplicate},
		{"la que queda no existe", DuplicateChoice{at(`C:\z.bin`), []string{at(`C:\b\1.bin`)}}, at(`C:\b\1.bin`), actions.CodeNotDuplicate},
		{"ruta inventada", DuplicateChoice{at(`C:\a\1.bin`), []string{at(`C:\Windows\x.dll`)}}, at(`C:\Windows\x.dll`), actions.CodeNotDuplicate},
		{"rastreada por git", DuplicateChoice{at(`C:\a\1.bin`), []string{at(`C:\c\1.bin`)}}, at(`C:\c\1.bin`), actions.CodeKeep},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !paths.Same("a", "A") && c.path == at(`C:\A\1.BIN`) {
				t.Skip("este sistema distingue mayúsculas")
			}
			_, tasks := planChoices(testReport(), []DuplicateChoice{c.choice})
			if got := planCode(tasks, c.path); got != c.want {
				t.Fatalf("código = %q, se esperaba %q", got, c.want)
			}
		})
	}
}

// Dos decisiones cruzadas no pueden sumarse para borrar todas las copias.
func TestPlanChoicesRefusesCrossedChoices(t *testing.T) {
	_, tasks := planChoices(testReport(), []DuplicateChoice{
		{at(`C:\a\2.bin`), []string{at(`C:\b\2.bin`)}},
		{at(`C:\b\2.bin`), []string{at(`C:\a\2.bin`)}},
	})
	if got := planCode(tasks, at(`C:\b\2.bin`)); got != "" {
		t.Fatalf("primera: %q", got)
	}
	if got := planCode(tasks, at(`C:\a\2.bin`)); got != actions.CodeNoCopyLeft {
		t.Fatalf("segunda: %q", got)
	}
}

func waitClean(t *testing.T, service *DuplicateService) CleanStatus {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if status := service.CleanStatus(); status.State == cleanDone {
			return status
		}
	}
	t.Fatal("la limpieza no terminó")
	return CleanStatus{}
}

// Ida y vuelta real: una copia a la papelera, la otra intacta, y se restaura.
func TestCleanRealRoundTrip(t *testing.T) {
	isolateBin(t)
	same := dupBytes('a')
	root := dupFixture(t, map[string][]byte{"fotos/a.jpg": same, "respaldo/a.jpg": same})
	keep, remove := filepath.Join(root, "fotos", "a.jpg"), filepath.Join(root, "respaldo", "a.jpg")
	service := searched(t, root)

	if err := service.Clean([]DuplicateChoice{{Keep: keep, Delete: []string{remove}}}); err != nil {
		t.Fatal(err)
	}
	status := waitClean(t, service)
	if len(status.Outcomes) != 1 || status.Outcomes[0].Status != actions.StatusDone {
		t.Fatalf("%+v", status)
	}
	t.Cleanup(func() { restoreFromBin(t, remove) })
	if _, err := os.Lstat(remove); !os.IsNotExist(err) {
		t.Fatalf("la copia sigue ahí: %v", err)
	}
	if got, err := os.ReadFile(keep); err != nil || len(got) != dupSize {
		t.Fatalf("la que se conserva: %d, %v", len(got), err)
	}
	if report := service.Report(); len(report.Groups) != 0 || report.Reclaimable != 0 {
		t.Fatalf("debe salir del reporte: %+v", report)
	}
}

func TestCleanRefusesWhenKeepChangedAfterSearch(t *testing.T) {
	same := dupBytes('a')
	root := dupFixture(t, map[string][]byte{"fotos/a.jpg": same, "respaldo/a.jpg": same})
	keep, other := filepath.Join(root, "fotos", "a.jpg"), filepath.Join(root, "respaldo", "a.jpg")
	service := searched(t, root)

	changed := dupBytes('a')
	changed[dupSize/2] = 'x'
	if err := os.WriteFile(keep, changed, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := service.Clean([]DuplicateChoice{{Keep: keep, Delete: []string{other}}}); err != nil {
		t.Fatal(err)
	}
	status := waitClean(t, service)
	if status.Outcomes[0].Code != actions.CodeNoCopyLeft {
		t.Fatalf("%+v", status.Outcomes)
	}
	if _, err := os.Lstat(other); err != nil {
		t.Fatalf("no debía tocarla: %v", err)
	}
	if len(service.Report().Groups) != 1 {
		t.Fatal("el grupo debe seguir en el reporte")
	}
}

func TestCleanRefusesProtectedAndInventedPaths(t *testing.T) {
	same := dupBytes('a')
	root := dupFixture(t, map[string][]byte{"fotos/a.jpg": same, "respaldo/a.jpg": same})
	keep := filepath.Join(root, "fotos", "a.jpg")
	service := searched(t, root)
	outside := filepath.Join(root, "fuera.bin")
	if err := os.WriteFile(outside, same, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := service.Clean([]DuplicateChoice{{Keep: keep, Delete: []string{outside}}}); err != nil {
		t.Fatal(err)
	}
	status := waitClean(t, service)
	if status.Outcomes[0].Status == actions.StatusDone {
		t.Fatalf("%+v", status.Outcomes)
	}
	if _, err := os.Lstat(outside); err != nil {
		t.Fatalf("no debía tocarlo: %v", err)
	}
}

func TestNewScanInvalidatesReport(t *testing.T) {
	same := dupBytes('a')
	root := dupFixture(t, map[string][]byte{"a/x.bin": same, "b/x.bin": same})
	service := searched(t, root)
	if len(service.Report().Groups) != 1 {
		t.Fatal("debía encontrar el grupo")
	}
	service.scan.mu.Lock()
	service.scan.generation++
	service.scan.mu.Unlock()
	if status := service.Status(); status.State != dupIdle {
		t.Fatalf("%+v", status)
	}
	if report := service.Report(); len(report.Groups) != 0 {
		t.Fatalf("%+v", report)
	}
	err := service.Clean([]DuplicateChoice{{Keep: filepath.Join(root, "a", "x.bin"), Delete: []string{filepath.Join(root, "b", "x.bin")}}})
	if err == nil {
		t.Fatal("no debía limpiar con un reporte viejo")
	}
}

func TestCandidatesStartOnlyWithFinishedScan(t *testing.T) {
	service := &DuplicateService{scan: &ScanService{}}
	if err := service.Start(nil); err == nil {
		t.Fatal("debía rechazar sin escaneo")
	}
	service = &DuplicateService{scan: &ScanService{state: stateScanning}}
	if err := service.Start(nil); err == nil {
		t.Fatal("debía rechazar mientras escanea")
	}
}

func TestCleanRefusesOverflowAndKeepsCopy(t *testing.T) {
	binRoomOverride = 0
	t.Cleanup(func() { binRoomOverride = -1 })

	same := dupBytes('a')
	root := dupFixture(t, map[string][]byte{"fotos/a.jpg": same, "respaldo/a.jpg": same})
	keep, other := filepath.Join(root, "fotos", "a.jpg"), filepath.Join(root, "respaldo", "a.jpg")
	service := searched(t, root)

	if err := service.Clean([]DuplicateChoice{{Keep: keep, Delete: []string{other}}}); err != nil {
		t.Fatal(err)
	}
	status := waitClean(t, service)
	if status.Outcomes[0].Code != actions.CodeBinFull {
		t.Fatalf("%+v", status.Outcomes)
	}
	if _, err := os.Lstat(other); err != nil {
		t.Fatalf("no debía tocarla: %v", err)
	}
}

func TestInFoldersRespectsBoundaries(t *testing.T) {
	folders := []string{at(`C:\Fotos`), at(`D:\Respaldo\`)}
	inside := []string{at(`C:\Fotos\a.jpg`), at(`C:\Fotos\2019\a.jpg`), at(`D:\Respaldo\a.jpg`)}
	if paths.Same("a", "A") {
		inside = append(inside, at(`c:\fotos\2019\a.jpg`))
	}
	for _, path := range inside {
		if !inFolders(path, folders) {
			t.Errorf("%s debía entrar", path)
		}
	}
	for _, path := range []string{at(`C:\Fotos2\a.jpg`), at(`C:\Otra\Fotos\a.jpg`), at(`D:\a.jpg`)} {
		if inFolders(path, folders) {
			t.Errorf("%s no debía entrar", path)
		}
	}
	if !inFolders(at(`C:\x`), nil) {
		t.Error("sin carpetas vale todo")
	}
}

// Solo compara entre las carpetas elegidas: una copia afuera no cuenta.
func TestSearchOnlyInChosenFolders(t *testing.T) {
	same, other := dupBytes('a'), dupBytes('b')
	root := dupFixture(t, map[string][]byte{
		"fotos/2019/a.jpg": same,
		"respaldo/a.jpg":   same,
		"afuera/a.jpg":     same,
		"afuera/b.jpg":     other,
		"afuera2/b.jpg":    other,
	})
	report := searched(t, root, filepath.Join(root, "fotos"), filepath.Join(root, "respaldo")).Report()
	if len(report.Groups) != 1 || len(report.Groups[0].Copies) != 2 {
		t.Fatalf("%+v", report.Groups)
	}
	for _, item := range report.Groups[0].Copies {
		if strings.Contains(item.Path, "afuera") {
			t.Fatalf("no debía compararse: %s", item.Path)
		}
	}
}
