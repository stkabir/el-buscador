package scanner

type entryKind int

const (
	kindFile entryKind = iota
	kindDir
	kindLink
)

// rawEntry es un elemento de una carpeta, tal como lo da el sistema.
type rawEntry struct {
	name      string
	attrs     uint32
	tag       uint32
	endOfFile int64
	allocated int64
	id        fileID
	lastWrite int64
	// modified es lastWrite en intervalos de 100 ns desde 1601 (FILETIME): detecta
	// cambios de menos de un segundo.
	modified int64
	// accessed es el último acceso en segundos Unix. En muchos discos el sistema
	// deja de actualizarlo, así que puede parecerse mucho a la modificación.
	accessed int64
}

// dirReader lista una carpeta sin abrir los archivos que contiene.
type dirReader func(path string, visit func(rawEntry)) error
