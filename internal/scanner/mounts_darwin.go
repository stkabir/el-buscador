package scanner

// dataVolume es el volumen con todo lo que no es del sistema. macOS lo muestra unido a
// "/" con enlaces especiales (firmlinks): /Users en realidad vive ahí.
const dataVolume = "/System/Volumes/Data"

// companionVolumes son los otros volúmenes que forman el mismo disco que root.
func companionVolumes(root string) []string {
	if root == "/" {
		return []string{dataVolume}
	}
	return nil
}

// skippedMounts evita contar todo dos veces: /System/Volumes/Data es otra puerta a lo
// mismo que ya se ve en "/". Los demás son accesos especiales del sistema, no carpetas.
func skippedMounts(root string) map[string]bool {
	if root != "/" {
		return nil
	}
	return map[string]bool{"/System/Volumes": true, "/.vol": true, "/.nofollow": true, "/.resolve": true, "/dev": true}
}
