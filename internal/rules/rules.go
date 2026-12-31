// Package rules explica en lenguaje simple qué es un archivo o carpeta y si se
// puede borrar. Lo que no tiene regla queda sin clasificar: nunca es "seguro" por
// omisión.
package rules

import (
	"path/filepath"
	"strings"

	"el-buscador/internal/paths"
)

// Level es el color del semáforo.
type Level string

const (
	LevelSafe   Level = "safe"
	LevelReview Level = "review"
	LevelKeep   Level = "keep"
)

// Text es un texto de interfaz en cada idioma.
type Text struct {
	ES string `json:"es"`
	EN string `json:"en"`
}

// Join une dos textos con un espacio.
func (t Text) Join(other Text) Text {
	return Text{ES: t.ES + " " + other.ES, EN: t.EN + " " + other.EN}
}

// Advice es la recomendación para un elemento. Action puede estar vacío. Manual
// indica que no se quita borrándolo, sino como dice Action, así que la limpieza no
// lo ofrece.
type Advice struct {
	Level  Level `json:"level"`
	Reason Text  `json:"reason"`
	Action Text  `json:"action"`
	Manual bool  `json:"manual"`
	// Synced indica que se sincroniza: borrarlo llega a la nube, y se puede liberar
	// sin borrar.
	Synced bool `json:"synced"`
}

// Env son las carpetas del sistema contra las que se comparan las rutas.
type Env struct {
	SystemDrive  string
	Windir       string
	ProgramData  string
	ProgramFiles []string
	Home         string
	LocalAppData string
	AppData      string
	// SyncRoots son carpetas sincronizadas que el sistema declara, como OneDrive, que
	// pueden estar en cualquier disco.
	SyncRoots []string

	// Lo que sigue solo se usa en Mac y Linux. Drives son las raíces de los discos,
	// TempDirs las carpetas de temporales y Personal las del usuario, como Documentos,
	// que en Linux cambian de nombre con el idioma.
	Drives   []string
	TempDirs []string
	Personal []string
}

type pathRule struct {
	advice Advice
	// inherit aplica la regla también a todo lo que hay dentro de la ruta.
	inherit bool
	// self reemplaza a advice en la propia carpeta, cuando solo lo de adentro se puede
	// borrar.
	self *Advice
}

// Catalog resuelve recomendaciones para las rutas de un sistema.
type Catalog struct {
	env   Env
	paths map[string]pathRule
}

// New crea el catálogo. Las variables vacías de env simplemente no generan regla.
func New(env Env) *Catalog {
	c := &Catalog{env: env, paths: make(map[string]pathRule)}
	c.addSystemRules()
	return c
}

func (c *Catalog) add(base, rel string, inherit bool, advice Advice) {
	if base == "" {
		return
	}
	c.paths[normalize(joinBase(base, rel))] = pathRule{advice: advice, inherit: inherit}
}

// Env devuelve las carpetas con las que se creó el catálogo.
func (c *Catalog) Env() Env { return c.env }

// IsSyncFolderName reconoce el nombre de una carpeta sincronizada, en minúsculas.
func IsSyncFolderName(name string) bool {
	switch name {
	case "iclouddrive", "icloudphotos", "dropbox", "google drive":
		return true
	}
	return strings.HasPrefix(name, "onedrive") || extraSyncName(name)
}

// SyncedWarning explica qué pasa al borrar en una carpeta sincronizada.
func SyncedWarning() Text {
	return Text{
		"Esta carpeta se sincroniza: borrar aquí también borra de la nube y de tus otros dispositivos.",
		"This folder syncs: deleting here also deletes from the cloud and your other devices.",
	}
}

// Explain devuelve la recomendación para una ruta. El segundo valor es false si
// no hay regla.
func (c *Catalog) Explain(path string, isDir bool) (Advice, bool) {
	if advice, ok := explainPackage(path); ok {
		return advice, true
	}
	norm := normalize(path)
	for current := norm; ; {
		if rule, ok := c.paths[current]; ok && (rule.inherit || current == norm) {
			if rule.self != nil && current == norm {
				return *rule.self, true
			}
			// Un disco virtual en AppData sigue siendo un disco virtual: su regla es
			// más específica que la de la carpeta, salvo que esta prohíba tocarlo.
			if ext, ok := extensions[strings.ToLower(filepath.Ext(path))]; ok && !isDir && ext.Manual && rule.advice.Level != LevelKeep {
				return ext, true
			}
			return rule.advice, true
		}
		parent := filepath.Dir(current)
		if parent == current || c.isBoundary(current) {
			break
		}
		current = parent
	}

	if c.IsSynced(path) {
		return Advice{
			Level:  LevelReview,
			Synced: true,
			Reason: SyncedWarning(),
			Action: syncedAction,
		}, true
	}

	if !isDir {
		advice, ok := extensions[strings.ToLower(filepath.Ext(path))]
		return advice, ok
	}
	return Advice{}, false
}

func normalize(path string) string {
	return paths.Key(filepath.Clean(path))
}
