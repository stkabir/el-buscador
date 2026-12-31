package disk

import (
	"strings"

	"golang.org/x/sys/unix"
)

func blockUnit(stat *unix.Statfs_t) uint32 { return stat.Bsize }

// diskFormats son los formatos de un disco real.
var diskFormats = map[string]bool{"apfs": true, "hfs": true, "exfat": true, "msdos": true}

// mountEntry es lo que hace falta saber de un montaje para decidir.
type mountEntry struct {
	point, format string
	flags         uint32
}

func fixedMounts() []string {
	count, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil || count == 0 {
		return []string{systemRoot}
	}
	// Uno de más, por si se conectó un disco entre las dos llamadas.
	stats := make([]unix.Statfs_t, count+4)
	count, err = unix.Getfsstat(stats, unix.MNT_NOWAIT)
	if err != nil {
		return []string{systemRoot}
	}
	entries := make([]mountEntry, 0, count)
	for i := range stats[:min(count, len(stats))] {
		stat := &stats[i]
		entries = append(entries, mountEntry{
			point:  unix.ByteSliceToString(stat.Mntonname[:]),
			format: unix.ByteSliceToString(stat.Fstypename[:]),
			flags:  stat.Flags,
		})
	}
	return selectMounts(entries)
}

// selectMounts deja "/" y los discos de /Volumes. Los otros volúmenes de macOS son parte
// de "/", y los de solo lectura suelen ser instaladores (.dmg) abiertos.
func selectMounts(entries []mountEntry) []string {
	points := []string{systemRoot}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.point, "/Volumes/") || !diskFormats[entry.format] {
			continue
		}
		if entry.flags&unix.MNT_LOCAL == 0 || entry.flags&(unix.MNT_RDONLY|unix.MNT_DONTBROWSE) != 0 {
			continue
		}
		if isSystemImage(entry.point) {
			continue
		}
		points = append(points, entry.point)
	}
	return points
}

// isSystemImage reconoce las imágenes que macOS y Xcode montan en /Volumes para sus propias
// piezas ("..._Cryptex", "..._Cryptex 1"). No son discos, y a veces no llevan ninguna marca.
func isSystemImage(point string) bool { return strings.Contains(point, "_Cryptex") }

// companions son los otros volúmenes que forman el mismo disco: en macOS, lo que ves en
// "/" se reparte entre el sistema y los datos.
func companions(drive string) []string {
	if drive == systemRoot {
		return []string{"/System/Volumes/Data"}
	}
	return nil
}
