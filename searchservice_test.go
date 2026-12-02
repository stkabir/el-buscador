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

// readyScan escanea root igual que la app y deja el servicio como recién terminado.
func readyScan(t *testing.T, root string) *ScanService {
	t.Helper()
	result, err := scanner.ScanWith(context.Background(), root, nil, scanner.Options{SkipCandidates: devtrash.SkipForDuplicates})
	if err != nil {
		t.Fatal(err)
	}
	return &ScanService{
		state: stateDone, result: result,
		catalog: rules.New(rules.EnvFromOS()), findings: map[string]devtrash.Finding{},
		generation: 1,
	}
}

func searchFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"facturas/factura-azul.txt": "factura azul\n",
		"notas.txt":                 "la factura de marzo\notra cosa\n",
		"datos.bin":                 "factura en binario sin extensión de texto",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestSearchNameOnService(t *testing.T) {
	service := &SearchService{scan: readyScan(t, searchFixture(t))}

	match, err := service.Name("factura", 0, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if match.Total != 2 || len(match.Results) != 2 {
		t.Fatalf("%+v", match)
	}

	// El filtro de extensión deja fuera la carpeta y el binario: solo queda el .txt.
	match, err = service.Name("factura", 0, []string{"txt"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if match.Total != 1 {
		t.Fatalf("con extensión: %+v", match)
	}

	// Sin escaneo, no hay búsqueda.
	if _, err := (&SearchService{scan: &ScanService{}}).Name("x", 0, nil, 0); err == nil {
		t.Fatal("sin escaneo debía fallar")
	}
}

func TestContentSearchServiceFlow(t *testing.T) {
	service := &SearchService{scan: readyScan(t, searchFixture(t))}

	if err := service.StartContent("factura", nil, false); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if service.ContentStatus().State == searchDone {
			break
		}
	}
	if state := service.ContentStatus().State; state != searchDone {
		t.Fatalf("estado = %s", state)
	}
	report, err := service.ContentReport()
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Matches) != 2 {
		t.Fatalf("%+v", report.Matches)
	}
	for _, match := range report.Matches {
		if filepath.Ext(match.Path) != ".txt" {
			t.Fatalf("el binario no debía revisarse: %s", match.Path)
		}
	}
	if report.SkippedWrongExt != 1 {
		t.Fatalf("saltado por extensión = %d", report.SkippedWrongExt)
	}

	// Con cualquier extensión, el binario entra, pero es texto igual.
	if err := service.StartContent("factura", nil, true); err != nil {
		t.Fatal(err)
	}
	<-time.After(50 * time.Millisecond)
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if service.ContentStatus().State == searchDone {
			break
		}
	}
	report, err = service.ContentReport()
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Matches) != 3 {
		t.Fatalf("con AnyFile: %+v", report.Matches)
	}
}

func TestContentSearchRefusalsAndInvalidation(t *testing.T) {
	root := searchFixture(t)
	scan := readyScan(t, root)
	service := &SearchService{scan: scan}

	if err := service.StartContent("   ", nil, false); err == nil {
		t.Fatal("la consulta vacía debía fallar")
	}

	// Con un escaneo en curso no arranca.
	scan.mu.Lock()
	scan.state = stateScanning
	scan.mu.Unlock()
	if err := service.StartContent("factura", nil, false); err == nil {
		t.Fatal("con escaneo en curso debía fallar")
	}
	scan.mu.Lock()
	scan.state = stateDone
	scan.mu.Unlock()

	// Un escaneo nuevo invalida el resultado anterior.
	if err := service.StartContent("factura", nil, false); err != nil {
		t.Fatal(err)
	}
	scan.mu.Lock()
	scan.generation = 2
	scan.mu.Unlock()
	if state := service.ContentStatus().State; state != searchIdle {
		t.Fatalf("tras escaneo nuevo: %s, quiero idle", state)
	}
	if _, err := service.ContentReport(); err == nil {
		t.Fatal("el reporte invalidado debía fallar")
	}
}
