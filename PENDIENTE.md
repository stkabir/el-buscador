# El Buscador: estado y pendientes

Última actualización: 2026-12-22. Este documento permite retomar el trabajo en una sesión nueva. Reglas de producto y comandos: `CLAUDE.md`.

## Estado actual

**Publicada la `v0.9.0` (2026-12-03, release en GitHub con instalador y firma). Todo el código está commiteado: fases 0-5, más búsqueda por nombre y contenido, lectura del índice NTFS (MFT) y pestaña Rendimiento. Además: vista simple/avanzada con tarjetas de recuperación y modos de vista por pestaña (agrupadores, Dónde se repite en duplicados, mosaico con miniaturas en fotos), archivos sin abrir hace mucho, y fases con porcentaje real del MFT — 2026-12-02.**

La app escanea cualquier disco fijo, lista archivos y carpetas pesados, los muestra en un mapa, navega carpetas, marca Seguro/Revisar/No tocar, detecta basura dev, encuentra archivos duplicados, busca por nombre al instante y por contenido de archivos, y funciona en español e inglés. Limpia lo que el usuario confirma: manda a la papelera, ejecuta el comando oficial o pide liberar espacio en carpetas sincronizadas.

| Área | Archivos |
|---|---|
| Escáner | `internal/scanner/` |
| Reglas y semáforo | `internal/rules/rules.go` |
| Basura dev y consultas a git | `internal/devtrash/` |
| Limpieza (lo único que modifica disco) | `internal/actions/` |
| Duplicados (solo lee) | `internal/duplicates/` |
| Búsqueda por nombre y contenido (solo lee) | `internal/search/` |
| Servicios para la UI | `scanservice.go`, `diskservice.go`, `cleanupservice.go`, `duplicateservice.go`, `searchservice.go` |
| Interfaz | `frontend/src/main.tsx`, `frontend/src/cleanup.tsx`, `frontend/src/duplicates.tsx`, `frontend/src/search.tsx`, `frontend/src/advice.tsx`, `frontend/src/map.tsx`, `frontend/src/i18n.ts` |
| Prueba de interfaz | `scripts/e2e.mjs`, `scripts/e2e-cleanup.mjs`, `scripts/e2e-duplicates.mjs`, `scripts/e2e-search.mjs`, `scripts/e2e-drives.mjs`, `scripts/e2e-update.mjs`, `e2e.go` (solo con `-tags e2e`) |
| Actualizaciones y publicación | `updateservice.go`, `frontend/src/update.tsx`, `scripts/release/`, `.github/workflows/release.yml` |
| Logos | `design/logo/` |

**Mac y Linux (beta, 2026-12-30).** El código compila para los tres sistemas: cada paquete separa lo propio con archivos `_windows`, `_linux`, `_darwin` y `_unix`, y `internal/paths` decide cómo comparar rutas. Sin Rendimiento, Liberar espacio, MFT ni actualizador. `.github/workflows/beta-mac-linux.yml` prueba, empaqueta y abre los instaladores. Pendiente: probarla en un equipo real de cada sistema y firmarla con Apple (el workflow ya usa los secretos `APPLE_*` si existen).

Desde Windows solo se puede revisar, no compilar completo: `GOOS=linux CGO_ENABLED=0 go vet -tags purego . ./internal/...`, e igual con `GOOS=darwin`.

Decisiones ya tomadas:

- **Stack:** Go + Wails v3, Vite + Preact + Tailwind, pnpm.
- **Alcance:** Windows primero, devs primero con UI simple.
- **Licencia:** GPL-3.0, todo open source.
- **Logo:** "Mapa del disco" (`design/logo/6-mapa-del-disco.svg`, ícono en `design/logo/app-icon.svg`).

## Cómo retomar

Go y `wails3` pueden no estar en el PATH de una terminal ya abierta. En Git Bash:

```bash
export PATH="$PATH:/c/Program Files/Go/bin:$HOME/go/bin"
cd /c/laragon/www/el-buscador

go test ./internal/... -count=1
wails3 build                             # genera bin/el-buscador.exe
pnpm --dir frontend exec tsc --noEmit

go build -tags e2e -o bin/e2e.exe .
node scripts/e2e.mjs bin bin/e2e.exe     # solo lee; guarda capturas en bin/
node scripts/e2e-cleanup.mjs bin bin/e2e.exe     # limpia un fixture temporal y lo restaura
node scripts/e2e-duplicates.mjs bin bin/e2e.exe  # igual, con duplicados
node scripts/e2e-search.mjs bin bin/e2e.exe      # igual, con búsqueda por nombre y contenido
node scripts/e2e-menus.mjs bin bin/e2e.exe       # menús, diálogos, atajos, migas y filtros
MSYS2_ARG_CONV_EXCL='*' node scripts/e2e-drives.mjs bin bin/e2e.exe  # selector de disco, con subst temporal
node scripts/e2e-update.mjs bin                  # actualiza de 0.0.1 a 0.0.2 con servidor local
```

Búsqueda real de duplicados, solo lectura: `EL_BUSCADOR_REAL_SCAN='C:\' go test ./internal/duplicates -run TestRealSearch -v -count=1 -timeout 580s`. Se corta a los 8 minutos, o con `EL_BUSCADOR_REAL_LIMIT`.

Revisión real de Liberar espacio, solo lectura: `EL_BUSCADOR_REAL_FREEUP='C:\ruta' go test ./internal/actions -run TestRealFreeUpSurvey -v -count=1`.

`frontend/bindings/` no está en el repo. `wails3 build` la regenera. Tras cambiar un servicio, para `tsc`: `wails3 generate bindings -clean=true -ts`.

- `wails3 build` imprime errores del módulo Terminal-Icons de PowerShell. No afectan: revisa el código de salida.
- `scripts/e2e.mjs` puede dejar vivo el proceso de prueba. Ciérralo con `taskkill //F //IM e2e.exe`.
- Análisis real, solo lectura: `EL_BUSCADOR_REAL_SCAN='C:\' go test ./internal/devtrash -run TestRealAnalyze -v -count=1`.

## Siguiente paso: probar Liberar espacio de verdad

Es lo único de esta tanda que no se ha ejecutado sobre un archivo real. Ver "Funciones agregadas para el primer tester". Después: fase 5.

## Menús, navegación y diálogos (nuevo, 2026-12-22)

Sin commit ni versión publicada todavía.

- **Un solo menú** (`menu.tsx`): el ⋯ del encabezado (Vista, Idioma, Buscar actualización) y el de cada fila, que también sale con clic derecho (Abrir en el Explorador, Ver en Explorar, Copiar ruta, Seleccionar, Liberar espacio). Flechas, Inicio, Fin y Escape; al cerrar devuelve el foco. Las opciones de fila se arman en `rows.tsx` y salen solo si aplican.
- **Un solo diálogo** (`dialog.tsx`): los de limpieza, duplicados, fotos y rendimiento atrapan el foco, lo devuelven y no se cierran con Escape durante una operación. Los textos y confirmaciones de borrado no cambiaron.
- **Vista avanzada con barra lateral**: Entender, Limpiar y Sistema. «Qué creció» y «Basura dev» están siempre, con un mensaje si no hay datos.
- **Migas de pan** (`crumbs.tsx`) compartidas por Mapa y Explorar: al pasar de uno a otro se conserva la carpeta.
- **Atajos**: Ctrl+F abre Buscar, Ctrl+1 a 9 cambia de sección y Retroceso sube de carpeta. No actúan al escribir ni con un diálogo abierto.
- **Filtros de Buscar**: el número de filtros activos y sus chips con ✕ se ven con el panel cerrado.
- **«Volver a escanear»** (antes «Buscar de nuevo») pide confirmación solo si hay elementos seleccionados.
- **Avisos** (`toast.tsx`) para «Ruta copiada» y para errores de acciones que antes solo iban a la consola.
- **E2E**: `scripts/e2e-menus.mjs` cubre todo lo anterior. Con `EL_BUSCADOR_E2E_PORT` y `WEBVIEW2_USER_DATA_FOLDER` distintos, varias pruebas corren a la vez; más de dos arranques simultáneos pueden agotar la espera de WebView2.

## Vista simple y vista avanzada (nueva, 2026-12-02)

La app tenía una capa experta completa (10 pestañas) pero le faltaba la capa simple *sobre* esa potencia. Ahora hay dos vistas, que se eligen en el menú ⋯ del encabezado (Vista) y con lo elegido persistido en `localStorage` (`el-buscador-mode`; por defecto simple):

- **Simple** (pestañas: Recuperar espacio, Mapa, Buscar, Explorar): la pestaña **Recuperar espacio** muestra el número known ("Puedes liberar hasta X" = basura dev segura + duplicados + fotos, cada uno solo si ya es conocido) y tarjetas: **Cosas repetidas** (dos botones: archivos/fotos, siempre), **Basura de programas** (solo si hay hallazgos, con su tamaño), **Hacer tu PC más rápido** (a Rendimiento) y **Explorar tu disco** (a Mapa). Duplicados y Fotos similares ya no compiten como dos pestañas de nivel 1: son acciones de una misma tarjeta.
- **Una tarjeta puede llevar a una vista experta sin atraparte**: la navegación en simple = lo esencial + la pestaña en la que ya se está (`visible = tabs.filter(mode avanzado || SIMPLE_TABS.includes(id) || id === tab)` en `main.tsx`).
- **Lo misplaced quedó en su lugar**: Buscar por contenido y la pestaña Rendimiento pierden sus piezas técnicas en simple (búsqueda por contenido oculta; en Rendimiento se filtran los ajustes cosméticos `transparency`, `animations`, `menu-delay`, `game-dvr`, `power-plan` por id en `performance.tsx`, con nota de que están en avanzada; apps de inicio y mitos se quedan). Archivos/Carpetas pesadas, Crecimiento y Basura dev ya no aparecen como pestañas de nivel 1 en simple.
- **Mejoras incluidas en la misma tanda**:
  - El resultado de limpieza muestra **"Siguiente paso: vacía la papelera"** en su propia caja con el botón (el botón del pie se quitó para no duplicar). Vale para la limpieza guiada, Duplicados y Fotos.
  - **Insignia "Sugerida"** al conservar una copia: en Duplicados gana la copia en carpeta de uso diario (`personalHints`/`generatedHints` + puntaje en `duplicates.tsx`) y en Fotos la más grande; solo con ganador claro, nunca premarcada, con tooltip que lo explica.
  - **Tooltips**: cada pestaña tiene su `title` (`hint*` en `i18n.ts`) y los chips del semáforo explican qué significa Seguro/Revisar/No tocar (`LevelChip` en `advice.tsx`).
- **E2E**: `e2e-performance.mjs` verifica que en simple no se ofrecen ajustes de apariencia y que los mitos se quedan; `e2e-search.mjs` que en simple no se busca por contenido; `e2e.mjs` arranca en las tarjetas y pasa a avanzada. Los scripts fuerzan el modo con `pick("view", "view-simple")` o `"view-advanced"` porque la vista queda guardada entre corridas. Las pestañas se clican con coincidencia exacta en `e2e-search.mjs`: las tarjetas comparten prefijo con las pestañas y el ayudante `click` toma el último botón visible.

Nota de entorno: existe una variable global `GOROOT=C:\laragon\bin\go\test` que rompe `wails3 build` ("package unsafe is not in std"). Quitarla de la sesión (`Remove-Item Env:GOROOT`) antes de compilar.

### Ancho en pantalla completa (2026-12-02)

- La pantalla de resultados vivía en `max-w-5xl` (1024 px), calibrado a la ventana inicial de 1000×618; maximizada en 1920 quedaban ~450 px vacíos por lado. Ahora: `max-w-[1600px]` + `px-6 xl:px-10` en `main.tsx`, y las tarjetas de Recuperar espacio pasan a `xl:grid-cols-4` (una fila en pantalla completa).
- El mapa ya medía su contenedor con `ResizeObserver`, así que estira sin cambios. Diálogos, Home, intros y pantallas de progreso siguen acotados a propósito.
- Decisión: la ventana inicial se queda en 1000×618.

### Modos de vista por pestaña (2026-12-02): fase A y B

**Nada de listas infinitas**: cada pestaña de listas tiene ahora un control segmentado (mismo estilo del conmutador Simple/Avanzada) para cambiar de modo, y cada pestaña recuerda la última vista usada (`localStorage`, llave `el-buscador-view-<pestaña>`). Todo vive en `frontend/src/views.tsx`.

- **Fase A — agrupadores**: **Lista | Por carpeta | Por tipo** en Archivos, Carpetas y Buscar (por nombre); **Lista | Por carpeta** en Qué creció y Basura dev. `byFolder` junta por carpeta padre (del grupo más pesado al más ligero, grupos cerrados por default, tope de 25 con "Mostrar más"); `byType` junta por extensión en 9 categorías (Videos, Fotos, Música, Documentos, Comprimidos, Instaladores, Código y registros, Discos virtuales, Otros; carpetas van a Otros), abiertos por default. Adentro de cada grupo se reutiliza `EntryList`/`NameRow`/`ChangeRow`/`FindingList` tal cual: chips, casillas, Liberar espacio y revelar no se pierden. Los totales de los grupos son de lo más pesado listado, no del disco entero — la nota `typesNote` lo dice. El default es "Por tipo" en la vista simple y "Lista" en la avanzada.
  - **Bug de la primera versión**: lo abierto/cerrado se calculaba al montar; en Buscar los resultados llegan después y los grupos quedaban colapsados. Ahora lo abierto se deriva del modo (`isOpen = toggled.get(key) ?? !collapsed`), con el clic del usuario encima.
- **Fase B — Duplicados "Dónde se repite"**: segundo modo en la pestaña (`Segmented` Grupos/Dónde). Resume por **par de carpetas** que comparten copias: "F:\Fotos ↔ C:\…\Pictures — 340 grupos · 22 GB", del par que más libera al que menos, más la línea de grupos repetidos dentro de una misma carpeta. Clic en un par → filtra la vista de grupos a ese par (chip con "Quitar filtro"). La selección y la limpieza siguen tomando todos los grupos: el filtro solo es de vista.
- **Fase C — Fotos en mosaico**: `PhotosService.Thumbnails(paths, px)` (batch, 4 decodificadores en paralelo) sobre el índice de la búsqueda vigente (`files`/`index` guardados en `Start`, ruta en minúsculas → lugar). `internal/photos/thumbs.go`: miniatura PNG a ~256 px con la misma guardia de monstruos del hash, caché en disco `%LOCALAPPDATA%\el-buscador\thumbs\` (llave ruta+tamaño+fecha+tile, tope 500 MB con desalojo por antigüedad en `TrimThumbs`). **Nunca abre un archivo solo en la nube**: esos tiles salen con ☁ y su explicación; los que fallan, con "!". La vista es **Mosaico** por default (radio de conservar sobre cada tile, insignia Sugerida, estados de nube/error); la Lista queda como alterna con todo el detalle. HEIC/RAW siguen sin miniatura (van a tile de error/nube según el caso); un decodificador vía `IShellItemImageFactory` (COM) es el siguiente paso si hace falta.
- **E2E**: `e2e.mjs` recorre Lista/Por tipo/Por carpeta en Archivos (assert de categorías); `e2e-photos.mjs` verifica que el mosaico trae `<img>` de verdad y la lista no, antes del flujo de conservar (que funciona en las dos vistas). Importante al iterar: el E2E incrusta el `dist` del momento del build — tras cambiar el frontend hay que correr `pnpm --dir frontend run build` (o `wails3 build`) **antes** de `go build -tags e2e`, o se prueba contra el bundle viejo.
- **Orden de pestañas y tarjetas (2026-12-02)**: de lo más común a lo más nicho — `Recuperar · Mapa · Explorar · Buscar · Archivos · Carpetas · Duplicados · Fotos · Rendimiento · Qué creció* · Basura dev*` (los condicionales al final: cuando aparecen no mueven a las demás). En simple queda `Recuperar · Mapa · Explorar · Buscar`. Las tarjetas de Recuperar siguen el mismo criterio (Cosas repetidas, Explorar, Rendimiento, Basura dev al final). El default en avanzada sigue siendo Archivos.
- **Loader y reloj del escaneo (2026-12-02)**: la pantalla de progreso trae spinner (`animate-spin` con anillo) y "Lleva N s / N min N s" al lado de la cuenta de archivos, en escaneo y análisis. No hay tiempo *restante* porque durante el recorrido nadie sabe cuántos archivos tiene el disco; si algún día se quiere ETA, el MFT sí conoce el total de registros y podría dar % real.
- **Fases y % real del MFT (2026-12-02)**: reporte de Kabir: el MFT tarda ~3 s (vs 7 s del recorrido) pero se siente con pausa al inicio. Causas: los primeros instantes (abrir volumen, FSCTL, registro 0, prealocar ~2 M de registros) el contador va en 0, y después `Build` corre con el contador congelado y la ruta muerta en `C:\`. Ahora `Progress` trae `phase` ("index" | "build" | ""), `bytesRead` y `bytesTotal` (llaves de `scanner.Tracker`; `mft.Read` reporta por bloque de 16 MB). La interfaz muestra "Leyendo el índice del disco…" con **barra y % reales** (la tabla tiene tamaño conocido), "Armando el mapa de tu disco…" en la fase de árbol, y la ruta congelada se esconde en ambas fases. El recorrido normal queda igual. Pendiente verlo a ojo con la app elevada (corrida MFT real).
- **Archivos sin abrir hace mucho (2026-12-02)**: la pestaña Archivos tiene un filtro de antigüedad ("Sin abrir desde hace: Siempre | 6 meses | 1 año | 2 años"). `FileSpec`/`fileEntry`/`mft.Record` traen `Accessed` (recorrido: `FILE_ID_BOTH_DIR_INFO.lastAccessTime`; MFT: `$STANDARD_INFORMATION` en offset 0x18). `Result.OldFiles(cutoff, limit)` camina el árbol, deja fuera lo que va en 0 (sin dato) y lo que no cumple el corte, y devuelve el tope por tamaño con `OldFiles{Results, Total, Truncated}` (heap de mínimos como `SearchName`). `ScanService.OldFiles(days)` acota días a 1..3650 y usa `oldFilesLimit = 200`. La UI pide con `ScanService.OldFiles(days)` y muestra el encabezado con el total y la nota de honestidad: en muchos discos Windows deja de actualizar el último acceso, así que puede parecerse a la fecha de modificación. El filtro se recuerda (`el-buscador-view-files-age`).
- **Por verificar**: revisar a ojo los grupos de carpeta con 200 carpetas distintas (el caso en que agrupar no ayuda), el resumen de pares con grupos que viven en 5+ carpetas (los pares suman el grupo completo por par), y la calidad de las miniaturas con la Fototeca real.

### Por verificar de esta tanda

- [ ] Revisar a ojo la vista simple en inglés, con ventana chica y con disco real (capturas de `e2e.mjs`: `3-recuperar.png` en `bin/`).
- [ ] El número de la tarjeta de Cosas repetidas solo aparece si ya se buscó antes; confirmar que un usuario nuevo entiende por qué está vacío.
- [ ] La insignia "Sugerida" con la Fototeca real: ¿la sugerencia coincide con lo que Kabir conservaría?

## Fotos similares (nueva, 2026-12-02)

- **`internal/photos/`**: huella perceptual dHash de 64 bits (imagen reducida a 9×8 en gris, comparación con el vecino derecho) sobre JPG, PNG, GIF, BMP, TIFF y WebP con la librería estándar y `x/image`. Agrupa por distancia de Hamming ≤ 10 con union-find (pares en paralelo, 8 workers). Decodificación con `image.DecodeConfig` primero para rechazar monstruos (>25 MP) sin gastar memoria, 4 decodificadores en paralelo. `VerifySimilar` re-decodifica ambas fotos justo antes de mover cada una a la papelera: si ya no se parecen, no se toca nada.
- **Caché de huellas**: `phashes.db` junto a `hashes.db` (SQLite, ruta+tamaño+fecha), con las pendientes visibles antes del flush (bug de la primera versión: `get` solo miraba la tabla).
- **`photosservice.go`**: espejo de Duplicados — Start/Status/Cancel/Report/Clean/Reveal, planPhotos valida que la conservada y las borradas sean del mismo grupo con una sola garantía, y `photoReclaimable` deja siempre una copia (si todas se pueden borrar, se queda la más grande). `photoCandidates` en `ScanService` lista todo el índice; el filtrado fino vive en `photos.Find`, que cuenta los saltados y por qué (nube, formatos sin soporte, tamaño).
- **`FileSpec.Modified`** (y `fileEntry.modified`) llega desde el escáner: es la llave de la caché. Los archivos HEIC/HEIF/AVIF, MOV/MP4 y RAW de cámara se cuentan como "sin soporte" y no se abren.
- **UI**: `frontend/src/photos.tsx` espejo de `duplicates.tsx` (intro, progreso por fases, grupos con radios de conservar, mismo diálogo de limpieza con papelera llena y confirmación de revisión). Pestaña "Fotos similares" junto a Duplicados, montada permanente.
- **E2E**: `scripts/e2e-photos.mjs` genera PNGs con degradado+ruido (mismos degradado y semilla = huella idéntica; la "distinta" lleva degradado vertical), busca, marca y **cancela** siempre. El idioma queda guardado entre corridas: los pasos de arranque usan `waitFor2`/`clickEither` bilingües.

### Límites conocidos de fotos

- [ ] HEIC/HEIF (iPhone), videos y RAW no se comparan: se cuentan y se avisan. Decidir si vale un decodificador HEIC (cgo o sidecar).
- [ ] La comparación O(n²) aguanta cientos de miles de fotos; si crece, BK-tree por huellas.
- [ ] Probar a mano con la Fototeca real (JPG) y revisar la calidad de los grupos: fotos de ráfaga sí, fotos de la misma escena quince años aparte no deberían agruparse.

### Revisión de código (2026-12-02)

- **Arreglado: la unión de fotos parecidas reventaba la memoria** con una ráfaga grande. Antes acumulaba todos los pares (n²/2 × 16 bytes) y los unía al final; ahora une de inmediato bajo candado.
- **Arreglado: la foto que se conserva se decodificaba una vez por cada borrada** en la limpieza; ahora su huella queda en memo por limpieza (`photos.Distance` exportado).
- **Arreglado: `forgetCleaned` dejaba el tamaño viejo** del grupo tras quitar lo borrado; se recalcula con lo que queda.
- **Arreglado: el reporte soltaba `Truncated`** y los saltados por tamaño no se contaban en la nota de la UI (ahora dice "por tamaño o que no se pudieron leer").
- Revisado sin hallazgos: dif de crecimiento (mapa pesado se recalcula una vez por generación), diario de deshacer (tolera JSON roto), reversión de ajustes por Kind, carreras de `photos.Find` (huellas bajo candado, leídas después de `wg.Wait`).

## Qué creció desde el último escaneo (nueva, 2026-12-01)

- **`ScanService.Changes()`** compara el escaneo vigente con el anterior, archivo por archivo por ruta (sin mayúsculas). Aparecen los cambios de 1 MB en adelante: **Nuevo** (antes no estaba), **Creció**/**Bajó** (su espacio en disco cambió) y **Se fue** (ya no está), ordenados del cambio más grande al más pequeño, con tope de 200 filas y contador de las que quedaron fuera. El total neto va en el encabezado con la hora del escaneo anterior (`ScanService.previous`, capturado al arrancar un escaneo nuevo, con `completed` guardado al terminar).
- **La comparación se calcula una vez por generación** (`growthCache`) y se reusa: recorrer 2 millones de archivos por cada clic no es gratis. Sin escaneo anterior o con raíces distintas, `available` va en falso y la pestaña ni aparece (el front la pide con `Changes()` al montar resultados).
- **La métrica es lo que ocupa en disco** (`FileSpec.Allocated`, campo nuevo): un archivo que se va a la nube aparece como "Bajó", que es lo que le importa al disco. La vista es `frontend/src/growth.tsx` con insignias por tipo y los chips de semáforo de siempre.
- **E2E**: `scripts/e2e-growth.mjs` escanea un fixture, lo cambia (un archivo crece, otro se va, llega uno nuevo), re-escanea con el botón de la UI y comprueba la lista.
- **Límites conocidos**: el escaneo anterior vive en memoria (se pierde al cerrar la app — persistirlo es el siguiente paso si el primer tester lo pide); un escaneo en modo walk y otro en MFT pueden mover las rutas ganadoras de hard links y generar pares "se fue/nuevo" falsos.

### Por verificar del crecimiento

- [ ] Dif entre un escaneo walk y uno MFT sobre el disco real: cuánto ruido de hard links genera.
- [ ] Persistir el escaneo anterior (SQLite como `hashes.db`) para comparar entre sesiones, si el primer tester lo quiere.

## Pestaña Rendimiento v2 (2026-12-01)

Lo que la v1 era solo "liberar espacio" ahora es un catálogo de ajustes reales de Windows, en una lista plana de lo básico a lo avanzado, cada fila con su semáforo (Seguro/Revisar/No tocar, los mismos chips de siempre).

- **`internal/perf/`**: ajustes con estado, aplicación y reversión. Piezas con reemplazos para pruebas (`Store` de registro, `SPI` de efectos, `Runner` de powercfg, todo inyectable; los fakes viven en `fake.go` y jamás tocan la máquina). Transparencia (`EnableTransparency`), animaciones (`SystemParametersInfo` SPI_SETUIEFFECTS), retardo de menús (`MenuShowDelay`), Game DVR (dos valores), plan de energía (`powercfg /setactive`, guarda el GUID previo), hibernación (`powercfg /h`, solo elevada), y apps de inicio con el mecanismo oficial (`StartupApproved\Run` y `\StartupFolder`, bytes de 12 con 02/03 al frente). Los del sistema se muestran pero no se tocan.
- **Diario de deshacer**: `undo.go` guarda en `%LOCALAPPDATA%\el-buscador\perf-undo.json` cómo estaba cada ajuste antes de tocarlo, para revertir exacto incluso tras reiniciar la app. "Restaurar valor de Windows" existe para cambios hechos fuera de la app.
- **`performanceservice.go`**: reporte v2 (`Suggestions` + `Startups`) con `Apply`, `Revert`, `Restore`, `SetStartup`. La fila de apps de inicio aparece siempre que haya entradas, contando las habilitadas (en esta máquina van 7 de baja: "Ya no arranca nada con Windows" y la lista para re-habilitar). `joinRoot` quedó simple: solo mirar si la raíz termina en barra — la versión anterior rompía los fixtures.
- **`frontend/src/performance.tsx`**: lista plana con chips de semáforo, estado "Aplicado", interruptores de apps de inicio y diálogo de confirmación para cada cambio (el valor anterior queda guardado). El union `Pending` se estrecha con `switch`: el `else if` en cascada confundía a TypeScript.
- **Reglas nuevas respetadas**: nada se cambia sin confirmación; solo rutas y comandos de lista fija; sin UAC nuevo — lo elevado se muestra con su comando oficial y se aplica solo si la app ya va elevada.
- **E2E**: `scripts/e2e-performance.mjs` verifica lista, semáforos, mitos al final, guías con comandos, y **cancela** siempre — jamás aplica un ajuste en la máquina que corre las pruebas.
- **Lecciones**: en la máquina de Kabir la transparencia ya estaba desactivada de fábrica, así que la fila muestra "Aplicado" con "Restaurar" — el estado se lee del sistema, no se asume.

### Por verificar del rendimiento

- [ ] Probar a mano los interruptores reales (transparencia, animaciones, menús, Game DVR, plan de energía, apps de inicio): aplicar, ver el efecto, deshacer. El E2E jamás los toca.
- [ ] Hibernación elevada: la app corriendo como administrador con el `hiberfil.sys` del disco real.
- [ ] "Liberar espacio de carpetas en la nube" sigue pendiente: requiere calcular la carpeta sincronizada con más descargado.
- [ ] Los tamaños dentro del texto van con punto decimal ("2.0 GB") aunque la región sea México: los arman Go y el resto de la app formatea en la UI.

## Lectura del índice NTFS (MFT) — probada en disco real (2026-12-01)

El objetivo: escanear NTFS leyendo la MFT directo, como WizTree. En este equipo: 2.13 M registros y 968 GB en disco en ~2 s, contra 8-24 s del recorrido elevado. El árbol queda con 508.9 GB, 1.10 M archivos y 265k carpetas.

Lo que ya está hecho y probado:

- **`internal/mft/`**: abre el volumen `\\.\C:` con `GENERIC_READ` (solo lectura), pide `FSCTL_GET_NTFS_VOLUME_DATA`, lee el **registro 0 de la MFT** (el de `$MFT` misma) y decodifica sus extensiones de clusters (`dataRuns` en `parse.go`); con eso lee la tabla completa por tramos de 16 MB. Parse de registros con corrección de sectores (`applyFixups`), atributos `$STANDARD_INFORMATION`, `$FILE_NAME`, `$DATA`, `$INDEX_ROOT`/`$INDEX_ALLOCATION`, `$REPARSE_POINT`, y fusión de registros de extensión: los clusters fragmentados, la etiqueta de reparse e incluso el nombre, cuando el registro base desbordó.
- **`scanner.Build`** (`internal/scanner/build.go`): arma el árbol desde los registros con la misma forma que el recorrido (rutas, sumas, candidatos para duplicados, top de archivos/carpetas), herencia de `noCandidates` incluida. `Summary.Method` dice `"mft"` o `"walk"`.
- **Servicio**: `scanResult` intenta el MFT cuando hay admin y NTFS; si falla a mitad de camino, reinicia el avance y recorre el disco como siempre. Sin admin, no lo intenta.

Lo que las corridas reales enseñaron (cada uno fue un bug real):

- **Windows no deja abrir `\\.\C:\$MFT` por su nombre, ni elevado** ("Access is denied"): la vía es el handle del volumen + las extensiones del registro 0.
- **Las carpetas NTFS no traen `FILE_ATTRIBUTE_DIRECTORY` en `$STANDARD_INFORMATION`** (0 con el bit, 490k solo por índice): lo delata `$INDEX_ROOT`/`$INDEX_ALLOCATION`, y el parser les pone el bit para que `classify` las trate como carpetas.
- **Las referencias de padre traen el número de secuencia en los bits altos del FRN**: para armar el árbol, enmascarar con `0x0000FFFFFFFFFFFF`, porque la secuencia citada puede no ser la vigente.
- **El índice de registro debe salir de la posición lógica (VCN), no del orden de lectura**, y los tramos deben ser contiguos (se valida): con huecos o índices corridos, los hijos no encuentran a sus padres y el árbol pierde subárboles completos.
- **Las carpetas de iCloud desbordan su registro**: su `$REPARSE_POINT` vive en un registro de extensión. Sin fusionar la etiqueta, `iCloudPhotos\Photos` parecía un enlace y el árbol perdía 131.6 GB de fotos. Con la fusión, la cadena resuelve completa.
- Metafiles: los registros menores a 16 se saltan, excepto que sus hijos citan al 5 (la raíz).

### La diferencia que queda contra el recorrido: vistas de nube, no archivos perdidos

- Comparado con el recorrido elevado (531.2 GB, 1.61 M archivos, 12.4 s), el árbol del MFT tiene 22 GB menos y ~500k rutas menos. El cruce por FRN lo explica: **las vistas de iCloud (`iCloudPhotos\Photos` y demás reparse de wcifs) materializan en su índice contenido que físicamente vive en el almacén** (`Fototeca_Final\Documents\videos\…`). El recorrido ve el mismo archivo en las dos rutas; el árbol del MFT lo cuenta una vez, en la ruta física. La app ya sospechaba de esto: "iCloudPhotos y Fototeca_Final suman ~229 GB y podrían repetirse" (fuera del proyecto).
- Las carpetas huérfanas que quedan (~31k) son hijos de `$Extend` y staging de WinSxS (`InFlight\Temp`, con padres que son archivos). El recorrido tampoco los ve. Sus cadenas resuelven hasta la raíz.
- **Pendiente de decidir**: si la vista de iCloud debería mostrarse de alguna forma en el mapa (hoy el contenido aparece en la ruta física, que es donde de verdad ocupa disco), y si la limpieza guiada debe poder tocarlo desde ahí.

### Por verificar del MFT

- [ ] Correr la app elevada de verdad (un escaneo por MFT en la interfaz) y revisar progreso, mapa, búsqueda y limpieza sobre ese árbol. **Kabir lo está probando.**
- [ ] `FSCTL_GET_NTFS_FILE_RECORD` (diagnóstico): el parseo del búfer de salida da longitudes imposibles (1.86 MB); revisar el layout antes de fiarse de `DumpRecord`.
- [ ] El E2E con fixture escanea una carpeta, no un volumen: siempre va por recorrido. No hay prueba E2E del MFT en la app; la verificación es el test real.
- [ ] Los hard links del árbol (116k) quedan por debajo de los contados en los registros (259k): revisar cuántos nombres viven en extensiones aún sin fusionar.

## Búsqueda por nombre y por contenido (nueva, 2026-12-01)

- **Por nombre** (instantánea, `SearchService.Name`): el escáner ya no corta los nombres de archivo a 20 por carpeta; guarda todos (~30-60 MB más de RAM con 1.47 M archivos, medido en este equipo). Busca archivos y carpetas, sin distinguir mayúsculas ASCII; acentos y otros signos cuentan exactos. Filtros: tamaño mínimo y extensión (con extensión solo salen archivos). Tope de 200 resultados ordenados por tamaño; el total se cuenta completo y avisa "hay más".
- **Por contenido** (`internal/search/`, `SearchService.StartContent`): busca un texto dentro de los archivos del índice, del más pesado al más ligero, con 4 lectores en paralelo, cancelable y con progreso por sondeo. Solo archivos ≤ 64 MB; por defecto solo extensiones de texto y código (`search.TextExtensions`), con opción "cualquier tipo" que salta binarios por bytes nulos en los primeros 8 KB. Codificaciones: UTF-8 y UTF-16 LE/BE por BOM; un UTF-16 sin BOM se cae en el sondeo de binarios (límite conocido). Nunca abre un archivo solo en la nube (viene marcado desde el escáner). Tope de 200 archivos con coincidencias y 10 fragmentos por archivo, con el conteo completo por archivo.
- **UI** (pestaña "Buscar", `frontend/src/search.tsx`): dos modos. Por nombre: caja con retardo de 250 ms, chips de filtros en "Filtros", botón "Ver en Explorar" que abre la carpeta de la fila en la pestaña Explorar (`Explorer` acepta `target`). Por contenido: caja, casilla "cualquier tipo", progreso y Cancelar, resultados con fragmento de línea. Los componentes de semáforo (chips Seguro/Revisar/No tocar) ahora viven en `frontend/src/advice.tsx`, compartidos con `main.tsx`.
- El E2E `scripts/e2e-search.mjs` cubre ambos modos, el salto a Explorar, el filtro, el binario saltado e inglés; pasó completo contra la app real de este equipo.

Lo que no es obvio en el código:

- **`asciiFold` devuelve si el texto quedó fuera del ASCII, y el significado se invirtió una vez ya.** `newMatcher` y `Result.SearchName` reciben `nonASCII`; con consulta ASCII usan el pliegue rápido que conserva los byte offsets (por eso el fragmento sale del texto original, con sus mayúsculas), y con acentos usan `strings.ToLower` completo, donde los offsets viven en la línea minúscula. Un test con dos coincidencias en la misma línea delata si el índice deja de avanzar (`i = i + idx + len`): sin el `i +`, se cuelga.
- **El fragmento de una coincidencia que cruza la frontera del bloque de 1 MB no se pierde** porque las líneas se arman en un búfer que crece hasta el archivo; MaxFileSize lo acota. Un UTF-16 decodificado pierde una pareja de surrogates si se corta justo en la frontera del bloque.
- **`searchService` invalida por generación como Duplicados**: un escaneo nuevo pone la búsqueda en idle y el reporte viejo se descarta al terminar.
- Los bindings de Wails tipan los slices como `| null`: la UI los trata con `?? []` y Go inicializa `report.Matches`.

### Por verificar de la búsqueda

- [ ] Búsqueda de contenido sobre un disco real (con la app de verdad): tiempos, y qué tal se ve el progreso con cientos de miles de archivos.
- [ ] Búsqueda por nombre sobre el disco completo en la app real: qué tan fluida queda al escribir (recorre ~1.47 M entradas por pulsación, con retardo de 250 ms).
- [ ] RAM del escaneo con el índice completo de nombres contra el escaneo real (`EL_BUSCADOR_REAL_SCAN`), comparado con las ~490 GB / 1.47 M archivos de este equipo.
- [ ] Revisar a ojo la pestaña Buscar en inglés y con la ventana chica.
- [ ] Un archivo solo en la nube de verdad (iCloud/OneDrive): confirmar que la búsqueda de contenido lo salta y lo cuenta, sin descargarlo.

## Funciones agregadas para el primer tester

- **Mapa** (`frontend/src/map.tsx`, `Result.Tree`): dos niveles, y una carpeta que es 90% o más de su padre no gasta nivel. Colores validados con el script de dataviz, siempre con símbolo además del color.
- **Otros discos:** se elige en la pantalla inicial. Solo discos fijos: fuera red y extraíbles.
  - Las carpetas de sistema se protegen por nombre en la raíz de cualquier disco.
  - `IsSynced` también mira las variables de OneDrive y la raíz de cada disco.
- **Duplicados por carpetas:** opcional. "Conservar lo de X" ahora incluye subcarpetas; solo con la carpeta exacta no servía en árboles de fotos.
- **Liberar espacio** (`internal/actions/freeup_windows.go`): quita el fijado y marca como no fijado, igual que el Explorador. No borra ni abre archivos. Solo actúa sobre archivos con marca de nube que Windows reporta como ya subidos.

Lo que no es obvio en el código:

- **Windows esconde a los programas la marca de nube** (`PHCM_DISGUISE_PLACEHOLDERS`). `FindFirstFile` los muestra como archivos normales. `exposePlaceholders` lo cambia solo en ese hilo. Sin esto, todo cuenta como local y la función no hace nada. Los tests con disco simulado no lo detectaron; lo detectó la revisión real.
- **`placeholderInSync` responde false ante la duda.** En este equipo descartó 101 archivos de `iCloudDrive` que no han subido, unos 304 GB de 403 GB.

### Por verificar de esta tanda

- [ ] **Pulsar Liberar espacio en una carpeta chica real**, y comprobar: que el espacio baja, que el archivo sigue visible y que se vuelve a descargar al abrirlo. Solo se ha ejecutado la vista previa, que no cambia nada. La escritura se probó con disco simulado.
- [ ] Liberar espacio con OneDrive activo: aquí sus 3,911 archivos no tienen marca de nube, así que la app se niega. No se sabe si es porque OneDrive no está corriendo.
- [ ] Otros discos con un segundo disco real: este equipo solo tiene `C:`. Se probó con `subst`, que sirve para el selector y el escaneo, pero la limpieza ahí se rechaza a propósito. Mandar a papelera en otro disco no se ha ejecutado.
- [ ] Una unidad `subst` aparece como disco fijo. Escanea bien y no deja limpiar. Revisar si conviene ocultarla.
- [ ] El diálogo de Windows para elegir carpetas en Duplicados: el E2E lo reemplaza con respuestas preparadas.
- [ ] Revisar a ojo el mapa en inglés y con la ventana chica.

## Fase 3: limpieza (terminada)

Decisiones tomadas:

- **`.next` y `.nuxt`:** Seguro si git los ignora. **`dist` y `build`:** además exigen script `build` en `package.json`. Si no, Revisar. `package.json` no se lee si está solo en la nube.
- **Carpetas enormes:** fallan y avisan. La app no ofrece borrado permanente, ni como opción.
- **Otros discos:** bloqueados en el backend. Solo se limpia el disco del sistema.
- **Elementos que se quitan desde su app** (`Advice.Manual`: `.vhdx`, `.vmdk`, Docker, `Windows.old`, `hiberfil.sys`): no se ofrecen aunque sean Revisar.
- **Caché sin su herramienta instalada:** va a la papelera, y la confirmación lo dice antes. Si la herramienta desaparece después de confirmar, falla sin caer en la papelera.

Lo que no es obvio en el código:

- **La papelera no libera disco hasta vaciarla.** Por eso el resultado separa "en la papelera" de lo que el disco ganó según Windows. La app abre la papelera, pero nunca la vacía.
- **Nunca usar `FOF_WANTNUKEWARNING`:** con esa opción Windows espera un clic en una ventana y no llega al sink. Sin ella, cuando la papelera rechaza algo, Windows reintenta sin papelera, pasa por `sinkPreDelete` y el veto lo detiene. Comprobado con una carpeta demasiado profunda.
- **COM escribe en `comOut`, global, no en variables locales.** Con locales, Go puede mover la pila y se pierde lo que escribe Windows. Falló de forma intermitente al desarrollarlo.

### Por verificar en fase 3

- [ ] Ejecutar comandos reales desde la app: `npm cache clean --force` es el candidato. Los tests usan `cmd` y `ping`; ningún comando de limpieza real se ha ejecutado.
- [ ] Rechazo de la papelera por tamaño o por estar desactivada. Solo se probó el rechazo por ruta profunda, y la lectura de capacidad contra un tamaño imposible. Probarlo de verdad requiere cambiar la configuración de la papelera, y reducir su capacidad puede vaciarla.
- [ ] Mandar a papelera un `node_modules` grande, y medir cuánto tarda.
- [ ] Revisar a ojo la vista con comando, la de carpetas sincronizadas y el progreso. Las capturas solo cubren lista, confirmación y resultado.
- [ ] Probar "Abrir en el Explorador" y "Abrir la papelera" a mano: abren ventanas, así que el E2E no los cubre.
- [ ] Probar symlink real: el test se salta sin permiso. El junction sí se probó.

### Límites conocidos

- Entre validar y mover hay un instante en que la ruta podría cambiar. Se valida justo antes, elemento por elemento, sin bloquear el archivo.
- La barra de selección suma de más si se marca una carpeta y algo dentro de ella. La confirmación ya muestra el total correcto.

## Fase 4: duplicados (terminada)

Compara por tamaño, luego hash parcial (primeros y últimos 64 KB) y al final BLAKE3 completo. Caché SQLite en `%LOCALAPPDATA%\el-buscador\hashes.db`, por ruta + tamaño + FILETIME.

Decisiones tomadas:

- **Se elige por grupo o con "Conservar lo de esta carpeta".** Nada viene preseleccionado, y un grupo sin copias en esa carpeta queda sin marcar.
- **No se comparan:** menos de 1 MiB, archivos solo en la nube, hard links, enlaces y carpetas de programas o generadas (`devtrash.SkipForDuplicates`). Va por nombre de carpeta: una carpeta propia llamada `build` o `target` tampoco se compara. La pantalla dice cuánto quedó sin comparar por estar en la nube.
- **Toda copia es Revisar.** Lo rastreado por git, No tocar o Manual se puede conservar, pero no se ofrece para borrar.
- **Lo que no cabe en la papelera no se manda.** Cabe = capacidad menos lo que ya tiene, porque al pasarse Windows descarta de forma permanente lo más viejo. La confirmación bloquea y avisa, y `Cleaner.reserve` lo hace cumplir en el backend, también en Basura dev. Duplicados ofrece "Dejar solo lo que cabe". Se mide al confirmar: si algo más llena la papelera después, puede quedarse corto.

Lo que no es obvio en el código:

- **`VerifyCopy` relee ambos archivos completos antes de mover cada copia y nunca usa la caché.** Es lo que impide dejar al usuario sin copia si algo cambió tras la búsqueda.
- **`planChoices` admite una sola copia garantizada por grupo.** Sin eso, "conservar A, borrar B" más "conservar B, borrar A" sumarían para borrar todo.
- **Los radios no llevan `name`:** con varias copias conservadas en la misma carpeta, un `name` compartido solo mostraría una marcada.

Medido en el equipo de Kabir (2026-11-03): búsqueda de 3 min 16 s sobre 19,242 candidatos, con 208 GB leídos. Encontró 3,757 grupos y 126.6 GB recuperables. Otros 1,711 archivos (13 GB) no se compararon por estar en la nube. No sirve para anunciar velocidad: es una sola medición en un solo disco.

### Por verificar en fase 4

- [ ] Límite real de la papelera: se probó con su espacio simulado (`EL_BUSCADOR_E2E_BIN_ROOM`), sin llenarla de verdad. Que Windows descarte lo más viejo al pasarse es lo que se espera de la papelera, pero no se observó aquí.
- [ ] Placeholder real de iCloud u OneDrive: los tests usan el atributo `OFFLINE`. Lo observado en la búsqueda real es indirecto (el disco libre bajó solo 64 MB). Falta confirmar que `FILE_FLAG_OPEN_NO_RECALL` y abrir un archivo de nube ya descargado funcionan bien.
- [ ] Revisar a ojo la lista con miles de grupos en la app real, incluidos "Mostrar más" y el progreso. Las capturas son de un fixture con 3 grupos.
- [ ] Cancelar y continuar desde la app: la caché se probó en tests, no a mano.
- [ ] La caché nunca borra filas viejas. Son pocos datos, pero crece con cada ruta nueva.

## Publicar y actualizar

**Publicado: `v0.9.0` el 2026-12-03** — primera versión pública. El repo `stkabir/el-buscador` ya es **público**, el workflow corrió y pasó completo (compilar, probar, instalador NSIS por usuario, firma para el actualizador, release con `el-buscador.exe`, su `.sig`, `checksums.txt` y `el-buscador-amd64-installer.exe`). Las copias instaladas lo detectan al abrir.

**Primera vez (ya hecho):**

```bash
gh secret set EL_BUSCADOR_SIGNING_KEY < ~/.el-buscador/update-signing-key.txt
```

**Cada versión:**

```bash
pnpm release 1.2.3 "Qué cambió en esta versión"
```

Pide todo en commit y subido a `main`. Crea la etiqueta con las novedades, la sube y sigue el workflow.

El workflow `.github/workflows/release.yml` compila, prueba, firma y crea el release con el `.exe`, su firma, los checksums y el instalador por usuario. Solo las etiquetas `vX.Y.Z` lo disparan.

Cómo funciona:

- Usa `pkg/updater` de Wails: reemplaza el `.exe`, conserva respaldo y reinicia. `signedProvider` (`updateservice.go`) le agrega la firma, porque el proveedor de GitHub de Wails solo trae checksum.
- **La llave privada** está en `~/.el-buscador/update-signing-key.txt`, nunca en el repo. La pública está en `updatePublicKeyHex`. **Respaldarla.** Sin ella, las copias instaladas no aceptan versiones nuevas y hay que reinstalar. Si se filtra, quien la tenga puede publicar actualizaciones que la app acepta.
- Al abrir revisa si hay versión nueva (una petición a GitHub) y avisa. Nada se instala sin clic, ni con un escaneo o limpieza en curso.
- `version` es `dev` salvo en releases: `wails3 build` normal no busca actualizaciones.

### Por verificar al publicar

- [x] El workflow corrió: `v0.1.0` en 2026-11-21 (la segunda corrida pasó) y `v0.9.0` en 2026-12-03, ambos en verde.
- [x] Instalador por usuario: el workflow instala NSIS por choco y `wails3 task windows:package INSTALL_SCOPE=user` terminó bien; falta comprobar **en una PC limpia** que instala en `%LOCALAPPDATA%\Programs` y que el updater puede reemplazarlo.
- [ ] Probar la **actualización real** desde una copia instalada (`v0.1.0` → `v0.9.0`) en otro equipo y con conexión lenta.
- [ ] SmartScreen: sin firma de código avisa al descargar el instalador. Las actualizaciones las baja la app, así que no deberían disparar ese aviso, pero no se ha comprobado. La firma del actualizador no es un certificado de código: para el instalador siguen las opciones (SignPath Foundation, Certum).

## Fase 5: publicación

- Firma de código: sin ella, SmartScreen alerta a usuarios. Azure Artifact Signing no admite México. Opciones por revisar: SignPath Foundation (gratis, requiere repo público — ya lo es — y proyecto con visibilidad) y Certum Open Source (~€25-49).
- Landing con Astro + Tailwind, distribución por `winget`/`scoop`, README con límites conocidos, y revisar el nombre: "El Buscador" cuesta encontrarlo en Google (decidir antes de comprar dominio).

## Pendientes de fases ya hechas

### Por verificar

- [ ] Revisar a ojo la lista de proyectos en Basura dev, chips en Explorar y textos largos. Solo se vieron cachés y archivos en capturas.
- [ ] Comparar totales contra WizTree.
- [ ] Correr como administrador y ver cuánto bajan los 57 GB sin explicar. Su causa no está confirmada.
- [ ] Abrir `.exe` en PC limpia, sin Go ni Node.
- [ ] Probar symlinks reales: el test se salta sin permiso, y solo se probó su clasificación.
- [ ] Ver el ícono en la barra de tareas de Windows.
- [ ] Confirmar que la ventana se ve centrada a escala 125%. Una captura salió corrida, probablemente por el método de captura.

### Por mejorar

- [ ] Traducir el comando genérico de `dist` y `build`: hoy `commandEN` convierte el texto a mano.
- [ ] El tamaño por `node_modules` con pnpm varía entre escaneos por hard links. La app avisa, pero conviene calcular cuánto se liberaría de verdad.
- [ ] El tiempo de escaneo varió de 8 a 47 s con el disco en uso. No anunciar velocidad sin medirla mejor.
- [ ] Logo: se parece a íconos genéricos de layout. A 16 px sigue legible. Considerar wordmark en landing.
- [ ] Las imágenes de presentación del logo no se generaron. La skill requiere API key de Gemini.

### Roadmap posterior

Asistente para mover a disco externo o nube, "qué creció desde el último escaneo", fotos similares, lectura de MFT, Mac y Linux.

### Monetización

Código y compilación propia gratis. Ingresos previstos: instalador firmado con actualizaciones (~$15-25, pago único vía merchant of record; verificar condiciones desde México), GitHub Sponsors y soporte a empresas. Sin anuncios ni alertas alarmistas. Tratarlo como ingreso secundario.

## Fuera del proyecto

Asuntos del equipo de Kabir que siguen abiertos:

- [ ] **Disco casi lleno:** ~21.6 GB libres. `C:\Users\kabir\iCloudDrive\series` sigue ocupando 411 GB. Confirmar en iCloud.com que subieron los 338 archivos y luego usar clic derecho, "Liberar espacio". **No borrar la carpeta: el borrado se sincroniza y elimina las series de iCloud.** La app ya distingue lo subido: el 2026-11-04 Windows reportaba 110 archivos (97-99 GB) listos y unos 100 archivos (~304 GB) aún sin subir en `iCloudDrive`.
- [ ] **Espacio rápido:** `npm cache clean --force` libera hasta 14.5 GB. No se ha corrido.
- [ ] **`staytrue/CLAUDE.md` desactualizado:** dice que `dist/` está commiteado, pero `.gitignore` lo excluye y git rastrea 0 archivos ahí. Falta decidir si se corrige.
- [ ] **Espacio sin identificar:** libres bajaron de 28.5 a 18.3 GB durante la sesión y luego subieron a ~21.6 GB. Go y el proyecto explican ~1.5 GB. No se encontró el resto.
- [ ] **Fotos:** `iCloudPhotos` y `Fototeca_Final` suman ~229 GB y podrían repetirse. La pestaña Duplicados ya los compara, salvo lo que esté solo en iCloud. **Borrar del lado de `iCloudPhotos` también borra de iCloud:** conservar esa copia y borrar del otro lado, o confirmar primero.
