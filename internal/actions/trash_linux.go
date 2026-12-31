package actions

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"el-buscador/internal/disk"
	"el-buscador/internal/paths"
)

// Implementa la especificación de papelera de freedesktop.org, la misma que usan GNOME,
// KDE y los demás escritorios:
// https://specifications.freedesktop.org/trash-spec/latest/

const maxTrashNames = 10_000

// trashCan es una papelera. base vacío significa que guarda rutas absolutas; si no, las
// guarda relativas a base, como pide la especificación para otros discos.
type trashCan struct{ dir, base string }

func dataHome() (string, error) {
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", errors.New("no se encontró la carpeta del usuario")
	}
	return filepath.Join(home, ".local", "share"), nil
}

func inHomeTrash(path string) bool {
	data, err := dataHome()
	if err != nil {
		return false
	}
	trash := filepath.Join(data, "Trash")
	if real, err := filepath.EvalSymlinks(trash); err == nil && (paths.Same(path, real) || paths.Inside(path, real)) {
		return true
	}
	return paths.Same(path, trash) || paths.Inside(path, trash)
}

// MoveToTrash manda path a la papelera y devuelve dónde quedó. Solo cambia el archivo de
// lugar dentro del mismo disco: si no se puede, falla y el elemento sigue donde estaba.
func MoveToTrash(path string, canceled func() bool) (string, error) {
	if canceled() {
		return "", ErrCanceled
	}
	device, err := deviceOf(path)
	if err != nil {
		return "", fmt.Errorf("leer %q: %w", path, err)
	}
	can, err := trashFor(path, device)
	if err != nil {
		return "", err
	}
	return can.move(path)
}

func deviceOf(path string) (uint64, error) {
	var stat unix.Stat_t
	if err := unix.Lstat(path, &stat); err != nil {
		return 0, err
	}
	return uint64(stat.Dev), nil
}

// trashFor elige la papelera del mismo disco: la del usuario, o la de la raíz del disco.
func trashFor(path string, device uint64) (trashCan, error) {
	if data, err := dataHome(); err == nil {
		dir := filepath.Join(data, "Trash")
		if prepareTrash(dir) == nil {
			if at, err := deviceOf(filepath.Join(dir, "files")); err == nil && at == device {
				return trashCan{dir: dir}, nil
			}
		}
	}

	top := disk.DriveOf(path)
	uid := strconv.Itoa(os.Getuid())
	var options []string
	// La compartida solo vale si es una carpeta real con el bit que impide borrar lo de
	// otros usuarios.
	if info, err := os.Lstat(filepath.Join(top, ".Trash")); err == nil && info.IsDir() && info.Mode()&os.ModeSticky != 0 {
		options = append(options, filepath.Join(top, ".Trash", uid))
	}
	options = append(options, filepath.Join(top, ".Trash-"+uid))
	var last error
	for _, dir := range options {
		if last = prepareTrash(dir); last != nil {
			continue
		}
		at, err := deviceOf(filepath.Join(dir, "files"))
		if err == nil && at == device {
			return trashCan{dir: dir, base: top}, nil
		}
		last = unix.EXDEV
	}
	return trashCan{}, trashError(last)
}

// prepareTrash crea la papelera si falta. Rechaza una que sea un enlace o de otro usuario.
func prepareTrash(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	for _, folder := range []string{dir, filepath.Join(dir, "files"), filepath.Join(dir, "info")} {
		if err := os.Mkdir(folder, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		var stat unix.Stat_t
		if err := unix.Lstat(folder, &stat); err != nil {
			return err
		}
		if stat.Mode&unix.S_IFMT != unix.S_IFDIR || int(stat.Uid) != os.Getuid() {
			return unix.EPERM
		}
	}
	return nil
}

func (c trashCan) move(path string) (string, error) {
	original := path
	if c.base != "" {
		relative, err := filepath.Rel(c.base, path)
		if err != nil || strings.HasPrefix(relative, "..") {
			return "", fmt.Errorf("%w: %q no está en ese disco", ErrWouldDeletePermanently, path)
		}
		original = relative
	}
	content := "[Trash Info]\nPath=" + escapePath(original) + "\nDeletionDate=" + time.Now().Format("2006-01-02T15:04:05") + "\n"

	base := filepath.Base(path)
	for attempt := range maxTrashNames {
		name := base
		if attempt > 0 {
			name = numberedName(base, attempt+1)
		}
		// Crear la ficha reserva el nombre: solo un programa puede lograrlo.
		info := filepath.Join(c.dir, "info", name+".trashinfo")
		if err := writeNew(info, content); err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return "", trashError(err)
		}
		target := filepath.Join(c.dir, "files", name)
		err := renameNew(path, target)
		if err == nil {
			return confirmTrashed(path, target)
		}
		os.Remove(info) // la ficha que se acaba de crear, no el elemento
		if errors.Is(err, unix.EEXIST) {
			continue
		}
		return "", trashError(err)
	}
	return "", fmt.Errorf("%w: hay demasiados elementos con el mismo nombre", ErrWouldDeletePermanently)
}

// numberedName agrega un número antes de la extensión: "foto.2.jpg". Recorta los nombres
// largos, porque la ficha agrega su propia terminación y el límite son 255 bytes.
func numberedName(base string, number int) string {
	extension := filepath.Ext(base)
	stem := strings.TrimSuffix(base, extension)
	if stem == "" || len(extension) > 32 {
		stem, extension = base, ""
	}
	return stem + "." + strconv.Itoa(number) + extension
}

func writeNew(path, content string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.WriteString(content)
	if err := errors.Join(err, file.Close()); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

// renameNew mueve sin reemplazar nunca lo que ya esté en la papelera.
func renameNew(from, to string) error {
	err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
	if !errors.Is(err, unix.EINVAL) && !errors.Is(err, unix.ENOSYS) {
		return err
	}
	// Algunos formatos no tienen esa opción. La ficha ya reservó el nombre, así que basta
	// con comprobar que esté libre.
	if _, err := os.Lstat(to); !errors.Is(err, os.ErrNotExist) {
		return unix.EEXIST
	}
	return unix.Rename(from, to)
}

// escapePath codifica la ruta como en una URL, sin tocar las diagonales.
func escapePath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		parts[i] = strings.ReplaceAll(url.PathEscape(part), "+", "%2B")
	}
	return strings.Join(parts, "/")
}
