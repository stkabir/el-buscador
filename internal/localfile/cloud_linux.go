package localfile

import "golang.org/x/sys/unix"

// IsCloudOnly siempre es false: Linux no tiene una marca estándar para archivos que
// están solo en la nube. Los servicios que se montan como disco no se recorren.
func IsCloudOnly(*unix.Stat_t) bool { return false }
