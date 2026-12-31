package rules

import (
	"os"
	"path/filepath"
	"strings"
)

var systemFolders = []string{
	"/Applications", "/Library", "/System", "/bin", "/cores", "/dev", "/etc", "/opt",
	"/private", "/sbin", "/tmp", "/usr", "/var",
}

// syncedAction es qué hacer para ganar espacio en una carpeta sincronizada.
var syncedAction = Text{"Para ganar espacio sin perderlo, en el Finder elige Eliminar descarga.", "To gain space without losing it, choose Remove Download in Finder."}

func envFor(home string) Env {
	library := filepath.Join(home, "Library")
	env := Env{
		SystemDrive:  "/",
		Home:         home,
		LocalAppData: filepath.Join(library, "Caches"),
		AppData:      filepath.Join(library, "Application Support"),
		TempDirs:     []string{"/private/tmp", "/private/var/tmp"},
		SyncRoots:    []string{filepath.Join(library, "Mobile Documents"), filepath.Join(library, "CloudStorage")},
	}
	// Los temporales del usuario viven en /private/var/folders/xx/yyyy/T.
	if temp := resolved(os.TempDir()); strings.HasPrefix(temp, "/private/var/folders/") && filepath.Base(temp) == "T" {
		env.TempDirs = append(env.TempDirs, temp)
	}
	// iCloud puede guardar también el Escritorio y Documentos, que siguen viéndose en su
	// lugar de siempre.
	icloud := filepath.Join(library, "Mobile Documents", "com~apple~CloudDocs")
	for _, name := range []string{"Desktop", "Documents"} {
		if _, err := os.Lstat(filepath.Join(icloud, name)); err == nil {
			env.SyncRoots = append(env.SyncRoots, filepath.Join(home, name))
		}
	}
	return env
}

// packages son carpetas que el Finder muestra como un solo archivo. Borrar algo de
// adentro rompe la app o la biblioteca completa.
var packages = []string{
	".app", ".photoslibrary", ".photolibrary", ".aplibrary", ".musiclibrary", ".tvlibrary",
	".imovielibrary", ".fcpbundle", ".logicx", ".band", ".sparsebundle", ".backupbundle",
	".framework", ".bundle", ".plugin", ".vmwarevm", ".pvm", ".utm", ".rtfd",
}

func isPackage(name string) bool {
	lower := strings.ToLower(name)
	for _, suffix := range packages {
		if len(lower) > len(suffix) && strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

// InsidePackage indica si path está dentro de una app o biblioteca. La propia app no
// cuenta.
func InsidePackage(path string) bool {
	for parent := filepath.Dir(filepath.Clean(path)); parent != "/" && parent != "."; parent = filepath.Dir(parent) {
		if isPackage(filepath.Base(parent)) {
			return true
		}
	}
	return false
}

func explainPackage(path string) (Advice, bool) {
	if !InsidePackage(path) {
		return Advice{}, false
	}
	return Advice{
		Level:  LevelKeep,
		Reason: Text{"Es parte de una app o de una biblioteca, como la de Fotos. Borrarlo la daña.", "It's part of an app or a library, like Photos. Deleting it damages it."},
		Action: Text{"Bórralo desde la app que lo usa.", "Delete it from the app that uses it."},
	}, true
}

// addSystemRules agrega lo que se sabe de las carpetas de macOS.
func (c *Catalog) addSystemRules() {
	c.addCommonRules()
	env := c.env
	if env.Home == "" {
		return
	}
	programs := Advice{
		Level:  LevelKeep,
		Reason: Text{"Programas instalados. Borrar aquí los rompe.", "Installed programs. Deleting here breaks them."},
		Action: Text{"Desinstálalos desde el Finder.", "Uninstall them from Finder."},
	}
	c.add("/Applications", "", true, programs)
	c.add(env.Home, "Applications", true, programs)
	c.add("/private/var/vm", "", true, Advice{
		Level:  LevelKeep,
		Reason: Text{"Memoria virtual: macOS la usa cuando se llena la RAM.", "Virtual memory: macOS uses it when RAM fills up."},
	})
	c.add(env.Home, ".Trash", true, reviewTrash)

	c.addContents(env.Home, "Library", reviewAppData)
	for _, name := range []string{"Keychains", "Accounts", "Passwords"} {
		c.add(env.Home, "Library/"+name, true, keepKeys)
	}
	for _, name := range []string{"Mail", "Messages", "Photos", "Calendars", "Safari", "Biome", "Group Containers/group.com.apple.notes"} {
		c.add(env.Home, "Library/"+name, true, Advice{
			Level:  LevelKeep,
			Reason: Text{"Tus correos, mensajes, notas o datos de una app de Apple.", "Your mail, messages, notes or an Apple app's data."},
			Action: Text{"Bórralos desde la app.", "Delete them from the app."},
		})
	}
	synced := Advice{Level: LevelReview, Synced: true, Reason: SyncedWarning(), Action: syncedAction}
	c.addContents(env.Home, "Library/Mobile Documents", synced)
	c.addContents(env.Home, "Library/CloudStorage", synced)
	c.add(env.Home, "Library/Application Support/MobileSync/Backup", true, Advice{
		Level:  LevelReview,
		Manual: true,
		Reason: Text{"Respaldos de tu iPhone o iPad. Puede ser la única copia.", "Backups of your iPhone or iPad. It may be the only copy."},
		Action: Text{"Bórralos en el Finder: elige tu iPhone y luego Gestionar copias de seguridad.", "Delete them in Finder: choose your iPhone, then Manage Backups."},
	})
	c.add(env.Home, "Library/Containers/com.docker.docker", true, Advice{
		Level:  LevelReview,
		Manual: true,
		Reason: Text{"Disco de Docker: imágenes, contenedores y volúmenes. Los volúmenes pueden tener datos que no se recuperan.", "Docker's disk: images, containers and volumes. Volumes may hold data you can't recover."},
		Action: Text{"Limpia con docker system prune, que no toca volúmenes.", "Clean with docker system prune, which leaves volumes alone."},
	})
	c.add(env.Home, "Library/Developer/CoreSimulator", true, Advice{
		Level:  LevelReview,
		Manual: true,
		Reason: Text{"Simuladores de iPhone y iPad de Xcode, con sus apps y datos.", "Xcode's iPhone and iPad simulators, with their apps and data."},
		Action: Text{"Quita los que ya no sirven con xcrun simctl delete unavailable.", "Remove the outdated ones with xcrun simctl delete unavailable."},
	})
	// Los volúmenes de otros discos tienen su propia papelera e índices.
	for _, drive := range env.Drives {
		if drive == "/" {
			continue
		}
		c.add(drive, ".Trashes", true, reviewTrash)
		for _, name := range []string{".Spotlight-V100", ".fseventsd", ".DocumentRevisions-V100", ".TemporaryItems"} {
			c.add(drive, name, true, keepSystem)
		}
	}
}

// IsPackageName indica si una carpeta es una app o biblioteca, por su nombre.
func IsPackageName(name string) bool { return isPackage(name) }

var extensions = map[string]Advice{
	".iso": diskImage, ".img": diskImage, ".ipsw": diskImage,
	".dmg": installer, ".pkg": installer,
	".vhdx": virtualDisk, ".vmdk": virtualDisk, ".vdi": virtualDisk, ".qcow2": virtualDisk,
	".sparseimage": virtualDisk,
}
