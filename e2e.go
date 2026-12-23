//go:build e2e

package main

import (
	"os"
	"strconv"
	"strings"
)

// Abre el puerto de depuración para pruebas de interfaz y permite escanear solo una
// carpeta temporal, para probar la limpieza sin tocar nada real. Este archivo nunca
// entra en builds normales: requiere `go build -tags e2e`.
func init() {
	// Con otro puerto (y otra WEBVIEW2_USER_DATA_FOLDER) corren varias pruebas a la vez.
	port := os.Getenv("EL_BUSCADOR_E2E_PORT")
	if port == "" {
		port = "9333"
	}
	extraBrowserArgs = []string{"--remote-debugging-port=" + port}
	scanRootOverride = os.Getenv("EL_BUSCADOR_E2E_ROOT")
	updateAPIOverride = os.Getenv("EL_BUSCADOR_E2E_UPDATE_API")
	updateKeyOverride = os.Getenv("EL_BUSCADOR_E2E_UPDATE_KEY")
	if picks := os.Getenv("EL_BUSCADOR_E2E_PICKS"); picks != "" {
		folderPicks = strings.Split(picks, ";")
	}
	if room, err := strconv.ParseInt(os.Getenv("EL_BUSCADOR_E2E_BIN_ROOM"), 10, 64); err == nil {
		binRoomOverride = room
	}
}
