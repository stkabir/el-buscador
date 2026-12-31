// Package paths compara y une rutas según las reglas de cada sistema. En Linux "A" y
// "a" son archivos distintos; en Windows y Mac son el mismo.
package paths

import (
	"os"
	"path/filepath"
	"strings"
)

// Separator es la diagonal del sistema, como texto.
const Separator = string(os.PathSeparator)

const appFolder = "el-buscador"

// Key devuelve la forma de una ruta que sirve como llave: dos rutas con la misma llave
// son el mismo archivo.
func Key(path string) string {
	if foldsCase {
		return strings.ToLower(path)
	}
	return path
}

// Same indica si dos rutas, o dos nombres, son el mismo.
func Same(a, b string) bool {
	if foldsCase {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// Join une una carpeta con lo que tiene dentro. La raíz ya termina en diagonal, así que
// no la duplica. No limpia la ruta: usa los nombres tal como están en el disco.
func Join(folder, name string) string {
	if strings.HasSuffix(folder, Separator) {
		return folder + name
	}
	return folder + Separator + name
}

// Inside indica si path está dentro de folder. La propia carpeta no cuenta.
func Inside(path, folder string) bool {
	prefix := strings.TrimSuffix(Key(folder), Separator) + Separator
	key := Key(path)
	return len(key) > len(prefix) && strings.HasPrefix(key, prefix)
}

// AppData crea y devuelve la carpeta donde la app guarda lo suyo. El segundo valor es
// false si no se pudo crear.
func AppData(sub ...string) (string, bool) {
	dir := filepath.Join(append([]string{dataRoot(), appFolder}, sub...)...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", false
	}
	return dir, true
}
