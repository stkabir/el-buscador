//go:build darwin && cgo

package localfile

/*
#include <sys/resource.h>
*/
import "C"

// init le pide a macOS que nunca descargue archivos de la nube por culpa de esta app ni
// de lo que ejecute, como git. Leer uno falla en vez de bajarlo. Es una segunda defensa:
// el escaneo ya los salta por su marca.
func init() {
	C.setiopolicy_np(C.IOPOL_TYPE_VFS_MATERIALIZE_DATALESS_FILES, C.IOPOL_SCOPE_PROCESS, C.IOPOL_MATERIALIZE_DATALESS_FILES_OFF)
}
