package devtrash

import (
	"path/filepath"
	"slices"
	"strings"

	"el-buscador/internal/rules"
)

func gitProgram() string { return "git" }

// skippedDirs tiene programas instalados y sus datos. Sus node_modules parecen de un
// proyecto, pero borrarlos rompe esas apps.
var skippedDirs = []string{"etc", "opt", "proc", "snap", "sys", "usr", "lost+found", "site-packages"}

// isSkippedDir salta también todo lo oculto: ahí las apps guardan lo suyo.
func isSkippedDir(name string) bool {
	return strings.HasPrefix(name, ".") || slices.Contains(skippedDirs, name)
}

func toolCaches(env rules.Env) []cacheRule {
	return []cacheRule{
		{env.Home, `.local/share/pnpm/store`, "pnpm", rules.Text{ES: "Almacén global de pnpm.", EN: "Global pnpm store."}, "pnpm store prune"},
		{env.Home, `.npm/_cacache`, "npm", rules.Text{ES: "Caché de npm.", EN: "npm cache."}, "npm cache clean --force"},
		{env.LocalAppData, `yarn`, "Yarn", rules.Text{ES: "Caché de Yarn.", EN: "Yarn cache."}, "yarn cache clean"},
		{env.LocalAppData, `composer`, "Composer", rules.Text{ES: "Caché de Composer.", EN: "Composer cache."}, "composer clear-cache"},
		{env.LocalAppData, `go-build`, "Go build", rules.Text{ES: "Caché de compilación de Go.", EN: "Go build cache."}, "go clean -cache"},
		{env.Home, `go/pkg/mod`, "Go modules", rules.Text{ES: "Módulos descargados de Go.", EN: "Downloaded Go modules."}, "go clean -modcache"},
		{env.LocalAppData, `pip`, "pip", rules.Text{ES: "Caché de pip.", EN: "pip cache."}, "pip cache purge"},
		{env.Home, `.cargo/registry`, "Cargo", rules.Text{ES: "Paquetes descargados de Cargo.", EN: "Downloaded Cargo packages."}, ""},
		{env.Home, `.gradle/caches`, "Gradle", rules.Text{ES: "Caché de Gradle.", EN: "Gradle cache."}, ""},
		{env.Home, `.m2/repository`, "Maven", rules.Text{ES: "Paquetes descargados de Maven.", EN: "Downloaded Maven packages."}, ""},
	}
}

func dockerFolder(env rules.Env) string {
	if env.Home == "" {
		return ""
	}
	// Con Docker sin root. El normal vive en /var/lib/docker y solo lo lee el sistema.
	return filepath.Join(env.Home, ".local/share/docker")
}
