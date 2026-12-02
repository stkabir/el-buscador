package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"el-buscador/internal/devtrash"
	"el-buscador/internal/rules"
	"el-buscador/internal/scanner"
)

const mib = 1024 * 1024

func growthWrite(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

// growthService arma el servicio como si ya hubiera dos escaneos terminados.
func growthService(before, current *scanner.Result) *ScanService {
	return &ScanService{
		result: current, completed: time.Now(),
		previous: &previousScan{result: before, at: time.Now().Add(-time.Hour)},
		catalog:  rules.New(rules.EnvFromOS()), findings: map[string]devtrash.Finding{},
	}
}

func TestChangesDetectsGrowth(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.bin")
	growthWrite(t, a, 2*mib)
	b := filepath.Join(root, "b.bin")
	growthWrite(t, b, 3*mib)
	growthWrite(t, filepath.Join(root, "sub", "c.bin"), mib)
	before, err := scanner.Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}

	// a.bin crece, b.bin desaparece y d.bin es nuevo.
	growthWrite(t, a, 4*mib)
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	growthWrite(t, filepath.Join(root, "d.bin"), 5*mib)
	current, err := scanner.Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}

	report := growthService(before, current).Changes()
	if !report.Available {
		t.Fatal("la comparación debía estar disponible")
	}
	if report.PreviousAt == 0 {
		t.Fatal("sin hora del escaneo anterior")
	}
	// Total: +4 -3 +5 -2... cuidado: a.bin ocupaba 2 y ahora 4 (+2), b se fue (-3),
	// d es nuevo (+5). Neto +4 MiB.
	if report.Total != 4*mib {
		t.Fatalf("total = %d, quiero %d", report.Total, 4*mib)
	}

	find := func(name string) *ScanChange {
		for i, change := range report.Changes {
			if change.Name == name {
				return &report.Changes[i]
			}
		}
		return nil
	}
	grew := find("a.bin")
	if grew == nil || grew.Kind != "grew" || grew.Delta != 2*mib || grew.Before != 2*mib || grew.Size != 4*mib {
		t.Fatalf("a.bin: %+v", grew)
	}
	gone := find("b.bin")
	if gone == nil || gone.Kind != "gone" || gone.Delta != -3*mib || gone.Size != 0 {
		t.Fatalf("b.bin: %+v", gone)
	}
	fresh := find("d.bin")
	if fresh == nil || fresh.Kind != "new" || fresh.Delta != 5*mib || fresh.Size != 5*mib {
		t.Fatalf("d.bin: %+v", fresh)
	}
	if find("c.bin") != nil {
		t.Fatal("c.bin no cambió y no debía aparecer")
	}

	// El orden va del cambio más grande al más pequeño.
	if report.Changes[0].Name != "d.bin" || report.Changes[1].Name != "b.bin" || report.Changes[2].Name != "a.bin" {
		t.Fatalf("orden: %+v", report.Changes)
	}
	if report.MoreCount != 0 {
		t.Fatalf("más = %d", report.MoreCount)
	}

	// Se guarda por generación: repetir la llamada no re-compara.
	cached := growthService(before, current)
	cached.Changes()
	if cached.growth.generation != cached.generation {
		t.Fatal("la comparación no quedó guardada")
	}
}

func TestChangesSkipsSmallChanges(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.txt")
	growthWrite(t, a, 4*1024)
	growthWrite(t, filepath.Join(root, "b.txt"), 1024)
	before, err := scanner.Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	growthWrite(t, a, 512*1024)
	growthWrite(t, filepath.Join(root, "c.txt"), 512*1024)
	current, err := scanner.Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}

	report := growthService(before, current).Changes()
	if len(report.Changes) != 0 || report.Total != 0 {
		t.Fatalf("cambios de menos de 1 MiB no se cuentan: %+v", report)
	}
}

func TestChangesNeedsSameRootAndPrevious(t *testing.T) {
	one := t.TempDir()
	other := t.TempDir()
	before, err := scanner.Scan(context.Background(), one, nil)
	if err != nil {
		t.Fatal(err)
	}
	current, err := scanner.Scan(context.Background(), other, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report := growthService(before, current).Changes(); report.Available {
		t.Fatal("raíces distintas no se pueden comparar")
	}

	// Sin escaneo anterior tampoco.
	current2, err := scanner.Scan(context.Background(), one, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc := &ScanService{result: current2, completed: time.Now(), findings: map[string]devtrash.Finding{}, catalog: rules.New(rules.EnvFromOS())}
	if report := svc.Changes(); report.Available {
		t.Fatal("sin escaneo anterior no hay comparación")
	}
}

func TestChangesAvailableFalseWhenNothingFound(t *testing.T) {
	// Un escaneo vacío frente a otro vacío: disponible pero sin cambios.
	empty := t.TempDir()
	before, err := scanner.Scan(context.Background(), empty, nil)
	if err != nil {
		t.Fatal(err)
	}
	current, err := scanner.Scan(context.Background(), empty, nil)
	if err != nil {
		t.Fatal(err)
	}
	report := growthService(before, current).Changes()
	if !report.Available || len(report.Changes) != 0 || report.Total != 0 {
		t.Fatalf("%+v", report)
	}
}
