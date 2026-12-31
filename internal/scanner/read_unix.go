//go:build darwin || linux

package scanner

import (
	"errors"
	"io"
	"os"

	"golang.org/x/sys/unix"

	"el-buscador/internal/localfile"
)

// Atributos propios: resumen lo que importa de un stat.
const (
	attrDir uint32 = 1 << iota
	// attrLink es un enlace simbólico, u otro disco montado en la carpeta. No se
	// recorre: podría crear ciclos o contar lo mismo dos veces.
	attrLink
	// attrSpecial es un dispositivo, una tubería o un socket.
	attrSpecial
	attrCloudOnly
)

const (
	cloudOnlyAttrs = attrCloudOnly

	blockSize = 512 // st_blocks siempre usa esta unidad, sin importar el disco
	dirBatch  = 1024
)

// fileID identifica un archivo con más de un nombre. Los demás quedan en cero, para no
// guardar millones de números que no hacen falta.
type fileID struct{ dev, ino uint64 }

func (id fileID) reliable() bool { return id.ino != 0 }

func classify(attrs, _ uint32) entryKind {
	switch {
	case attrs&attrLink != 0:
		return kindLink
	case attrs&attrDir != 0:
		return kindDir
	}
	return kindFile
}

// comparable indica si un archivo se puede leer para compararlo.
func comparable(attrs, _ uint32) bool { return attrs&(attrLink|attrDir|attrSpecial) == 0 }

// measure devuelve lo que ocupa en disco y lo que falta por estar solo en nube.
func measure(attrs uint32, endOfFile, allocated int64) (size, cloud int64) {
	if attrs&cloudOnlyAttrs != 0 && endOfFile > allocated {
		return allocated, endOfFile - allocated
	}
	return allocated, 0
}

// boundary dice hasta dónde llega un escaneo: solo el disco de la raíz.
type boundary struct {
	root string
	// devices son los volúmenes que forman ese disco. En Mac son dos.
	devices map[uint64]bool
	// skip son carpetas que nunca se recorren, por ruta completa.
	skip map[string]bool
}

func (b boundary) crosses(path string, device uint64) bool {
	if b.skip[path] {
		return true
	}
	return len(b.devices) > 0 && !b.devices[device]
}

func newDirReader(root string) dirReader {
	limits := boundary{root: root, devices: map[uint64]bool{}, skip: skippedMounts(root)}
	for _, path := range append([]string{root}, companionVolumes(root)...) {
		var stat unix.Stat_t
		if unix.Stat(path, &stat) == nil {
			limits.devices[uint64(stat.Dev)] = true
		}
	}
	return limits.readDir
}

func (b boundary) readDir(path string, visit func(rawEntry)) error {
	flags := unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC
	if path != b.root {
		// Entre listar y abrir pudieron cambiarla por un enlace.
		flags |= unix.O_NOFOLLOW
	}
	fd, err := openRetry(path, flags)
	if err != nil {
		return err
	}
	dir := os.NewFile(uintptr(fd), path)
	defer dir.Close()

	prefix := path
	if prefix != "/" {
		prefix += "/"
	}
	for {
		names, err := dir.Readdirnames(dirBatch)
		for _, name := range names {
			var stat unix.Stat_t
			// Solo lee los datos del archivo, nunca su contenido ni el destino de un
			// enlace. Si ya no está, desapareció durante el escaneo.
			if unix.Fstatat(fd, name, &stat, unix.AT_SYMLINK_NOFOLLOW) != nil {
				continue
			}
			visit(b.entry(prefix+name, name, &stat))
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func openRetry(path string, flags int) (int, error) {
	for {
		fd, err := unix.Open(path, flags, 0)
		if !errors.Is(err, unix.EINTR) {
			return fd, err
		}
	}
}

func (b boundary) entry(path, name string, stat *unix.Stat_t) rawEntry {
	entry := rawEntry{
		name:      name,
		endOfFile: stat.Size,
		allocated: int64(stat.Blocks) * blockSize,
		lastWrite: max(stat.Mtim.Sec, 0),
		modified:  unixToFileTime(stat.Mtim),
		accessed:  max(stat.Atim.Sec, 0),
	}
	switch stat.Mode & unix.S_IFMT {
	case unix.S_IFDIR:
		entry.attrs = attrDir
		// Listar una carpeta que está solo en la nube también la descargaría.
		if b.crosses(path, uint64(stat.Dev)) || localfile.IsCloudOnly(stat) {
			entry.attrs |= attrLink
		}
		return entry
	case unix.S_IFLNK:
		entry.attrs = attrLink
		return entry
	case unix.S_IFREG:
	default:
		entry.attrs = attrSpecial
		entry.endOfFile, entry.allocated = 0, 0
	}
	if localfile.IsCloudOnly(stat) {
		entry.attrs |= attrCloudOnly
	}
	if stat.Nlink > 1 {
		entry.id = fileID{dev: uint64(stat.Dev), ino: stat.Ino}
	}
	return entry
}

// unixToFileTime usa la misma unidad que Windows, para que el resto de la app no tenga
// que distinguir.
func unixToFileTime(at unix.Timespec) int64 {
	const (
		intervalsPerSecond = 10_000_000
		secondsTo1970      = 11_644_473_600
	)
	return (int64(at.Sec)+secondsTo1970)*intervalsPerSecond + int64(at.Nsec)/100
}

// isGone indica que la carpeta desapareció durante el escaneo, o que la cambiaron por
// otra cosa. Es normal y no significa que falten permisos.
func isGone(err error) bool {
	return errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP)
}

func isElevated() bool { return os.Geteuid() == 0 }
