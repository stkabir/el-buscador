package localfile

import "golang.org/x/sys/unix"

// sfDataless es SF_DATALESS de <sys/stat.h>: el contenido está en iCloud u otro
// servicio, y leerlo lo descargaría.
const sfDataless = 0x40000000

// IsCloudOnly indica si el contenido no está en el disco. Solo mira los datos ya leídos.
func IsCloudOnly(stat *unix.Stat_t) bool { return stat.Flags&sfDataless != 0 }
