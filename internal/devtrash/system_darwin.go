package devtrash

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"el-buscador/internal/rules"
)

// gitProgram evita /usr/bin/git cuando faltan las herramientas de Apple: ese programa
// solo abre una ventana para instalarlas. Sin git, el estado queda como desconocido.
var gitProgram = sync.OnceValue(func() string {
	path, err := exec.LookPath("git")
	if err != nil {
		return "git"
	}
	if path == "/usr/bin/git" && exec.Command("/usr/bin/xcode-select", "-p").Run() != nil {
		return "/var/empty/git"
	}
	return path
})

// skippedDirs tiene programas instalados y sus datos. Sus node_modules parecen de un
// proyecto, pero borrarlos rompe esas apps.
var skippedDirs = []string{"Applications", "Library", "System", "usr", "opt", "site-packages"}

// isSkippedDir salta también todo lo oculto, y las apps y bibliotecas: por dentro son
// carpetas, pero se usan como un solo archivo.
func isSkippedDir(name string) bool {
	return strings.HasPrefix(name, ".") || slices.Contains(skippedDirs, name) || rules.IsPackageName(name)
}

func toolCaches(env rules.Env) []cacheRule {
	return []cacheRule{
		{env.Home, `Library/pnpm/store`, "pnpm", rules.Text{ES: "Almacén global de pnpm.", EN: "Global pnpm store."}, "pnpm store prune"},
		{env.Home, `.npm/_cacache`, "npm", rules.Text{ES: "Caché de npm.", EN: "npm cache."}, "npm cache clean --force"},
		{env.LocalAppData, `Yarn`, "Yarn", rules.Text{ES: "Caché de Yarn.", EN: "Yarn cache."}, "yarn cache clean"},
		{env.LocalAppData, `composer`, "Composer", rules.Text{ES: "Caché de Composer.", EN: "Composer cache."}, "composer clear-cache"},
		{env.LocalAppData, `go-build`, "Go build", rules.Text{ES: "Caché de compilación de Go.", EN: "Go build cache."}, "go clean -cache"},
		{env.Home, `go/pkg/mod`, "Go modules", rules.Text{ES: "Módulos descargados de Go.", EN: "Downloaded Go modules."}, "go clean -modcache"},
		{env.LocalAppData, `pip`, "pip", rules.Text{ES: "Caché de pip.", EN: "pip cache."}, "pip cache purge"},
		{env.LocalAppData, `Homebrew`, "Homebrew", rules.Text{ES: "Descargas de Homebrew.", EN: "Homebrew downloads."}, ""},
		{env.Home, `Library/Developer/Xcode/DerivedData`, "Xcode", rules.Text{ES: "Compilaciones de Xcode.", EN: "Xcode build output."}, ""},
		{env.Home, `.cargo/registry`, "Cargo", rules.Text{ES: "Paquetes descargados de Cargo.", EN: "Downloaded Cargo packages."}, ""},
		{env.Home, `.gradle/caches`, "Gradle", rules.Text{ES: "Caché de Gradle.", EN: "Gradle cache."}, ""},
		{env.Home, `.m2/repository`, "Maven", rules.Text{ES: "Paquetes descargados de Maven.", EN: "Downloaded Maven packages."}, ""},
	}
}

func dockerFolder(env rules.Env) string {
	if env.Home == "" {
		return ""
	}
	return filepath.Join(env.Home, "Library/Containers/com.docker.docker")
}
