package perf

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// TransparencyOn dice si la transparencia de Windows sigue activa.
func (s System) TransparencyOn() bool {
	value, ok, _ := s.storeOrReal().DWORD(HKCU(keyPersonalize), "EnableTransparency")
	return !ok || value != 0
}

// UIEffectsOn dice si las animaciones y efectos siguen activos.
func (s System) UIEffectsOn() bool {
	if s.spi == nil {
		return true
	}
	on, err := s.spi.UIEffectsOn()
	if err != nil {
		return true
	}
	return on
}

// MenuDelayOn dice si los menús siguen esperando su retardo (0 = instantáneos).
func (s System) MenuDelayOn() bool {
	value, ok, _ := s.storeOrReal().String(HKCU(keyDesktop), "MenuShowDelay")
	if !ok {
		return true
	}
	return value != "0"
}

// GameDVROn dice si la grabación en segundo plano sigue activa. El estado
// recomendado es que los dos valores estén en cero.
func (s System) GameDVROn() bool {
	enabled, ok1, _ := s.storeOrReal().DWORD(HKCU(keyGameConfig), "GameDVR_Enabled")
	capture, ok2, _ := s.storeOrReal().DWORD(HKCU(keyGameDVR), "AppCaptureEnabled")
	if !ok1 && !ok2 {
		return true // Sin valores, Windows los trae activos.
	}
	if ok1 && enabled == 0 && (!ok2 || capture == 0) {
		return false
	}
	if ok2 && capture == 0 && (!ok1 || enabled == 0) {
		return false
	}
	return true
}

// PowerScheme dice qué plan de energía está activo, por su GUID.
func (s System) PowerScheme() (string, error) {
	runner := s.runner
	if runner == nil {
		runner = execRunner{}
	}
	out, err := runner.Output("/getactivescheme")
	if err != nil {
		return "", err
	}
	return firstGUID(out), nil
}

// Startups lista los programas que arrancan con Windows: las llaves Run del
// usuario y del equipo, y las carpetas de inicio. Solo lee.
func (s System) Startups() ([]StartupEntry, error) {
	store := s.storeOrReal()
	var entries []StartupEntry
	if names, err := store.Names(HKCU(keyRun)); err == nil {
		for _, name := range names {
			command, _, _ := store.String(HKCU(keyRun), name)
			entries = append(entries, StartupEntry{
				Name: name, Command: command, Scope: "user", Kind: "run",
				Enabled: approvedOn(store, HKCU(keyRunApproved), name), CanToggle: true,
			})
		}
	}
	if names, err := store.Names(HKLM(keyRun)); err == nil {
		for _, name := range names {
			command, _, _ := store.String(HKLM(keyRun), name)
			entries = append(entries, StartupEntry{
				Name: name, Command: command, Scope: "system", Kind: "run",
				Enabled: approvedOn(store, HKLM(keyRunApproved), name), CanToggle: false,
			})
		}
	}
	entries = append(entries, folderEntries(store, userStartupDir(), "user")...)
	entries = append(entries, folderEntries(store, systemStartupDir(), "system")...)
	return entries, nil
}

func approvedOn(store Store, key KeyPath, name string) bool {
	data, ok, _ := store.Binary(key, name)
	if !ok {
		return true // Sin registro de baja: está habilitado.
	}
	return len(data) == 0 || data[0] != 3
}

func folderEntries(store Store, dir, scope string) []StartupEntry {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	approved := HKCU(keyFolderApproved)
	if scope == "system" {
		approved = HKLM(keyFolderApproved)
	}
	var out []StartupEntry
	for _, file := range files {
		name := file.Name()
		if file.IsDir() || !strings.EqualFold(filepath.Ext(name), ".lnk") {
			continue
		}
		out = append(out, StartupEntry{
			Name: name, Command: filepath.Join(dir, name), Scope: scope, Kind: "folder",
			Enabled: approvedOn(store, approved, name), CanToggle: scope == "user",
		})
	}
	return out
}

func userStartupDir() string {
	return filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs\Startup`)
}

func systemStartupDir() string {
	return filepath.Join(os.Getenv("ProgramData"), `Microsoft\Windows\Start Menu\Programs\StartUp`)
}

// SetStartup habilita o da de baja un programa de inicio del usuario, con el
// mecanismo que usa el propio Administrador de tareas. Los del sistema no se
// tocan desde aquí.
func (s System) SetStartup(entry StartupEntry, enabled bool) error {
	if entry.Scope != "user" {
		return errors.New("solo se pueden cambiar los del usuario actual")
	}
	approved := HKCU(keyRunApproved)
	if entry.Kind == "folder" {
		approved = HKCU(keyFolderApproved)
	}
	data := make([]byte, 12)
	if enabled {
		data[0] = 2
	} else {
		data[0] = 3
	}
	return s.storeOrReal().SetBinary(approved, entry.Name, data)
}

// Set aplica o revierte un ajuste por su ID. Devuelve cómo estaba antes, para
// que el diario de la app pueda revertir después.
func (s System) Set(id string, optimized bool) (Before, error) {
	switch id {
	case IDTransparency:
		return s.setTransparency(optimized)
	case IDUIEffects:
		return s.setUIEffects(optimized)
	case IDMenuDelay:
		return s.setMenuDelay(optimized)
	case IDGameDVR:
		return s.setGameDVR(id, optimized)
	case IDPowerPlan:
		return s.setPowerPlan(optimized)
	case IDHibernation:
		return s.setHibernation(optimized)
	}
	return Before{}, fmt.Errorf("ajuste desconocido: %s", id)
}

// Revert vuelve un ajuste a cómo estaba antes de tocarlo, según el diario.
func (s System) Revert(id string, before Before) error {
	switch before.Kind {
	case "dword":
		key := KeyFromPath(before.Path)
		if before.Existed {
			return s.storeOrReal().SetDWORD(key, before.Name, before.DWord)
		}
		return s.storeOrReal().DeleteValue(key, before.Name)
	case "string":
		key := KeyFromPath(before.Path)
		if before.Existed {
			return s.storeOrReal().SetString(key, before.Name, before.Str)
		}
		return s.storeOrReal().DeleteValue(key, before.Name)
	case "binary":
		key := KeyFromPath(before.Path)
		if before.Existed {
			return s.storeOrReal().SetBinary(key, before.Name, before.Bytes)
		}
		return s.storeOrReal().DeleteValue(key, before.Name)
	case "scheme":
		guid := before.GUID
		if guid == "" {
			guid = schemeBalanced
		}
		runner := s.runner
		if runner == nil {
			runner = execRunner{}
		}
		_, err := runner.Output("/setactive", guid)
		return err
	case "state":
		// La reversión pide volver al estado de antes: si ya estaba en su estado
		// recomendado, se vuelve a aplicar; si no, se devuelve al de Windows.
		_, err := s.Set(id, before.WasOptimized)
		return err
	case "multi":
		for _, part := range before.Parts {
			if err := s.Revert(id, part); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("reversión no soportada: %s", before.Kind)
}

func (s System) storeOrReal() Store {
	if s.store == nil {
		return registryStore{}
	}
	return s.store
}

func (s System) setTransparency(optimized bool) (Before, error) {
	key := HKCU(keyPersonalize)
	before := Before{Kind: "dword", Path: pathOf(key), Name: "EnableTransparency"}
	value, existed, err := s.storeOrReal().DWORD(key, "EnableTransparency")
	if err != nil {
		return before, err
	}
	before.Existed, before.DWord = existed, value
	target := int64(1)
	if optimized {
		target = 0
	}
	if err := s.storeOrReal().SetDWORD(key, "EnableTransparency", target); err != nil {
		return before, err
	}
	return before, nil
}

func (s System) setUIEffects(optimized bool) (Before, error) {
	was, err := s.spi.UIEffectsOn()
	if err != nil {
		return Before{}, err
	}
	before := Before{Kind: "state", WasOptimized: !was}
	if err := s.spi.SetUIEffects(!optimized); err != nil {
		return before, err
	}
	return before, nil
}

func (s System) setMenuDelay(optimized bool) (Before, error) {
	key := HKCU(keyDesktop)
	before := Before{Kind: "string", Path: pathOf(key), Name: "MenuShowDelay"}
	value, existed, err := s.storeOrReal().String(key, "MenuShowDelay")
	if err != nil {
		return before, err
	}
	before.Existed, before.Str = existed, value
	target := "400"
	if optimized {
		target = "0"
	}
	if err := s.storeOrReal().SetString(key, "MenuShowDelay", target); err != nil {
		return before, err
	}
	return before, nil
}

func (s System) setGameDVR(id string, optimized bool) (Before, error) {
	enabled := s.setGamePart(HKCU(keyGameConfig), "GameDVR_Enabled", optimized)
	capture := s.setGamePart(HKCU(keyGameDVR), "AppCaptureEnabled", optimized)
	if enabled.err != nil {
		return Before{}, enabled.err
	}
	if capture.err != nil {
		// El primero ya cambió: reviértelo antes de fallar.
		s.Revert(id, enabled.before)
		return Before{}, capture.err
	}
	return Before{Kind: "multi", Parts: []Before{enabled.before, capture.before}}, nil
}

type partResult struct {
	before Before
	err    error
}

func (s System) setGamePart(key KeyPath, name string, optimized bool) partResult {
	before := Before{Kind: "dword", Path: pathOf(key), Name: name}
	value, existed, err := s.storeOrReal().DWORD(key, name)
	before.Existed, before.DWord = existed, value
	if err != nil {
		return partResult{before, err}
	}
	target := int64(1)
	if optimized {
		target = 0
	} else if !existed {
		// Sin valor, el estado de Windows es el de siempre: se elimina.
		if err := s.storeOrReal().DeleteValue(key, name); err != nil {
			return partResult{before, err}
		}
		return partResult{before, nil}
	}
	if err := s.storeOrReal().SetDWORD(key, name, target); err != nil {
		return partResult{before, err}
	}
	return partResult{before, nil}
}

func (s System) setPowerPlan(optimized bool) (Before, error) {
	previous, err := s.PowerScheme()
	if err != nil {
		return Before{}, err
	}
	before := Before{Kind: "scheme", GUID: previous}
	target := schemeMin
	if !optimized {
		target = schemeBalanced
	}
	runner := s.runner
	if runner == nil {
		runner = execRunner{}
	}
	if _, err := runner.Output("/setactive", target); err != nil {
		return before, err
	}
	return before, nil
}

func (s System) setHibernation(optimized bool) (Before, error) {
	if !s.isElevated() {
		return Before{}, errors.New("requiere administrador")
	}
	runner := s.runner
	if runner == nil {
		runner = execRunner{}
	}
	arg := "/h"
	if optimized {
		// Apagar la hibernación libera el archivo de hibernación.
		if _, err := runner.Output(arg, "off"); err != nil {
			return Before{}, err
		}
		return Before{Kind: "state", WasOptimized: false}, nil
	}
	if _, err := runner.Output(arg, "on"); err != nil {
		return Before{}, err
	}
	return Before{Kind: "state", WasOptimized: true}, nil
}

// Elevated dice si este acceso a ajustes va con permisos de administrador, que
// hacen falta para hibernación y otros ajustes del sistema.
func (s System) Elevated() bool {
	return s.isElevated()
}

func (s System) isElevated() bool {
	if s.elevated != nil {
		return s.elevated()
	}
	return Elevated()
}
