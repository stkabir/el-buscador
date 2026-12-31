//go:build darwin || linux

package actions

import (
	"math"

	"el-buscador/internal/disk"
)

// checkRecycleBin no tiene nada que revisar: fuera de Windows la papelera no tiene un
// tope. La garantía es MoveToTrash, que nunca borra.
func checkRecycleBin(string, int64) error { return nil }

// RecycleBinSpace describe la papelera del disco donde está path. Mover algo ahí no ocupa
// espacio nuevo ni descarta lo anterior, así que cabe todo lo que ya está en el disco.
func RecycleBinSpace(path string) (BinSpace, error) {
	usage, err := disk.Of(disk.DriveOf(path))
	if err != nil {
		return BinSpace{}, err
	}
	total := int64(min(usage.Total, math.MaxInt64))
	return BinSpace{Capacity: total, Room: total, Known: true}, nil
}
