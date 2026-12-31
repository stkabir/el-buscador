package main

import (
	"runtime"

	"el-buscador/internal/perf"
)

const releasesPage = "https://github.com/" + updateRepository + "/releases"

// SystemInfo dice en qué sistema corre la app y qué funciones tiene ahí.
type SystemInfo struct {
	// OS es "windows", "darwin" o "linux".
	OS string `json:"os"`
	// Performance: consejos y ajustes de velocidad.
	Performance bool `json:"performance"`
	// FreeUp: sacar del disco lo que ya está en la nube, sin borrarlo.
	FreeUp bool `json:"freeUp"`
	// FastScan: leer el índice del disco al abrir la app como administrador.
	FastScan bool `json:"fastScan"`
	// SelfUpdate: la app se actualiza sola. Si no, se abre la página de descargas.
	SelfUpdate bool `json:"selfUpdate"`
}

// SystemService le dice a la interfaz qué mostrar.
type SystemService struct{}

// Info no cambia mientras la app está abierta.
func (*SystemService) Info() SystemInfo {
	windows := runtime.GOOS == "windows"
	return SystemInfo{
		OS: runtime.GOOS, Performance: perf.Supported,
		FreeUp: windows, FastScan: windows, SelfUpdate: selfUpdates,
	}
}

// OpenReleases abre en el navegador la página de descargas. La dirección es fija.
func (*SystemService) OpenReleases() error {
	return openPage(releasesPage)
}
