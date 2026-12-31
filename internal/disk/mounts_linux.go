package disk

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

func blockUnit(stat *unix.Statfs_t) int64 {
	if stat.Frsize > 0 {
		return int64(stat.Frsize)
	}
	return int64(stat.Bsize)
}

// diskFormats son los formatos de un disco real. Deja fuera los de red, los virtuales y
// los de solo lectura, como los paquetes snap.
var diskFormats = map[string]bool{
	"ext2": true, "ext3": true, "ext4": true, "xfs": true, "btrfs": true, "f2fs": true,
	"jfs": true, "reiserfs": true, "bcachefs": true, "zfs": true,
	"ntfs": true, "ntfs3": true, "fuseblk": true, "exfat": true, "vfat": true,
}

// mountEntry es una línea de /proc/self/mountinfo.
type mountEntry struct {
	device string // "8:1"
	// root es qué carpeta del disco quedó montada: "/" salvo en un bind o en btrfs.
	root, point, format, source string
	readOnly                    bool
}

func readMounts() []mountEntry {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	return parseMounts(string(data))
}

// parseMounts lee el formato de proc(5): los campos opcionales terminan en "-".
func parseMounts(text string) []mountEntry {
	var entries []mountEntry
	for line := range strings.Lines(text) {
		fields := strings.Fields(line)
		dash := slices.Index(fields, "-")
		if dash < 6 || len(fields) < dash+3 {
			continue
		}
		entries = append(entries, mountEntry{
			device: fields[2], root: unescape(fields[3]), point: unescape(fields[4]),
			format: fields[dash+1], source: unescape(fields[dash+2]),
			readOnly: slices.Contains(strings.Split(fields[5], ","), "ro"),
		})
	}
	return entries
}

// unescape deshace los espacios y otros signos, que el kernel escribe como \040.
func unescape(field string) string {
	if !strings.Contains(field, `\`) {
		return field
	}
	var out strings.Builder
	for i := 0; i < len(field); i++ {
		if field[i] == '\\' && i+3 < len(field) {
			if code, err := strconv.ParseUint(field[i+1:i+4], 8, 8); err == nil {
				out.WriteByte(byte(code))
				i += 3
				continue
			}
		}
		out.WriteByte(field[i])
	}
	return out.String()
}

// MountPoints lista todos los puntos de montaje, de cualquier tipo.
func MountPoints() []string {
	entries := readMounts()
	points := make([]string, len(entries))
	for i, entry := range entries {
		points[i] = entry.point
	}
	return points
}

func fixedMounts() []string { return selectMounts(readMounts(), isRemovable) }

// selectMounts deja "/" y los discos con archivos del usuario. No repite un disco montado
// en dos lugares.
func selectMounts(entries []mountEntry, removable func(source string) bool) []string {
	points := []string{systemRoot}
	seen := map[string]bool{}
	for _, entry := range entries {
		if entry.point == systemRoot {
			seen[entry.device+entry.root] = true
		}
	}
	for _, entry := range entries {
		if entry.point == systemRoot || !diskFormats[entry.format] || entry.readOnly || isSystemMount(entry.point) {
			continue
		}
		// btrfs monta subvolúmenes, que sí son carpetas distintas. En los demás, una raíz
		// que no es "/" es una carpeta de otro disco vista desde otro lugar.
		if entry.root != "/" && entry.format != "btrfs" {
			continue
		}
		key := entry.device + entry.root
		if seen[key] || removable(entry.source) {
			continue
		}
		seen[key] = true
		points = append(points, entry.point)
	}
	return points
}

// isSystemMount descarta lo que no tiene archivos del usuario.
func isSystemMount(point string) bool {
	for _, folder := range []string{"/boot", "/efi", "/snap", "/proc", "/sys", "/dev", "/run/snapd", "/var/lib/docker", "/var/lib/containers", "/var/snap"} {
		if point == folder || strings.HasPrefix(point, folder+"/") {
			return true
		}
	}
	return false
}

// isRemovable pregunta al kernel si el disco es una memoria o tarjeta que se puede sacar.
func isRemovable(source string) bool {
	device, err := filepath.EvalSymlinks(source)
	if err != nil || !strings.HasPrefix(device, "/dev/") {
		return false
	}
	folder, err := filepath.EvalSymlinks(filepath.Join("/sys/class/block", filepath.Base(device)))
	if err != nil {
		return false
	}
	// Una partición no trae el dato: lo trae el disco que la contiene.
	for _, candidate := range []string{folder, filepath.Dir(folder)} {
		if data, err := os.ReadFile(filepath.Join(candidate, "removable")); err == nil {
			return strings.TrimSpace(string(data)) == "1"
		}
	}
	return false
}

func companions(string) []string { return nil }
