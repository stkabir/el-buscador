// Package perf lee y cambia ajustes de Windows que afectan la velocidad del
// sistema, con confirmación y reversión. Solo toca rutas y comandos de una lista
// fija: nunca acepta rutas ni valores que vengan de la interfaz.
package perf

import (
	"errors"

	"el-buscador/internal/rules"
)

// errSetFailed marca que el sistema no aceptó el cambio.
var errSetFailed = errors.New("no se pudo cambiar el ajuste")

// ErrUnsupported significa que este sistema no tiene los ajustes de Windows.
var ErrUnsupported = errors.New("solo disponible en Windows")

// IDs de los ajustes reales que maneja el paquete.
const (
	IDTransparency = "transparency"
	IDUIEffects    = "animations"
	IDMenuDelay    = "menu-delay"
	IDGameDVR      = "game-dvr"
	IDPowerPlan    = "power-plan"
	IDHibernation  = "hibernation"
)

// Estados de un ajuste: disponible para aplicar, ya aplicado, o solo consejo.
const (
	StateAvailable = "available"
	StateApplied   = "applied"
	StateInfo      = "info"
)

// Setting es la ficha de un ajuste: su semáforo dice cuánto conviene tocarlo.
type Setting struct {
	ID        string
	Level     rules.Level
	State     string
	CanRevert bool
}

// StartupEntry es un programa que arranca con Windows. CanToggle solo vale para
// los del usuario: los del sistema se cambian en el Administrador de tareas.
type StartupEntry struct {
	Name      string `json:"name"`
	Command   string `json:"command"`
	Scope     string `json:"scope"`   // "user" | "system"
	Kind      string `json:"kind"`    // "run" | "folder"
	Enabled   bool   `json:"enabled"`
	CanToggle bool   `json:"canToggle"`
}

// Before guarda cómo estaba un ajuste antes de tocarlo, para revertir exacto.
// Kind dice qué hay en los demás campos: "dword", "string", "binary", "scheme",
// "state" o "multi".
type Before struct {
	Kind         string   `json:"kind"`
	WasOptimized bool     `json:"wasOptimized"`
	Path         string   `json:"path"`
	Name         string   `json:"name"`
	Existed      bool     `json:"existed"`
	DWord        int64    `json:"dword"`
	Str          string   `json:"str"`
	Bytes        []byte   `json:"bytes"`
	GUID         string   `json:"guid"`
	Parts        []Before `json:"parts"`
}
