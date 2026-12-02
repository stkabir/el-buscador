package perf

import (
	"path/filepath"
	"strings"
	"testing"
)

func fakeSystem(store *FakeStore, spi *FakeSPI, runner *FakeRunner) System {
	if store == nil {
		store = NewFakeStore()
	}
	if spi == nil {
		spi = &FakeSPI{On: true}
	}
	if runner == nil {
		runner = &FakeRunner{ActiveScheme: schemeBalanced}
	}
	return System{store: store, spi: spi, runner: runner, elevated: func() bool { return false }}
}

func TestSetAndRevertTransparency(t *testing.T) {
	store := NewFakeStore()
	store.SetDWORD(HKCU(keyPersonalize), "EnableTransparency", 1)
	system := fakeSystem(store, nil, nil)

	before, err := system.Set(IDTransparency, true)
	if err != nil {
		t.Fatal(err)
	}
	if before.DWord != 1 || !before.Existed {
		t.Fatalf("antes: %+v", before)
	}
	if value, _, _ := store.DWORD(HKCU(keyPersonalize), "EnableTransparency"); value != 0 {
		t.Fatalf("tras aplicar: %d", value)
	}
	if system.TransparencyOn() {
		t.Fatal("sigue leyendo transparencia activa")
	}

	// La reversión vuelve al valor exacto de antes.
	if err := system.Revert(IDTransparency, before); err != nil {
		t.Fatal(err)
	}
	if value, _, _ := store.DWORD(HKCU(keyPersonalize), "EnableTransparency"); value != 1 {
		t.Fatalf("tras revertir: %d", value)
	}
}

func TestSetAndRevertMenuDelay(t *testing.T) {
	store := NewFakeStore()
	store.SetString(HKCU(keyDesktop), "MenuShowDelay", "400")
	system := fakeSystem(store, nil, nil)

	before, err := system.Set(IDMenuDelay, true)
	if err != nil {
		t.Fatal(err)
	}
	if value, _, _ := store.String(HKCU(keyDesktop), "MenuShowDelay"); value != "0" {
		t.Fatalf("tras aplicar: %q", value)
	}
	if system.MenuDelayOn() {
		t.Fatal("sigue leyendo retardo de menús")
	}
	if err := system.Revert(IDMenuDelay, before); err != nil {
		t.Fatal(err)
	}
	if value, _, _ := store.String(HKCU(keyDesktop), "MenuShowDelay"); value != "400" {
		t.Fatalf("tras revertir: %q", value)
	}

	// Sin valor previo, la reversión borra el valor: queda el estado de Windows.
	emptyStore := NewFakeStore()
	empty := fakeSystem(emptyStore, nil, nil)
	before, err = empty.Set(IDMenuDelay, true)
	if err != nil {
		t.Fatal(err)
	}
	if before.Existed {
		t.Fatal("no debía haber valor previo")
	}
	if err := empty.Revert(IDMenuDelay, before); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := emptyStore.String(HKCU(keyDesktop), "MenuShowDelay"); ok {
		t.Fatal("la reversión debía borrar el valor")
	}
}

func TestSetAndRevertGameDVR(t *testing.T) {
	store := NewFakeStore()
	store.SetDWORD(HKCU(keyGameConfig), "GameDVR_Enabled", 1)
	store.SetDWORD(HKCU(keyGameDVR), "AppCaptureEnabled", 1)
	system := fakeSystem(store, nil, nil)

	before, err := system.Set(IDGameDVR, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Parts) != 2 {
		t.Fatalf("partes: %+v", before)
	}
	if system.GameDVROn() {
		t.Fatal("sigue leyendo Game DVR activo")
	}
	if err := system.Revert(IDGameDVR, before); err != nil {
		t.Fatal(err)
	}
	if !system.GameDVROn() {
		t.Fatal("Game DVR debía volver a estar activo")
	}
}

func TestPowerPlanApplyAndRevert(t *testing.T) {
	runner := &FakeRunner{ActiveScheme: schemeBalanced}
	system := fakeSystem(nil, nil, runner)

	before, err := system.Set(IDPowerPlan, true)
	if err != nil {
		t.Fatal(err)
	}
	if before.GUID != schemeBalanced {
		t.Fatalf("plan previo: %s", before.GUID)
	}
	if last := runner.Calls[len(runner.Calls)-1]; last[0] != "/setactive" || last[1] != schemeMin {
		t.Fatalf("última llamada: %v", last)
	}
	if scheme, _ := system.PowerScheme(); scheme != schemeMin {
		t.Fatalf("esquema tras aplicar: %s", scheme)
	}
	if err := system.Revert(IDPowerPlan, before); err != nil {
		t.Fatal(err)
	}
	if last := runner.Calls[len(runner.Calls)-1]; last[0] != "/setactive" || last[1] != schemeBalanced {
		t.Fatalf("revertida: %v", last)
	}
}

func TestStartupsReadAndToggle(t *testing.T) {
	store := NewFakeStore()
	store.SetString(HKCU(keyRun), "MiApp", `cmd /c MiApp.exe`)
	system := fakeSystem(store, nil, nil)

	entries, err := system.Startups()
	if err != nil {
		t.Fatal(err)
	}
	var mine *StartupEntry
	for i, entry := range entries {
		if entry.Name == "MiApp" && entry.Scope == "user" {
			mine = &entries[i]
		}
	}
	if mine == nil || !mine.Enabled || !mine.CanToggle || mine.Command != `cmd /c MiApp.exe` {
		t.Fatalf("entrada: %+v", mine)
	}

	if err := system.SetStartup(*mine, false); err != nil {
		t.Fatal(err)
	}
	entries, _ = system.Startups()
	for _, entry := range entries {
		if entry.Name == "MiApp" && entry.Enabled {
			t.Fatal("sigue habilitada tras darla de baja")
		}
	}
	if err := system.SetStartup(*mine, true); err != nil {
		t.Fatal(err)
	}
	entries, _ = system.Startups()
	for _, entry := range entries {
		if entry.Name == "MiApp" && !entry.Enabled {
			t.Fatal("sigue de baja tras habilitarla")
		}
	}

	// Las del sistema se muestran, pero no se tocan.
	store.SetString(HKLM(keyRun), "DelSistema", `cmd /c sistema.exe`)
	entries, _ = system.Startups()
	var systemOne *StartupEntry
	for i, entry := range entries {
		if entry.Name == "DelSistema" {
			systemOne = &entries[i]
		}
	}
	if systemOne == nil || systemOne.Scope != "system" || systemOne.CanToggle {
		t.Fatalf("entrada de sistema: %+v", systemOne)
	}
	if err := system.SetStartup(*systemOne, false); err == nil {
		t.Fatal("no debía permitir tocar una entrada del sistema")
	}
}

func TestHibernationNeedsElevation(t *testing.T) {
	system := fakeSystem(nil, nil, &FakeRunner{})
	if _, err := system.Set(IDHibernation, true); err == nil {
		t.Fatal("sin administrador debía fallar")
	}

	elevated := fakeSystem(nil, nil, &FakeRunner{})
	elevated.elevated = func() bool { return true }
	if _, err := elevated.Set(IDHibernation, true); err != nil {
		t.Fatal(err)
	}
	calls := elevated.runner.(*FakeRunner).Calls
	if last := calls[len(calls)-1]; last[0] != "/h" || last[1] != "off" {
		t.Fatalf("llamada: %v", last)
	}
}

func TestUndoRoundTrip(t *testing.T) {
	undo := OpenUndo(filepath.Join(t.TempDir(), "undo.json"))
	if _, ok, _ := undo.Before(IDTransparency); ok {
		t.Fatal("sin registro no debe haber nada")
	}
	if err := undo.Record(IDTransparency, Before{Kind: "dword", DWord: 1, Existed: true}); err != nil {
		t.Fatal(err)
	}
	before, ok, err := undo.Before(IDTransparency)
	if err != nil || !ok || before.DWord != 1 {
		t.Fatalf("%+v, %v, %v", before, ok, err)
	}
	if err := undo.Forget(IDTransparency); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := undo.Before(IDTransparency); ok {
		t.Fatal("el registro debía haberse borrado")
	}
}

func TestFirstGUID(t *testing.T) {
	if got := firstGUID("GUID del plan de energía: a1841308-3541-4fac-ba05-d267ccd6d295"); got != schemeMin {
		t.Fatalf("guid = %s", got)
	}
	if got := firstGUID("Power Scheme GUID: 381b4222-f694-41f0-9685-ff5bb260df2e  (Balanced)"); !strings.HasPrefix(got, schemeBalanced) {
		t.Fatalf("guid = %s", got)
	}
	if got := firstGUID("sin guid aquí"); got != "" {
		t.Fatalf("guid = %s", got)
	}
}
