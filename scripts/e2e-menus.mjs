// Prueba los menús, los diálogos y los atajos en la app real, sobre todo con teclado.
// Solo mira: no confirma ninguna limpieza. Uso: node scripts/e2e-menus.mjs <carpeta de capturas> <e2e.exe>
import { spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const [dir, exe] = process.argv.slice(2);
const port = Number(process.env.EL_BUSCADOR_E2E_PORT ?? 9333);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const root = mkdtempSync(join(tmpdir(), "el-buscador-e2e-menus-"));
const put = (rel, content) => {
  const path = join(root, rel);
  mkdirSync(join(path, ".."), { recursive: true });
  writeFileSync(path, content);
  return path;
};

// Un proyecto con dependencias (se puede marcar) y unos textos para los filtros.
put("proyecto/package.json", "{}");
put("proyecto/package-lock.json", "{}");
put("proyecto/node_modules/pkg/index.js", "x".repeat(400 * 1024));
put("notas.txt", "hola\n");
put("otra/lista.txt", "uno\n");

const app = spawn(exe, [], { stdio: "ignore", env: { ...process.env, EL_BUSCADOR_E2E_ROOT: root } });

let code = 0;
try {
  let page;
  for (let i = 0; i < 40 && !page; i++) {
    await sleep(500);
    try {
      const targets = await (await fetch(`http://127.0.0.1:${port}/json`)).json();
      page = targets.find((t) => t.type === "page");
    } catch {}
  }
  if (!page) throw new Error("WebView2 no expuso página");

  const ws = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((res, rej) => { ws.onopen = res; ws.onerror = rej; });
  let id = 0;
  const pending = new Map();
  const errors = [];
  ws.onmessage = (e) => {
    const m = JSON.parse(e.data);
    if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
    if (m.method === "Runtime.exceptionThrown") errors.push(m.params.exceptionDetails.text);
    if (m.method === "Runtime.consoleAPICalled" && m.params.type === "error") errors.push(JSON.stringify(m.params.args.map((a) => a.value ?? a.description)));
  };
  const send = (method, params = {}) => new Promise((res) => { const i = ++id; pending.set(i, res); ws.send(JSON.stringify({ id: i, method, params })); });
  const evaluate = async (expression) => (await send("Runtime.evaluate", { expression, returnByValue: true })).result?.result?.value;
  const text = () => evaluate("document.body.innerText");
  const click = async (label) => {
    const ok = await evaluate(`(() => { const b = [...document.querySelectorAll('button')].filter(x => x.offsetParent !== null && x.innerText.trim().startsWith(${JSON.stringify(label)})).pop(); if (!b) return false; b.click(); return true; })()`);
    if (!ok) throw new Error(`Sin botón: ${label}. Pantalla: ${(await text()).slice(0, 500)}`);
  };
  const waitFor = async (needle, ms = 20000) => {
    const start = Date.now();
    while (Date.now() - start < ms) {
      if ((await text()).includes(needle)) return;
      await sleep(100);
    }
    throw new Error(`Timeout: ${needle}. Pantalla: ${(await text()).slice(0, 600)}`);
  };
  const pick = async (...ids) => {
    // Abre el menú de ajustes y elige por id, igual en los dos idiomas.
    for (const selector of ['[data-menu-open=settings]', ...ids.map((id) => `[data-menu-id="${id}"]`)]) {
      const ok = await evaluate(`(() => { const b = document.querySelector(${JSON.stringify(selector)}); if (!b) return false; b.click(); return true; })()`);
      if (!ok) throw new Error(`Sin opción de menú: ${selector}`);
      await sleep(80);
    }
  };
  const shot = async (name) => {
    const { result } = await send("Page.captureScreenshot", { format: "png" });
    writeFileSync(`${dir}/${name}.png`, Buffer.from(result.data, "base64"));
  };
  const assert = (condition, message) => {
    if (!condition) throw new Error(`Falló: ${message}`);
    console.log(`  ok: ${message}`);
  };

  await send("Runtime.enable");
  await send("Page.enable");
  // Cambiar de ventana durante la prueba no cierra los menús abiertos.
  await send("Emulation.setFocusEmulationEnabled", { enabled: true });
  await waitFor("libres de");
  await click("Ver lo que más pesa");
  await waitFor("Encontramos", 60000);

  const KEYS = { ArrowDown: 40, ArrowUp: 38, Escape: 27, Tab: 9, Enter: 13, End: 35, Home: 36, Backspace: 8 };
  const press = async (key, modifiers = 0) => {
    const code = KEYS[key] ?? key.toUpperCase().charCodeAt(0);
    const base = { key, code: KEYS[key] ? key : /\d/.test(key) ? `Digit${key}` : `Key${key.toUpperCase()}`, windowsVirtualKeyCode: code, modifiers };
    await send("Input.dispatchKeyEvent", { type: "keyDown", ...base, ...(key === "Enter" ? { text: "\r" } : {}) });
    await send("Input.dispatchKeyEvent", { type: "keyUp", ...base });
    await sleep(120);
  };
  const CTRL = 2;
  const SHIFT = 8;
  const focused = () => evaluate("document.activeElement?.dataset.menuId ?? document.activeElement?.dataset.menuOpen ?? document.activeElement?.innerText ?? ''");
  const count = (selector) => evaluate(`document.querySelectorAll(${JSON.stringify(selector)}).length`);
  const currentTab = () => evaluate("document.querySelector('nav [aria-current=page]')?.innerText");
  const path = () => evaluate("document.querySelector('nav[data-path]')?.dataset.path");
  // El menú entero dentro de la ventana.
  const menuFits = () => evaluate("(() => { const r = document.querySelector('[role=menu]').getBoundingClientRect(); return r.left >= 0 && r.top >= 0 && r.right <= innerWidth && r.bottom <= innerHeight; })()");

  await pick("lang", "lang-es");
  await pick("view", "view-simple");
  await sleep(200);
  await shot("m1-simple");

  // Menú de ajustes con teclado.
  await evaluate("document.querySelector('[data-menu-open=settings]').focus()");
  await press("Enter");
  assert((await focused()) === "view", "al abrir, el foco va a la primera opción");
  assert(await menuFits(), "el menú de ajustes cabe en la ventana");
  await press("Enter");
  assert((await count("[role=menuitemradio]")) === 2, "Vista se abre ahí mismo con sus dos opciones");
  await shot("m2-ajustes");
  await press("ArrowDown");
  assert((await focused()) === "view-simple", "la flecha entra a las opciones");
  await press("End");
  await press("Home");
  assert((await focused()) === "view", "Fin e Inicio saltan a los extremos");
  await press("Escape");
  assert((await count("[role=menu]")) === 0 && (await focused()) === "settings", "Escape cierra y devuelve el foco al botón");
  await evaluate("document.querySelector('[data-menu-open=settings]').click()");
  await sleep(100);
  await evaluate("document.querySelector('[data-menu-open=settings]').click()");
  await sleep(100);
  assert((await count("[role=menu]")) === 0, "un segundo clic en el botón lo cierra");

  await pick("view", "view-advanced");
  await sleep(300);
  await shot("m3-avanzada");
  const nav = await text();
  assert(["Entender", "Limpiar", "Sistema", "Qué creció", "Basura dev"].every((label) => nav.includes(label)), "la avanzada agrupa sus secciones");

  // Atajos.
  await press("1", CTRL);
  assert((await currentTab()) === "Mapa", "Ctrl+1 abre la primera sección");
  await press("2", CTRL);
  assert((await currentTab()) === "Explorar", "Ctrl+2 abre la segunda");
  const enter = (name) => evaluate(`[...document.querySelectorAll('li[class*=items-start] button')].find(x => x.innerText.includes(${JSON.stringify(name)})).click()`);
  await enter("proyecto");
  await sleep(300);
  await enter("node_modules");
  await sleep(300);
  assert((await path()) === join(root, "proyecto", "node_modules"), "Explorar entra a la carpeta");
  await shot("m4-migas");
  await press("1", CTRL);
  await sleep(300);
  assert((await path()) === join(root, "proyecto", "node_modules"), "el Mapa conserva la carpeta de Explorar");
  await press("Backspace");
  await sleep(200);
  assert((await path()) === join(root, "proyecto"), "Retroceso sube una carpeta");
  await press("2", CTRL);
  await sleep(300);

  // Clic derecho en una fila.
  const at = await evaluate("(() => { const r = [...document.querySelectorAll('li[class*=items-start]')].find(x => x.innerText.includes('node_modules')).getBoundingClientRect(); return { x: r.x + 200, y: r.y + 10 }; })()");
  for (const type of ["mousePressed", "mouseReleased"]) await send("Input.dispatchMouseEvent", { type, ...at, button: "right", clickCount: 1 });
  await sleep(150);
  const row = await evaluate("document.querySelector('[role=menu]')?.innerText ?? ''");
  assert(row.includes("Copiar ruta") && row.includes("Seleccionar para limpiar"), "el clic derecho abre el menú de la fila");
  assert(!row.includes("Ver en Explorar"), "dentro de Explorar no se ofrece ir a Explorar");
  assert(await menuFits(), "el menú de la fila cabe en la ventana");
  await shot("m5-fila");
  // El portapapeles es del usuario: se intercepta la petición y no se escribe.
  await evaluate("(() => { const real = window.fetch; window.fetch = (...args) => { const body = String(args[1]?.body ?? ''); if (body.includes('node_modules')) { window.fetch = real; window.copied = body; return Promise.resolve(new Response('', { status: 200 })); } return real(...args); }; })()");
  await click("Copiar ruta");
  await sleep(300);
  assert((await evaluate("window.copied ?? ''")).includes("node_modules"), "Copiar ruta manda la ruta de esa fila");
  assert((await text()).includes("Ruta copiada"), "copiar avisa que se copió");
  await shot("m6-aviso");

  // Seleccionar desde el menú, y volver a escanear pregunta por esa selección.
  await evaluate("[...document.querySelectorAll('li[class*=items-start]')].find(x => x.innerText.includes('node_modules')).querySelector('[aria-haspopup=menu]').click()");
  await sleep(100);
  await click("Seleccionar para limpiar");
  await waitFor("1 seleccionados");
  await evaluate("[...document.querySelectorAll('button')].find(x => x.innerText.trim() === 'Volver a escanear').focus()");
  await press("Enter");
  await waitFor("¿Volver a escanear?");
  assert((await focused()) === "Cancelar", "el diálogo empieza en Cancelar");
  await press("Tab");
  await press("Tab");
  assert((await focused()) === "Cancelar", "Tab no sale del diálogo");
  await press("Tab", SHIFT);
  assert((await focused()) === "Volver a escanear", "Mayús+Tab da la vuelta");
  await shot("m7-volver");
  await press("1", CTRL);
  assert((await currentTab()) === "Explorar", "con un diálogo abierto, los atajos no hacen nada");
  await press("Escape");
  assert((await count("[role=dialog]")) === 0 && (await focused()) === "Volver a escanear", "Escape cierra el diálogo y devuelve el foco");
  assert(!(await evaluate("document.getElementById('app').inert")), "al cerrar, la app vuelve a responder");
  await click("Limpiar…");
  await waitFor("¿Limpiar");
  await press("Escape");
  assert((await count("[role=dialog]")) === 0, "Escape cierra la confirmación de limpieza");
  await click("Quitar selección");

  // Filtros a la vista.
  await press("f", CTRL);
  await sleep(200);
  assert(await evaluate("document.activeElement?.type === 'search'"), "Ctrl+F pone el cursor en Buscar");
  await press("Backspace");
  await press("1", CTRL);
  assert((await currentTab()) === "Buscar", "escribiendo, Ctrl+1 no cambia de sección");
  await evaluate("document.querySelector('details').open = true");
  await click(".txt");
  await sleep(100);
  await evaluate("document.querySelector('details').open = false");
  await sleep(300);
  assert((await text()).includes("Filtros (1)"), "el panel cerrado cuenta los filtros");
  await shot("m8-filtros");
  await evaluate(`document.querySelector('button[aria-label="Quitar filtro: .txt"]').click()`);
  await sleep(200);
  assert(!(await text()).includes("Filtros (1)"), "la ✕ quita el filtro");

  // Inglés y ventana ancha.
  await pick("lang", "lang-en");
  await sleep(200);
  await shot("m9-ingles");
  await send("Emulation.setDeviceMetricsOverride", { width: 1920, height: 1000, deviceScaleFactor: 1, mobile: false });
  await sleep(400);
  await press("Escape");
  await evaluate("[...document.querySelectorAll('nav button')].find(x => x.innerText === 'Map').click()");
  await sleep(500);
  await shot("m10-ancha");
  await send("Emulation.clearDeviceMetricsOverride");
  await pick("lang", "lang-es");

  assert(errors.length === 0, `sin errores de consola: ${errors}`);
  ws.close();
} catch (err) {
  console.error("FALLO:", err.message);
  code = 1;
} finally {
  app.kill();
  await sleep(500);
  try { rmSync(root, { recursive: true, force: true }); } catch {}
}
process.exit(code);
