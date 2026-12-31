package main

import (
	"os"
	"strings"

	"el-buscador/internal/actions"
)

// prepareWebView permite abrir el AppImage en Ubuntu 24.04 y posteriores. WebKit aísla sus
// procesos con una función del sistema que Ubuntu solo da a los programas con un permiso
// instalado, como el que trae el .deb. Un AppImage no puede traerlo, y sin esto su ventana
// queda en blanco. La interfaz solo carga archivos incluidos en la app, nunca páginas de
// internet.
func prepareWebView() {
	if os.Getenv("APPIMAGE") == "" || os.Getenv("WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS") != "" {
		return
	}
	if namespacesBlocked(readSetting) {
		os.Setenv("WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS", "1")
	}
}

// namespacesBlocked indica si el sistema impide aislar procesos sin ser administrador.
func namespacesBlocked(read func(path string) string) bool {
	return read("/proc/sys/kernel/apparmor_restrict_unprivileged_userns") == "1" ||
		read("/proc/sys/kernel/unprivileged_userns_clone") == "0" ||
		read("/proc/sys/user/max_user_namespaces") == "0"
}

func readSetting(path string) string {
	data, _ := os.ReadFile(path) // sin el archivo, el sistema no tiene ese límite
	return strings.TrimSpace(string(data))
}

// openPage no usa la función de Wails: en el AppImage, el navegador se abriría con las
// bibliotecas de la app.
func openPage(address string) error { return actions.OpenPage(address) }
