// Package disk lee el espacio de los discos del sistema.
package disk

import (
	"slices"

	"el-buscador/internal/paths"
)

// Usage describe el espacio de un disco, en bytes.
type Usage struct {
	// Drive es "C:" en Windows y la carpeta donde está montado en Mac y Linux.
	Drive string `json:"drive"`
	Total uint64 `json:"total"`
	Free  uint64 `json:"free"`
	// System indica el disco donde está instalado el sistema.
	System bool `json:"system"`
}

// IsFixed indica si drive es un disco fijo de este equipo.
func IsFixed(drive string) bool {
	drives, err := Fixed()
	if err != nil {
		return false
	}
	return slices.ContainsFunc(drives, func(usage Usage) bool { return paths.Same(usage.Drive, drive) })
}

func systemFirst(drives []Usage) {
	slices.SortStableFunc(drives, func(a, b Usage) int {
		switch {
		case a.System && !b.System:
			return -1
		case b.System && !a.System:
			return 1
		}
		return 0
	})
}
