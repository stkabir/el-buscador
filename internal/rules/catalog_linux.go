package rules

import (
	"os"
	"path/filepath"
	"strings"
)

var systemFolders = []string{
	"/bin", "/boot", "/dev", "/efi", "/etc", "/lib", "/lib32", "/lib64", "/libx32",
	"/lost+found", "/nix", "/opt", "/proc", "/root", "/run", "/sbin", "/snap",
	"/swap.img", "/swapfile", "/sys", "/usr", "/var",
}

// syncedAction es qué hacer para ganar espacio en una carpeta sincronizada.
var syncedAction = Text{"Para ganar espacio sin perderlo, revisa si su programa permite dejarlo solo en la nube.", "To gain space without losing it, check whether its app can keep it only in the cloud."}

func envFor(home string) Env {
	env := Env{
		SystemDrive:  "/",
		Home:         home,
		LocalAppData: xdgDir("XDG_CACHE_HOME", filepath.Join(home, ".cache")),
		AppData:      xdgDir("XDG_CONFIG_HOME", filepath.Join(home, ".config")),
		TempDirs:     []string{"/tmp", "/var/tmp"},
	}
	// Los nombres de estas carpetas dependen del idioma del sistema.
	if data, err := os.ReadFile(filepath.Join(env.AppData, "user-dirs.dirs")); err == nil {
		env.Personal = parseUserDirs(string(data), home)
	}
	return env
}

func xdgDir(name, fallback string) string {
	// La especificación pide ignorar las rutas relativas.
	if dir := os.Getenv(name); filepath.IsAbs(dir) {
		return resolved(dir)
	}
	return fallback
}

// parseUserDirs lee líneas como XDG_DOCUMENTS_DIR="$HOME/Documentos".
func parseUserDirs(text, home string) []string {
	var dirs []string
	for line := range strings.Lines(text) {
		name, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || !strings.HasPrefix(name, "XDG_") {
			continue
		}
		value = strings.Trim(value, `"`)
		if rest, inHome := strings.CutPrefix(value, "$HOME"); inHome {
			value = home + rest
		}
		// Una carpeta desactivada apunta a la del usuario, que ya está protegida.
		if value = filepath.Clean(value); filepath.IsAbs(value) && value != home {
			dirs = append(dirs, value)
		}
	}
	return dirs
}

func explainPackage(string) (Advice, bool) { return Advice{}, false }

// InsidePackage solo aplica en Mac.
func InsidePackage(string) bool { return false }

// addSystemRules agrega lo que se sabe de las carpetas de Linux.
func (c *Catalog) addSystemRules() {
	c.addCommonRules()
	env := c.env
	if env.Home == "" {
		return
	}
	for _, swap := range []string{"/swapfile", "/swap.img"} {
		c.add(swap, "", false, Advice{
			Level:  LevelKeep,
			Reason: Text{"Memoria virtual: el sistema la usa cuando se llena la RAM.", "Virtual memory: the system uses it when RAM fills up."},
		})
	}
	c.add("/var/lib/docker", "", true, Advice{
		Level:  LevelReview,
		Manual: true,
		Reason: Text{"Datos de Docker: imágenes, contenedores y volúmenes. Los volúmenes pueden tener datos que no se recuperan.", "Docker data: images, containers and volumes. Volumes may hold data you can't recover."},
		Action: Text{"Limpia con docker system prune, que no toca volúmenes.", "Clean with docker system prune, which leaves volumes alone."},
	})
	c.add("/var/cache/apt", "", true, Advice{
		Level:  LevelReview,
		Manual: true,
		Reason: Text{"Paquetes que ya se instalaron.", "Packages that were already installed."},
		Action: Text{"Límpialos con sudo apt clean.", "Clean them with sudo apt clean."},
	})
	c.add("/var/log/journal", "", true, Advice{
		Level:  LevelReview,
		Manual: true,
		Reason: Text{"Registros del sistema.", "System logs."},
		Action: Text{"Redúcelos con sudo journalctl --vacuum-size=200M.", "Shrink them with sudo journalctl --vacuum-size=200M."},
	})

	c.addContents(env.Home, ".local/share", reviewAppData)
	c.addContents(env.Home, ".local/state", reviewAppData)
	c.addContents(env.Home, ".var/app", reviewAppData)
	c.addContents(env.Home, "snap", reviewAppData)
	c.add(env.Home, ".local/share/Trash", true, reviewTrash)
	c.add(env.Home, ".local/share/keyrings", true, keepKeys)
	c.add(env.Home, ".pki", true, keepKeys)
	c.add(env.Home, ".local/share/flatpak", true, Advice{
		Level:  LevelKeep,
		Reason: Text{"Programas instalados con Flatpak. Borrar aquí los rompe.", "Programs installed with Flatpak. Deleting here breaks them."},
		Action: Text{"Quita los que no uses con flatpak uninstall --unused.", "Remove the unused ones with flatpak uninstall --unused."},
	})
	for _, engine := range []string{".local/share/docker", ".local/share/containers"} {
		c.add(env.Home, engine, true, Advice{
			Level:  LevelReview,
			Manual: true,
			Reason: Text{"Datos de contenedores: imágenes y volúmenes. Los volúmenes pueden tener datos que no se recuperan.", "Container data: images and volumes. Volumes may hold data you can't recover."},
			Action: Text{"Límpialos con docker system prune o podman system prune.", "Clean them with docker system prune or podman system prune."},
		})
	}
	for _, profile := range []string{".mozilla", ".thunderbird"} {
		c.add(env.Home, profile, true, Advice{
			Level:  LevelKeep,
			Reason: Text{"Tu perfil del navegador o del correo: sesiones, contraseñas y mensajes.", "Your browser or mail profile: sessions, passwords and messages."},
		})
	}
}

var extensions = map[string]Advice{
	".iso": diskImage, ".img": diskImage,
	".deb": installer, ".rpm": installer,
	".vhdx": virtualDisk, ".vmdk": virtualDisk, ".vdi": virtualDisk, ".qcow2": virtualDisk,
}
