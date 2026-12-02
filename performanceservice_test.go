package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"el-buscador/internal/devtrash"
	"el-buscador/internal/perf"
	"el-buscador/internal/rules"
)

// perfFixture arma un escaneo con lo que dispara consejos, un sistema falso de
// ajustes y un diario de deshacer en una carpeta temporal.
func perfFixture(t *testing.T, files map[string]int64, elevated bool) (*PerformanceService, *ScanService, *perf.FakeStore) {
	t.Helper()
	root := t.TempDir()
	for name, size := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scan := readyScan(t, root)
	scan.report = devtrash.Report{SafeSize: 3 << 30}
	scan.findings = map[string]devtrash.Finding{}
	dups := &DuplicateService{
		scan: scan, state: dupDone, generation: 1,
		report: DuplicateReport{Groups: []DuplicateGroup{{Hash: "a", Copies: []DuplicateCopy{{Path: "x"}}}}},
	}
	dups.report.Reclaimable = 3 << 30

	store := perf.NewFakeStore()
	system := perf.NewTestSystem(store,
		&perf.FakeSPI{On: true},
		&perf.FakeRunner{ActiveScheme: perf.SchemeBalanced()},
		func() bool { return elevated },
	)
	service := &PerformanceService{
		scan: scan, dups: dups, system: system,
		undo: perf.OpenUndo(filepath.Join(t.TempDir(), "undo.json")),
	}
	return service, scan, store
}

func byID(report PerformanceReport, id string) *PerfSuggestion {
	for i, rec := range report.Suggestions {
		if rec.ID == id {
			return &report.Suggestions[i]
		}
	}
	return nil
}

func TestPerformanceOrderAndSemaphores(t *testing.T) {
	service, _, _ := perfFixture(t, map[string]int64{"chico.txt": 100}, false)

	report, err := service.Recommendations()
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Suggestions) == 0 {
		t.Fatal("sin sugerencias")
	}

	// El orden es fijo: básico arriba, avanzado abajo, mitos al final.
	rank := map[string]int{
		"space-low": 0, "dev-safe": 0, "dups": 0, "bin-full": 0,
		"transparency": 1, "animations": 1, "menu-delay": 1,
		"startup-apps": 1, "game-dvr": 1, "power-plan": 1,
		"hibernation": 1,
		"shadow-copies": 2, "search-index": 2,
		"pagefile-off": 3, "ssd-defrag": 3, "ram-cleaners": 3,
	}
	seen := -1
	for _, rec := range report.Suggestions {
		position, known := rank[rec.ID]
		if !known {
			t.Fatalf("sugerencia sin rango: %s", rec.ID)
		}
		if position < seen {
			t.Fatalf("fuera de orden: %s después de un rango mayor", rec.ID)
		}
		seen = position
	}

	// El semáforo siempre presente y válido.
	valid := map[rules.Level]bool{rules.LevelSafe: true, rules.LevelReview: true, rules.LevelKeep: true}
	for _, rec := range report.Suggestions {
		if !valid[rec.Level] {
			t.Fatalf("semáforo inválido en %s: %s", rec.ID, rec.Level)
		}
	}

	// Los mitos: rojo, solo texto, sin acción.
	for _, id := range []string{"pagefile-off", "ssd-defrag", "ram-cleaners"} {
		myth := byID(report, id)
		if myth == nil || myth.Level != rules.LevelKeep || myth.State != perf.StateInfo || myth.Action != "" {
			t.Fatalf("mito %s: %+v", id, myth)
		}
	}

	// Los ajustes arrancan disponibles con su semáforo.
	transparency := byID(report, "transparency")
	if transparency == nil || transparency.Level != rules.LevelSafe || transparency.State != perf.StateAvailable {
		t.Fatalf("transparencia: %+v", transparency)
	}
	if rec := byID(report, "power-plan"); rec == nil || rec.Level != rules.LevelReview || rec.NeedsAdmin {
		t.Fatalf("plan de energía: %+v", rec)
	}
}

func TestPerformanceApplyAndRevert(t *testing.T) {
	service, _, store := perfFixture(t, map[string]int64{}, false)

	if err := service.Apply("transparency"); err != nil {
		t.Fatal(err)
	}
	if value, _, _ := store.DWORD(perf.HKCU("Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize"), "EnableTransparency"); value != 0 {
		t.Fatalf("tras aplicar: %d", value)
	}
	report, err := service.Recommendations()
	if err != nil {
		t.Fatal(err)
	}
	rec := byID(report, "transparency")
	if rec.State != perf.StateApplied || !rec.CanRevert {
		t.Fatalf("tras aplicar: %+v", rec)
	}

	if err := service.Revert("transparency"); err != nil {
		t.Fatal(err)
	}
	report, err = service.Recommendations()
	if err != nil {
		t.Fatal(err)
	}
	rec = byID(report, "transparency")
	if rec.State != perf.StateAvailable || rec.CanRevert {
		t.Fatalf("tras revertir: %+v", rec)
	}

	// Revertir sin cambio previo falla.
	if err := service.Revert("transparency"); err == nil {
		t.Fatal("no había cambios que deshacer")
	}
}

func TestPerformanceHibernationByElevation(t *testing.T) {
	// Sin admin: solo consejo con el comando oficial.
	service, _, _ := perfFixture(t, map[string]int64{"hiberfil.sys": 3 << 30}, false)
	report, err := service.Recommendations()
	if err != nil {
		t.Fatal(err)
	}
	hiber := byID(report, "hibernation")
	if hiber == nil || hiber.State != perf.StateInfo || !hiber.NeedsAdmin {
		t.Fatalf("sin admin: %+v", hiber)
	}
	if !strings.Contains(hiber.Detail.ES, "powercfg") {
		t.Fatalf("el detalle no trae el comando: %q", hiber.Detail.ES)
	}

	// Con admin: interruptor real, disponible para aplicar.
	service, _, _ = perfFixture(t, map[string]int64{"hiberfil.sys": 3 << 30}, true)
	report, err = service.Recommendations()
	if err != nil {
		t.Fatal(err)
	}
	hiber = byID(report, "hibernation")
	if hiber == nil || hiber.State != perf.StateAvailable || hiber.NeedsAdmin {
		t.Fatalf("con admin: %+v", hiber)
	}
	if hiber.Size != 3<<30 {
		t.Fatalf("tamaño: %+v", hiber)
	}
}

// Sin escaneo no hay pestaña que mostrar.
func TestPerformanceRequiresScan(t *testing.T) {
	service := &PerformanceService{scan: &ScanService{}, dups: &DuplicateService{}}
	if _, err := service.Recommendations(); err == nil {
		t.Fatal("sin escaneo debía fallar")
	}
}

func TestHumanSize(t *testing.T) {
	cases := map[int64]string{
		512 << 20: "512 MB",
		3 << 30:   "3.0 GB",
		12 << 30:  "12 GB",
		500 << 10: "500 KB",
	}
	for size, want := range cases {
		if got := humanSize(size); got != want {
			t.Errorf("humanSize(%d) = %q, quiero %q", size, got, want)
		}
	}
}
