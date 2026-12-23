// Prueba la búsqueda por nombre y por contenido en la app real, escaneando solo una
// carpeta temporal. Uso: node scripts/e2e-search.mjs <carpeta de capturas> <e2e.exe>
import { spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const [dir, exe] = process.argv.slice(2);
const port = Number(process.env.EL_BUSCADOR_E2E_PORT ?? 9333);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const root = mkdtempSync(join(tmpdir(), "el-buscador-e2e-search-"));
const put = (rel, content) => {
  const path = join(root, rel);
  mkdirSync(join(path, ".."), { recursive: true });
  writeFileSync(path, content);
  return path;
};

// Por nombre: una carpeta y un archivo con "factura" en el nombre, y uno que solo
// lo tiene en el contenido.
const folder = put("facturas/factura-azul.txt", "factura azul\n");
const contentOnly = put("notas.txt", "la factura de marzo\notra cosa\n");
// Por contenido: el texto está después del primer bloque de 1 MB, para que cruce
// la frontera del bloque de lectura.
const buried = "palabra escondida";
const long = put("diario.log", "a".repeat(1200 * 1024) + buried + "\n");
// Binario: con bytes nulos, para el salto cuando se busca en cualquier archivo.
const binary = put("imagen.dat", Buffer.concat([Buffer.from("MZ"), Buffer.alloc(64, 0)]));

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
  // Las pestañas se clican con coincidencia exacta: las tarjetas de la vista
  // simple comparten prefijo con ellas ("Buscar" y "Buscar fotos parecidas").
  const clickExact = async (label) => {
    const ok = await evaluate(`(() => { const b = [...document.querySelectorAll('button')].find(x => x.offsetParent !== null && x.innerText.trim() === ${JSON.stringify(label)}); if (!b) return false; b.click(); return true; })()`);
    if (!ok) throw new Error(`Sin botón exacto: ${label}. Pantalla: ${(await text()).slice(0, 500)}`);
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
  // Escribe en el cuadro de búsqueda visible.
  const type = async (value) => {
    const ok = await evaluate(`(() => { const input = [...document.querySelectorAll('input[type=search]')].find(x => x.offsetParent !== null); if (!input) return false; const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set; setter.call(input, ${JSON.stringify(value)}); input.dispatchEvent(new Event('input', { bubbles: true })); return true; })()`);
    if (!ok) throw new Error("Sin cuadro de búsqueda");
  };

  await send("Runtime.enable");
  await send("Page.enable");
  // Cambiar de ventana durante la prueba no cierra los menús abiertos.
  await send("Emulation.setFocusEmulationEnabled", { enabled: true });
  await waitFor("libres de");
  await click("Ver lo que más pesa");
  await waitFor("Encontramos", 60000);

  // En simple, Buscar solo busca por nombre; el contenido es de la vista avanzada.
  // La vista queda guardada entre corridas, así que se fuerza simple primero.
  await pick("view", "view-simple");
  await clickExact("Buscar");
  await sleep(200);
  assert(!(await text()).includes("Por contenido"), "en simple no se busca dentro del contenido");
  await pick("view", "view-advanced");

  await clickExact("Buscar");
  await waitFor("Por nombre");
  await sleep(200);
  await shot("s1-vacia");
  assert((await text()).includes("Escribe para buscar"), "sin escribir, no hay búsqueda");

  // Búsqueda por nombre: carpeta y archivo por nombre; el de contenido no aparece.
  await type("factura");
  await waitFor("factura-azul.txt");
  await sleep(300);
  await shot("s2-nombre");
  const names = await text();
  assert(names.includes("2 resultados"), "encuentra la carpeta y el archivo por nombre");
  assert(!names.includes("notas.txt"), "lo que solo está en el contenido no sale por nombre");

  // El filtro de extensión deja solo archivos: la carpeta por nombre sale.
  await evaluate(`(() => { const d = [...document.querySelectorAll('details')].find(x => x.offsetParent !== null); if (!d) return false; d.open = true; return true; })()`);
  await click(".txt");
  await sleep(400);
  const filtered = await text();
  assert(filtered.includes("1 resultado") && !filtered.includes("1 resultados"), "con extensión, solo queda el archivo");

  // El salto abre la carpeta en Explorar y regresa a Buscar.
  await evaluate(`document.querySelector('li button[aria-label^="Opciones de factura-azul.txt"]').click()`);
  await sleep(100);
  await click("Ver en Explorar");
  await waitFor("Subir");
  await sleep(300);
  assert((await evaluate(`document.querySelector('nav[data-path]').dataset.path`)) === join(root, "facturas"), "el salto abre la carpeta del archivo");
  assert((await text()).includes("factura-azul.txt"), "Explorar muestra el contenido de la carpeta");
  await clickExact("Buscar");
  await waitFor("Por nombre");

  // Contenido: el texto está enterrado más allá del primer bloque de 1 MB.
  await click("Por contenido");
  await type(buried);
  await click("Buscar el texto");
  await waitFor("palabra escondida", 30000);
  await sleep(300);
  await shot("s3-contenido");
  const content = await text();
  assert(content.includes("diario.log"), "encuentra el texto en el archivo enterrado");
  assert(content.includes("Línea 1"), "reporta la línea de la coincidencia");
  assert(!content.includes("notas.txt"), "no lista archivos sin coincidencias");

  // En cualquier archivo: el binario se salta por verse binario.
  await evaluate(`(() => { const c = [...document.querySelectorAll('input[type=checkbox]')].find(x => x.offsetParent !== null); c.click(); return true; })()`);
  await click("Buscar el texto");
  // La búsqueda anterior sigue en curso o terminó; espera al aviso de binarios.
  await waitFor("Saltamos 1 archivo que se ve binario", 30000);
  await sleep(200);
  await shot("s4-binarios");
  assert((await text()).includes("diario.log"), "con cualquier tipo, el texto sigue apareciendo");

  // Inglés.
  await pick("lang", "lang-en");
  await waitFor("By name");
  await waitFor("In contents");
  await sleep(200);
  await shot("s5-ingles");
  await pick("lang", "lang-es");
  await waitFor("Por nombre");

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
