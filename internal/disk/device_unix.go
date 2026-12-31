//go:build darwin || linux

package disk

import (
	"path/filepath"

	"golang.org/x/sys/unix"
)

// OnFixed indica si path está directamente en uno de los discos de este equipo. Rechaza
// lo que está en un montaje de red o virtual, y también un punto de montaje: borrarlo
// tocaría otro disco.
func OnFixed(path string) bool {
	var item, parent unix.Stat_t
	if unix.Lstat(path, &item) != nil || unix.Lstat(filepath.Dir(path), &parent) != nil || item.Dev != parent.Dev {
		return false
	}
	drive := DriveOf(path)
	for _, root := range append([]string{drive}, companions(drive)...) {
		var stat unix.Stat_t
		if unix.Stat(root, &stat) == nil && stat.Dev == item.Dev {
			return true
		}
	}
	return false
}
