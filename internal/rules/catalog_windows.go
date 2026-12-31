package rules

import (
	"os"
	"path/filepath"
	"strings"
)

// EnvFromOS lee las carpetas del sistema actual.
func EnvFromOS() Env {
	return Env{
		SystemDrive:  os.Getenv("SystemDrive"),
		Windir:       os.Getenv("WINDIR"),
		ProgramData:  os.Getenv("ProgramData"),
		ProgramFiles: []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")},
		Home:         os.Getenv("USERPROFILE"),
		LocalAppData: os.Getenv("LOCALAPPDATA"),
		AppData:      os.Getenv("APPDATA"),
		SyncRoots:    []string{os.Getenv("OneDrive"), os.Getenv("OneDriveConsumer"), os.Getenv("OneDriveCommercial")},
	}
}

// syncedAction es qué hacer para ganar espacio en una carpeta sincronizada.
var syncedAction = Text{"Para ganar espacio sin perderlo, usa Liberar espacio.", "To gain space without losing it, use Free up space."}

func extraSyncName(string) bool { return false }

// explainPackage solo aplica en Mac.
func explainPackage(string) (Advice, bool) { return Advice{}, false }

// IsSystemPath solo aplica en Mac y Linux: en Windows el análisis de basura dev ya salta
// esas carpetas por su nombre.
func (c *Catalog) IsSystemPath(string) bool { return false }

func (c *Catalog) isBoundary(string) bool { return false }

func joinBase(base, rel string) string {
	// filepath.Join convierte "C:" + "x" en la ruta relativa "C:x".
	if strings.HasSuffix(base, ":") {
		base += `\`
	}
	return filepath.Join(base, rel)
}

// addSystemRules agrega lo que se sabe de las carpetas de Windows.
func (c *Catalog) addSystemRules() {
	env := c.env
	drive := env.SystemDrive

	c.add(drive, `pagefile.sys`, false, Advice{
		Level:  LevelKeep,
		Reason: Text{"Memoria virtual: Windows la usa cuando se llena la RAM.", "Virtual memory: Windows uses it when RAM fills up."},
		Action: Text{"No la borres. Si necesitas espacio, reduce su tamaño en la configuración de memoria virtual.", "Don't delete it. If you need space, reduce its size in the virtual memory settings."},
	})
	c.add(drive, `swapfile.sys`, false, Advice{
		Level:  LevelKeep,
		Reason: Text{"Memoria virtual para apps de la Tienda. Windows la gestiona.", "Virtual memory for Store apps. Windows manages it."},
	})
	c.add(drive, `hiberfil.sys`, false, Advice{
		Level:  LevelReview,
		Manual: true,
		Reason: Text{"Guarda tu sesión para hibernar y para el inicio rápido.", "Stores your session for hibernation and fast startup."},
		Action: Text{"No la borres a mano. Se quita con powercfg /h off como administrador, y pierdes hibernación e inicio rápido.", "Don't delete it by hand. Remove it with powercfg /h off as administrator, and you lose hibernation and fast startup."},
	})
	c.add(drive, `System Volume Information`, true, Advice{
		Level:  LevelKeep,
		Reason: Text{"Puntos de restauración e índices de Windows.", "Windows restore points and indexes."},
	})
	c.add(drive, `Recovery`, true, Advice{
		Level:  LevelKeep,
		Reason: Text{"Herramientas para reparar Windows si deja de arrancar.", "Tools to repair Windows if it stops booting."},
	})
	c.add(drive, `$Recycle.Bin`, true, Advice{
		Level:  LevelReview,
		Manual: true,
		Reason: Text{"Tu papelera: son archivos que ya borraste.", "Your Recycle Bin: files you already deleted."},
		Action: Text{"Revisa que no necesites nada y vacíala desde el escritorio.", "Check you don't need anything, then empty it from the desktop."},
	})
	c.add(drive, `Windows.old`, true, Advice{
		Level:  LevelReview,
		Manual: true,
		Reason: Text{"Tu versión anterior de Windows. Sirve para regresar a ella.", "Your previous Windows version. It lets you roll back."},
		Action: Text{"Quítala con Configuración > Almacenamiento > Archivos temporales.", "Remove it from Settings > Storage > Temporary files."},
	})

	windows := Advice{
		Level:  LevelKeep,
		Reason: Text{"Archivos de Windows. Borrarlos puede impedir que arranque.", "Windows files. Deleting them can stop it from booting."},
	}
	c.add(env.Windir, ``, true, windows)
	temp := Advice{
		Level:  LevelSafe,
		Reason: Text{"Archivos temporales que las apps vuelven a crear.", "Temporary files that apps create again."},
		Action: Text{"Lo que esté en uso no se podrá borrar, y eso es normal.", "Anything in use can't be deleted, and that's normal."},
	}
	c.add(env.Windir, `Temp`, true, temp)
	c.add(env.LocalAppData, `Temp`, true, temp)
	c.add(env.Windir, `SoftwareDistribution\Download`, true, Advice{
		Level:  LevelReview,
		Manual: true,
		Reason: Text{"Descargas de Windows Update.", "Windows Update downloads."},
		Action: Text{"Límpialas con Configuración > Almacenamiento > Archivos temporales.", "Clean them from Settings > Storage > Temporary files."},
	})

	programs := Advice{
		Level:  LevelKeep,
		Reason: Text{"Programas instalados. Borrar aquí los rompe.", "Installed programs. Deleting here breaks them."},
		Action: Text{"Desinstálalos desde Configuración > Aplicaciones.", "Uninstall them from Settings > Apps."},
	}
	for _, dir := range env.ProgramFiles {
		c.add(dir, ``, true, programs)
	}
	c.add(env.ProgramData, ``, true, Advice{
		Level:  LevelReview,
		Reason: Text{"Datos compartidos de tus programas. Borrarlos puede romperlos.", "Shared program data. Deleting it can break them."},
	})
	c.add(env.Home, `AppData`, true, Advice{
		Level:  LevelReview,
		Reason: Text{"Datos y ajustes de tus apps. Borrarlos puede hacerte perder sesiones o configuración.", "App data and settings. Deleting them can lose sessions or configuration."},
	})
	c.add(env.LocalAppData, `Docker`, true, Advice{
		Level:  LevelReview,
		Manual: true,
		Reason: Text{"Disco de Docker: imágenes, contenedores y volúmenes. Los volúmenes pueden tener datos que no se recuperan.", "Docker's disk: images, containers and volumes. Volumes may hold data you can't recover."},
		Action: Text{"Limpia con docker system prune, que no toca volúmenes. El disco virtual puede no encogerse solo.", "Clean with docker system prune, which leaves volumes alone. The virtual disk may not shrink on its own."},
	})
}

// IsSynced indica si la ruta está dentro de una carpeta sincronizada con la nube. La
// busca en lo que Windows declara, en el perfil y en la raíz de cada disco, porque es
// donde estos programas se instalan.
func (c *Catalog) IsSynced(path string) bool {
	norm := normalize(path)
	for _, root := range c.env.SyncRoots {
		if root != "" && (norm == normalize(root) || strings.HasPrefix(norm, normalize(root)+`\`)) {
			return true
		}
	}
	if c.env.Home != "" {
		home := normalize(c.env.Home) + `\`
		if strings.HasPrefix(norm, home) {
			first, _, _ := strings.Cut(norm[len(home):], `\`)
			return IsSyncFolderName(first)
		}
	}
	volume := filepath.VolumeName(norm)
	if volume == "" || len(norm) <= len(volume)+1 {
		return false
	}
	first, _, _ := strings.Cut(norm[len(volume)+1:], `\`)
	return IsSyncFolderName(first)
}

var extensions = map[string]Advice{
	".iso": {
		Level:  LevelReview,
		Reason: Text{"Imagen de disco. Suele poder descargarse otra vez.", "Disk image. It can usually be downloaded again."},
		Action: Text{"Confirma que tienes de dónde volver a bajarla.", "Confirm you can download it again."},
	},
	".vhdx": {
		Level:  LevelReview,
		Manual: true,
		Reason: Text{"Disco virtual. Borrarlo destruye lo que hay dentro de esa máquina.", "Virtual disk. Deleting it destroys what's inside that machine."},
		Action: Text{"Elimínalo desde la app que lo creó.", "Remove it from the app that created it."},
	},
	".vmdk": {
		Level:  LevelReview,
		Manual: true,
		Reason: Text{"Disco virtual. Borrarlo destruye lo que hay dentro de esa máquina.", "Virtual disk. Deleting it destroys what's inside that machine."},
		Action: Text{"Elimínalo desde la app que lo creó.", "Remove it from the app that created it."},
	},
	".dmp": {
		Level:  LevelSafe,
		Reason: Text{"Volcado de un error de una app. Solo sirve para diagnosticar.", "Crash dump from an app. It's only useful for diagnostics."},
	},
}
