package scanner

import "el-buscador/internal/disk"

func companionVolumes(string) []string { return nil }

// skippedMounts son los puntos de montaje. El número de dispositivo no alcanza: una
// carpeta montada en otro lugar (bind) tiene el mismo que la original.
func skippedMounts(root string) map[string]bool {
	skip := map[string]bool{}
	for _, point := range disk.MountPoints() {
		if point != root {
			skip[point] = true
		}
	}
	return skip
}
