//go:build windows

package perf

// Duplicados de prueba para los ajustes: jamás tocan el registro ni la
// configuración real de la máquina que corre los tests.

// FakeStore es un Store en memoria, sembrado por los tests.
type FakeStore struct {
	Dwords   map[KeyPath]map[string]int64
	Strings  map[KeyPath]map[string]string
	Binaries map[KeyPath]map[string][]byte
}

func NewFakeStore() *FakeStore {
	return &FakeStore{
		Dwords:   map[KeyPath]map[string]int64{},
		Strings:  map[KeyPath]map[string]string{},
		Binaries: map[KeyPath]map[string][]byte{},
	}
}

func (f *FakeStore) DWORD(key KeyPath, name string) (int64, bool, error) {
	values, ok := f.Dwords[key]
	if !ok {
		return 0, false, nil
	}
	value, ok := values[name]
	return value, ok, nil
}

func (f *FakeStore) String(key KeyPath, name string) (string, bool, error) {
	values, ok := f.Strings[key]
	if !ok {
		return "", false, nil
	}
	value, ok := values[name]
	return value, ok, nil
}

func (f *FakeStore) Binary(key KeyPath, name string) ([]byte, bool, error) {
	values, ok := f.Binaries[key]
	if !ok {
		return nil, false, nil
	}
	value, ok := values[name]
	return value, ok, nil
}

func (f *FakeStore) SetDWORD(key KeyPath, name string, value int64) error {
	if f.Dwords[key] == nil {
		f.Dwords[key] = map[string]int64{}
	}
	f.Dwords[key][name] = value
	return nil
}

func (f *FakeStore) SetString(key KeyPath, name string, value string) error {
	if f.Strings[key] == nil {
		f.Strings[key] = map[string]string{}
	}
	f.Strings[key][name] = value
	return nil
}

func (f *FakeStore) SetBinary(key KeyPath, name string, value []byte) error {
	if f.Binaries[key] == nil {
		f.Binaries[key] = map[string][]byte{}
	}
	f.Binaries[key][name] = value
	return nil
}

func (f *FakeStore) DeleteValue(key KeyPath, name string) error {
	if values, ok := f.Dwords[key]; ok {
		delete(values, name)
	}
	if values, ok := f.Strings[key]; ok {
		delete(values, name)
	}
	if values, ok := f.Binaries[key]; ok {
		delete(values, name)
	}
	return nil
}

func (f *FakeStore) Names(key KeyPath) ([]string, error) {
	var names []string
	for name := range f.Dwords[key] {
		names = append(names, name)
	}
	for name := range f.Strings[key] {
		names = append(names, name)
	}
	for name := range f.Binaries[key] {
		names = append(names, name)
	}
	return names, nil
}

// FakeSPI simula los efectos de animación.
type FakeSPI struct {
	On      bool
	FailSet bool
}

func (f *FakeSPI) UIEffectsOn() (bool, error) { return f.On, nil }

func (f *FakeSPI) SetUIEffects(on bool) error {
	if f.FailSet {
		return errSetFailed
	}
	f.On = on
	return nil
}

// FakeRunner graba las llamadas a powercfg y responde lo sembrado.
type FakeRunner struct {
	ActiveScheme string
	Calls        [][]string
	FailSet      bool
}

func (f *FakeRunner) Output(args ...string) (string, error) {
	f.Calls = append(f.Calls, args)
	if args[0] == "/getactivescheme" {
		return "GUID del plan de energía: " + f.ActiveScheme, nil
	}
	if args[0] == "/setactive" && len(args) > 1 {
		f.ActiveScheme = args[1]
	}
	if f.FailSet {
		return "", errSetFailed
	}
	return "", nil
}
