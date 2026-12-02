package perf

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

// KeyPath identifica una llave del registro: raíz más ruta.
type KeyPath struct {
	Root registry.Key
	Sub  string
}

// Store lee y escribe valores concretos del registro. La interfaz existe para
// probar sin tocar el registro de verdad.
type Store interface {
	DWORD(key KeyPath, name string) (int64, bool, error)
	String(key KeyPath, name string) (string, bool, error)
	Binary(key KeyPath, name string) ([]byte, bool, error)
	SetDWORD(key KeyPath, name string, value int64) error
	SetString(key KeyPath, name string, value string) error
	SetBinary(key KeyPath, name string, value []byte) error
	DeleteValue(key KeyPath, name string) error
	Names(key KeyPath) ([]string, error)
}

// registryStore es el Store real contra el registro de Windows. Solo abre las
// llaves de la lista fija de ajustes.
type registryStore struct{}

func (registryStore) DWORD(key KeyPath, name string) (int64, bool, error) {
	k, err := registry.OpenKey(key.Root, key.Sub, registry.QUERY_VALUE)
	if err != nil {
		return 0, false, nil
	}
	defer k.Close()
	value, _, err := k.GetIntegerValue(name)
	if err != nil {
		return 0, false, nil
	}
	return int64(value), true, nil
}

func (registryStore) String(key KeyPath, name string) (string, bool, error) {
	k, err := registry.OpenKey(key.Root, key.Sub, registry.QUERY_VALUE)
	if err != nil {
		return "", false, nil
	}
	defer k.Close()
	value, _, err := k.GetStringValue(name)
	if err != nil {
		return "", false, nil
	}
	return value, true, nil
}

func (registryStore) Binary(key KeyPath, name string) ([]byte, bool, error) {
	k, err := registry.OpenKey(key.Root, key.Sub, registry.QUERY_VALUE)
	if err != nil {
		return nil, false, nil
	}
	defer k.Close()
	value, _, err := k.GetBinaryValue(name)
	if err != nil {
		return nil, false, nil
	}
	return value, true, nil
}

func (registryStore) SetDWORD(key KeyPath, name string, value int64) error {
	k, err := registry.OpenKey(key.Root, key.Sub, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue(name, uint32(value))
}

func (registryStore) SetString(key KeyPath, name string, value string) error {
	k, err := registry.OpenKey(key.Root, key.Sub, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(name, value)
}

func (registryStore) SetBinary(key KeyPath, name string, value []byte) error {
	k, err := registry.OpenKey(key.Root, key.Sub, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetBinaryValue(name, value)
}

func (registryStore) DeleteValue(key KeyPath, name string) error {
	k, err := registry.OpenKey(key.Root, key.Sub, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.DeleteValue(name)
}

func (registryStore) Names(key KeyPath) ([]string, error) {
	k, err := registry.OpenKey(key.Root, key.Sub, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	names, err := k.ReadValueNames(-1)
	return names, err
}

// KeyFromPath recompone una llave guardada en el diario de deshacer.
func KeyFromPath(path string) KeyPath {
	root, sub := path, ""
	switch {
	case strings.HasPrefix(strings.ToLower(path), "hkcu\\"):
		root, sub = "HKCU\\", path[5:]
	case strings.HasPrefix(strings.ToLower(path), "hklm\\"):
		root, sub = "HKLM\\", path[5:]
	default:
		return KeyPath{}
	}
	var key KeyPath
	key.Sub = strings.TrimPrefix(sub, `\`)
	switch root {
	case "HKCU\\":
		key.Root = registry.CURRENT_USER
	case "HKLM\\":
		key.Root = registry.LOCAL_MACHINE
	}
	return key
}
