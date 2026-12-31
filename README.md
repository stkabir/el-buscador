# El Buscador

Analizador de disco para Windows, y en beta para Mac y Linux, que muestra qué ocupa espacio y explica qué puedes borrar con seguridad.

Sitio y descarga: [el-buscador.staytruemx.com](https://el-buscador.staytruemx.com). Lo hace [Stay True](https://staytruemx.com).

En desarrollo. Hoy escanea cualquier disco fijo, muestra lo que más pesa, también en un mapa, explica qué se puede borrar, detecta basura de desarrollo y encuentra archivos duplicados, en español e inglés. Limpia lo que confirmas: manda a la papelera o, en cachés, ejecuta el comando oficial de la herramienta, que te muestra antes. En carpetas sincronizadas puede liberar espacio sin borrar nada de la nube.

Límite conocido: los archivos compartidos por hard links, como los de pnpm, se cuentan una sola vez, en la primera carpeta donde aparecen. Por eso el tamaño de cada `node_modules` puede variar entre escaneos, aunque el total no se duplica.

## Mac y Linux (beta)

Los instaladores están en [Releases](https://github.com/stkabir/el-buscador/releases), en las versiones marcadas como beta:

| Sistema | Archivo |
|---|---|
| macOS 12 o posterior, Intel y Apple Silicon | `el-buscador-mac.dmg` |
| Ubuntu 24.04, Debian 13 o posterior, de 64 bits | `el-buscador-linux.deb` o `el-buscador-linux.AppImage` |

**Mac.** Arrastra la app a Aplicaciones. Todavía no tiene la firma de Apple, así que la primera vez macOS la bloquea: ábrela, cierra el aviso y ve a Ajustes del Sistema → Privacidad y seguridad → Abrir de todos modos. Para que mida todo el disco, actívala también ahí mismo en Acceso total al disco. Sin ese permiso, las carpetas protegidas salen como no leídas.

**Linux.** Instala el .deb con `sudo apt install ./el-buscador-linux.deb`. El AppImage no se instala: dale permiso de ejecución y ábrelo.

Diferencias con Windows:

- No están la pestaña Rendimiento, Liberar espacio ni la lectura rápida del disco.
- Los temporales aparecen como Revisar, porque estos sistemas dejan borrar archivos en uso.
- No se actualiza sola. Buscar actualizaciones abre la página de versiones.
- En Linux, si un disco no permite tener papelera, la app no limpia nada en él: nunca borra de forma permanente.
- En Ubuntu 24.04 o posterior, el AppImage abre la ventana sin el aislamiento extra de WebKit, porque Ubuntu solo lo permite a programas instalados. El .deb sí lo usa.

## Actualizaciones

En Windows, al abrir, la app pregunta a GitHub si hay una versión nueva y avisa. Es la única conexión que hace. Nada se instala sin tu clic, y cada actualización se verifica con una firma antes de instalarse.

## Desarrollo

Requiere Go, pnpm y la CLI de Wails v3:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@latest
wails3 dev      # app con recarga en vivo
wails3 build    # genera bin/el-buscador.exe
go test ./...
```

En Linux hacen falta `libgtk-4-dev` y `libwebkitgtk-6.0-dev`; en Mac, las herramientas de Xcode. Los paquetes de los dos los crea [beta-mac-linux.yml](.github/workflows/beta-mac-linux.yml): a mano, al subir la rama `mac-linux`, o con una etiqueta `beta-1.2.3`, que además publica un prerelease.

Prueba de interfaz de punta a punta, con el puerto de depuración que solo existe en builds `e2e`:

```bash
go build -tags e2e -o bin/e2e.exe .
node scripts/e2e.mjs bin bin/e2e.exe   # guarda capturas en bin/
```

## Licencia

[GPL-3.0](LICENSE)
