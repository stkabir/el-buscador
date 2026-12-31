package devtrash

import (
	"path/filepath"
	"slices"
	"strings"

	"el-buscador/internal/rules"
)

// skippedDirs tiene programas instalados y extensiones. Sus node_modules parecen
// de un proyecto, pero borrarlos rompe esas apps.
var skippedDirs = []string{"appdata", "windows", "program files", "program files (x86)", "programdata"}

func isSkippedDir(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") ||
		slices.Contains(skippedDirs, strings.ToLower(name))
}

func toolCaches(env rules.Env) []cacheRule {
	return []cacheRule{
		{env.LocalAppData, `pnpm\store`, "pnpm", rules.Text{ES: "Almacén global de pnpm.", EN: "Global pnpm store."}, "pnpm store prune"},
		{env.LocalAppData, `npm-cache`, "npm", rules.Text{ES: "Caché de npm.", EN: "npm cache."}, "npm cache clean --force"},
		{env.LocalAppData, `Yarn\Cache`, "Yarn", rules.Text{ES: "Caché de Yarn.", EN: "Yarn cache."}, "yarn cache clean"},
		{env.LocalAppData, `Composer`, "Composer", rules.Text{ES: "Caché de Composer.", EN: "Composer cache."}, "composer clear-cache"},
		{env.LocalAppData, `go-build`, "Go build", rules.Text{ES: "Caché de compilación de Go.", EN: "Go build cache."}, "go clean -cache"},
		{env.Home, `go\pkg\mod`, "Go modules", rules.Text{ES: "Módulos descargados de Go.", EN: "Downloaded Go modules."}, "go clean -modcache"},
		{env.LocalAppData, `pip\Cache`, "pip", rules.Text{ES: "Caché de pip.", EN: "pip cache."}, "pip cache purge"},
		{env.Home, `.cargo\registry`, "Cargo", rules.Text{ES: "Paquetes descargados de Cargo.", EN: "Downloaded Cargo packages."}, ""},
		{env.Home, `.gradle\caches`, "Gradle", rules.Text{ES: "Caché de Gradle.", EN: "Gradle cache."}, ""},
		{env.Home, `.m2\repository`, "Maven", rules.Text{ES: "Paquetes descargados de Maven.", EN: "Downloaded Maven packages."}, ""},
	}
}

func dockerFolder(env rules.Env) string {
	if env.LocalAppData == "" {
		return ""
	}
	return filepath.Join(env.LocalAppData, "Docker")
}
