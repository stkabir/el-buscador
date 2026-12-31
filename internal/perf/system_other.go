//go:build !windows

package perf

import "os"

// Supported indica si este sistema tiene los ajustes que maneja el paquete.
const Supported = false

// System se niega a todo: los ajustes son de Windows, y la interfaz no los muestra.
type System struct{}

func NewSystem() System { return System{} }

// Elevated dice si la app corre como administrador del sistema.
func Elevated() bool { return os.Geteuid() == 0 }

func (System) Elevated() bool { return Elevated() }

func (System) TransparencyOn() bool { return false }
func (System) UIEffectsOn() bool    { return false }
func (System) MenuDelayOn() bool    { return false }
func (System) GameDVROn() bool      { return false }

func (System) PowerScheme() (string, error)      { return "", ErrUnsupported }
func (System) Startups() ([]StartupEntry, error) { return nil, ErrUnsupported }

func (System) SetStartup(StartupEntry, bool) error { return ErrUnsupported }
func (System) Set(string, bool) (Before, error)    { return Before{}, ErrUnsupported }
func (System) Revert(string, Before) error         { return ErrUnsupported }

func SchemeHighPerformance() string { return "" }
func SchemeBalanced() string        { return "" }
