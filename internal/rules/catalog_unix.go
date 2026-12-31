//go:build darwin || linux

package rules

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"el-buscador/internal/disk"
	"el-buscador/internal/paths"
)

// EnvFromOS lee las carpetas del sistema actual.
func EnvFromOS() Env {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		// Sin saber cuál es la carpeta del usuario, la limpieza bloquea todo.
		return Env{}
	}
	env := envFor(resolved(home))
	drives, err := disk.Fixed()
	if err != nil {
		return Env{}
	}
	for _, usage := range drives {
		env.Drives = append(env.Drives, usage.Drive)
	}
	return env
}

// resolved quita los enlaces: el escaneo trae rutas reales, y en algunos Linux /home es
// un enlace a /var/home.
func resolved(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return filepath.Clean(path)
}

func joinBase(base, rel string) string { return filepath.Join(base, rel) }

// extraSyncName reconoce otros servicios, en minúsculas.
func extraSyncName(name string) bool {
	switch name {
	case "google drive", "googledrive", "nextcloud", "owncloud", "pclouddrive", "pcloud drive", "mega", "megasync", "insync", "box", "box sync", "seafile":
		return true
	}
	return strings.HasPrefix(name, "dropbox (")
}

// isBoundary detiene la búsqueda de reglas en la carpeta del usuario: puede vivir dentro
// de una carpeta del sistema, y sus reglas no aplican a los archivos del usuario.
func (c *Catalog) isBoundary(norm string) bool {
	return c.env.Home != "" && norm == normalize(c.env.Home)
}

// addContents agrega una regla para lo que hay dentro de una carpeta que en sí misma no
// se borra.
func (c *Catalog) addContents(base, rel string, advice Advice) {
	if base == "" {
		return
	}
	self := advice
	self.Level, self.Manual = LevelReview, true
	self.Action = Text{"Ábrela y elige qué borrar de adentro: la carpeta se queda.", "Open it and choose what to delete inside: the folder itself stays."}
	c.paths[normalize(joinBase(base, rel))] = pathRule{advice: advice, inherit: true, self: &self}
}

// SystemFolders son las carpetas del sistema: nada de lo que hay dentro se toca, salvo
// lo que esté en una carpeta de temporales.
func SystemFolders() []string { return slices.Clone(systemFolders) }

// InSystemFolder indica si path es del sistema en cualquiera de los discos: un disco
// puede tener otro sistema instalado.
func InSystemFolder(env Env, path string) bool {
	if env.Home != "" && (paths.Same(path, env.Home) || paths.Inside(path, env.Home)) {
		return false
	}
	for _, folder := range env.TempDirs {
		if paths.Inside(path, folder) {
			return false
		}
	}
	for _, drive := range append([]string{"/"}, env.Drives...) {
		for _, folder := range systemFolders {
			full := filepath.Join(drive, folder)
			if paths.Same(path, full) || paths.Inside(path, full) {
				return true
			}
		}
	}
	return false
}

// IsSystemPath indica si path es del sistema. Los node_modules que hay ahí son de
// programas instalados, no de proyectos.
func (c *Catalog) IsSystemPath(path string) bool { return InSystemFolder(c.env, path) }

var keepSystem = Advice{
	Level:  LevelKeep,
	Reason: Text{"Archivos del sistema o de programas instalados. Borrarlos puede impedir que arranque.", "System files or installed programs. Deleting them can stop it from booting."},
}

// Fuera de Windows el sistema deja borrar un archivo aunque una app lo esté usando, así
// que los temporales nunca son Seguro.
var reviewTemp = Advice{
	Level:  LevelReview,
	Reason: Text{"Archivos temporales. Una app abierta puede estar usándolos.", "Temporary files. An open app may be using them."},
	Action: Text{"Cierra tus apps antes de borrarlos, o reinicia: muchos se limpian solos.", "Close your apps before deleting them, or restart: many clean themselves up."},
}

var reviewAppData = Advice{
	Level:  LevelReview,
	Reason: Text{"Datos y ajustes de tus apps. Borrarlos puede hacerte perder sesiones o configuración.", "App data and settings. Deleting them can lose sessions or configuration."},
}

var reviewCache = Advice{
	Level:  LevelReview,
	Reason: Text{"Cachés de tus apps. Casi todas se vuelven a crear solas.", "App caches. Most rebuild themselves."},
	Action: Text{"Cierra la app antes de borrar la suya.", "Close the app before deleting its cache."},
}

var reviewTrash = Advice{
	Level:  LevelReview,
	Manual: true,
	Reason: Text{"Tu papelera: son archivos que ya borraste.", "Your trash: files you already deleted."},
	Action: Text{"Revisa que no necesites nada y vacíala desde tu escritorio.", "Check you don't need anything, then empty it from your desktop."},
}

var keepKeys = Advice{
	Level:  LevelKeep,
	Reason: Text{"Llaves y contraseñas. Borrarlas te deja sin acceso a tus cuentas o servidores.", "Keys and passwords. Deleting them locks you out of your accounts or servers."},
}

// addCommonRules agrega lo que es igual en Mac y Linux.
func (c *Catalog) addCommonRules() {
	env := c.env
	if env.Home == "" {
		return
	}
	for _, drive := range append([]string{"/"}, env.Drives...) {
		for _, folder := range systemFolders {
			c.add(drive, folder, true, keepSystem)
		}
	}
	for _, folder := range env.TempDirs {
		c.addContents(folder, "", reviewTemp)
	}
	c.addContents(env.AppData, "", reviewAppData)
	c.addContents(env.LocalAppData, "", reviewCache)
	c.add(env.Home, ".ssh", true, keepKeys)
	c.add(env.Home, ".gnupg", true, keepKeys)
}

// IsSynced indica si la ruta está dentro de una carpeta sincronizada con la nube. La
// busca en lo que se conoce del sistema, en la carpeta del usuario y en la raíz de cada
// disco, porque es donde estos programas se instalan.
func (c *Catalog) IsSynced(path string) bool {
	clean := filepath.Clean(path)
	for _, root := range c.env.SyncRoots {
		if root != "" && (paths.Same(clean, root) || paths.Inside(clean, root)) {
			return true
		}
	}
	for _, base := range append([]string{c.env.Home}, c.env.Drives...) {
		if base == "" || !paths.Inside(clean, base) {
			continue
		}
		first, _, _ := strings.Cut(strings.TrimPrefix(clean[len(base):], "/"), "/")
		if IsSyncFolderName(strings.ToLower(first)) {
			return true
		}
	}
	return false
}

var virtualDisk = Advice{
	Level:  LevelReview,
	Manual: true,
	Reason: Text{"Disco virtual. Borrarlo destruye lo que hay dentro de esa máquina.", "Virtual disk. Deleting it destroys what's inside that machine."},
	Action: Text{"Elimínalo desde la app que lo creó.", "Remove it from the app that created it."},
}

var installer = Advice{
	Level:  LevelReview,
	Reason: Text{"Instalador. Suele poder descargarse otra vez.", "Installer. It can usually be downloaded again."},
	Action: Text{"Confirma que tienes de dónde volver a bajarlo.", "Confirm you can download it again."},
}

var diskImage = Advice{
	Level:  LevelReview,
	Reason: Text{"Imagen de disco. Suele poder descargarse otra vez.", "Disk image. It can usually be downloaded again."},
	Action: Text{"Confirma que tienes de dónde volver a bajarla.", "Confirm you can download it again."},
}
