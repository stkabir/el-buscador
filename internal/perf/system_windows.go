package perf

import (
	"errors"
	"os/exec"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Rutas fijas de los ajustes: lo único que este paquete toca.
const (
	keyPersonalize    = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	keyDesktop        = `Control Panel\Desktop`
	keyGameConfig     = `System\GameConfigStore`
	keyGameDVR        = `Software\Microsoft\Windows\CurrentVersion\GameDVR`
	keyRun            = `Software\Microsoft\Windows\CurrentVersion\Run`
	keyRunApproved    = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	keyFolderApproved = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder`

	// schemeMin es el plan Rendimiento alto y schemeBalanced el Equilibrado.
	schemeMin      = "a1841308-3541-4fac-ba05-d267ccd6d295"
	schemeBalanced = "381b4222-f694-41f0-9685-ff5bb260df2e"
)

func HKCU(sub string) KeyPath { return KeyPath{Root: registry.CURRENT_USER, Sub: sub} }
func HKLM(sub string) KeyPath { return KeyPath{Root: registry.LOCAL_MACHINE, Sub: sub} }

// pathOf pinta una llave para el diario de deshacer.
func pathOf(key KeyPath) string {
	root := "HKLM"
	if key.Root == registry.CURRENT_USER {
		root = "HKCU"
	}
	return root + `\` + key.Sub
}

// Runner ejecuta comandos oficiales de Windows, siempre powercfg. La interfaz
// existe para probar sin cambiar el plan de energía de verdad.
type Runner interface {
	Output(args ...string) (string, error)
}

type execRunner struct{}

func (execRunner) Output(args ...string) (string, error) {
	out, err := exec.Command("powercfg", args...).CombinedOutput()
	return string(out), err
}

// SPI lee y cambia los efectos de animación de Windows, igual que hace el propio
// sistema con SystemParametersInfo.
type SPI interface {
	UIEffectsOn() (bool, error)
	SetUIEffects(on bool) error
}

type realSPI struct{}

const (
	spiGetUIEffects  = 0x0040
	spiSetUIEffects  = 0x0041
	spiUpdateIniFile = 0x01
	spiSendChange    = 0x02
)

var procSystemParametersInfo = windows.NewLazySystemDLL("user32.dll").NewProc("SystemParametersInfoW")

func (realSPI) UIEffectsOn() (bool, error) {
	var on uint32
	r1, _, _ := procSystemParametersInfo.Call(spiGetUIEffects, 0, uintptr(unsafe.Pointer(&on)), 0)
	if r1 == 0 {
		return true, nil // Sin respuesta, no se toca: el estado es el de Windows.
	}
	return on != 0, nil
}

func (realSPI) SetUIEffects(on bool) error {
	value := uint32(0)
	if on {
		value = 1
	}
	r1, _, _ := procSystemParametersInfo.Call(spiSetUIEffects, 0, uintptr(unsafe.Pointer(&value)), spiUpdateIniFile|spiSendChange)
	if r1 == 0 {
		return errors.New("no se pudo cambiar los efectos de animación")
	}
	return nil
}

// System agrupa el acceso a los ajustes: registro, efectos y comandos. Cada pieza
// se puede reemplazar para las pruebas.
type System struct {
	store    Store
	spi      SPI
	runner   Runner
	elevated func() bool
}

// NewSystem arma el acceso real a los ajustes.
func NewSystem() System {
	return System{store: registryStore{}, spi: realSPI{}, runner: execRunner{}, elevated: Elevated}
}

// NewTestSystem arma un acceso con piezas falsas, para que las pruebas jamás
// toquen el registro ni la configuración de la máquina.
func NewTestSystem(store Store, spi SPI, runner Runner, elevated func() bool) System {
	return System{store: store, spi: spi, runner: runner, elevated: elevated}
}

// Elevated dice si la app va con permisos de administrador, que hacen falta para
// hibernación y otros ajustes del sistema.
func Elevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// SchemeHighPerformance es el GUID del plan Rendimiento alto.
func SchemeHighPerformance() string { return schemeMin }

// SchemeBalanced es el GUID del plan Equilibrado, el de Windows por defecto.
func SchemeBalanced() string { return schemeBalanced }

// firstGUID saca el primer GUID de la salida de powercfg, que no depende del
// idioma de Windows.
func firstGUID(text string) string {
	runes := []rune(strings.ToLower(text))
	for i := 0; i+36 <= len(runes); i++ {
		if looksLikeGUID(runes[i : i+36]) {
			return string(runes[i : i+36])
		}
	}
	return ""
}

func looksLikeGUID(runes []rune) bool {
	for i, r := range runes {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if r != '-' {
				return false
			}
		case ('0' <= r && r <= '9') || ('a' <= r && r <= 'f'):
		default:
			return false
		}
	}
	return true
}
