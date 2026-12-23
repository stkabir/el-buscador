// Prueba la pestaña de rendimiento (v2) en la app real, escaneando solo una
// carpeta temporal. Nada se aplica: los diálogos se cancelan siempre.
// Uso: node scripts/e2e-performance.mjs <carpeta de capturas> <e2e.exe>
import { spawn } from "node:child_process";
import { closeSync, mkdirSync, mkdtempSync, openSync, rmSync, writeFileSync, writeSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const [dir, exe] = process.argv.slice(2);
const port = Number(process.env.EL_BUSCADOR_E2E_PORT ?? 9333);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const root = mkdtempSync(join(tmpdir(), "el-buscador-e2e-perf-"));
const put = (rel, content) => {
	const path = join(root, rel);
	mkdirSync(join(path, ".."), { recursive: true });
	writeFileSync(path, content);
	return path;
};
put("proyecto/index.js", "console.log('hola')\n");

// Archivos que disparan los consejos con datos: puntos de restauración e índice
// de búsqueda. Son bloques de ceros reales, para que el escáner vea su espacio.
const bigFile = (rel, gib) => {
	const path = put(rel, "");
	const handle = openSync(path, "r+");
	const chunk = Buffer.alloc(4 * 1024 * 1024);
	for (let written = 0; written < gib * 1024 ** 3; written += chunk.length) {
		writeSync(handle, chunk);
	}
	closeSync(handle);
};
bigFile("System Volume Information/sombra.bin", 3);
bigFile("ProgramData/Microsoft/Search/Data/Applications/Windows/Windows.edb", 1);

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

	// Vista simple: la tarjeta de rendimiento abre los ajustes sin lo cosmético.
	await pick("view", "view-simple");
	await click("Ver los ajustes");
	await sleep(300);
	const simplePerf = await text();
	assert(!simplePerf.includes("Desactivar las animaciones"), "en simple no se ofrecen los ajustes de apariencia");
	assert(simplePerf.includes("limpiadores de RAM"), "los mitos se quedan en simple");
	await pick("view", "view-advanced");

	await click("Rendimiento");
	await waitFor("Desactivar la transparencia");
	await sleep(300);
	await shot("p1-rendimiento");
	const perf = await text();
	assert(perf.includes("Revisar"), "hay sugerencias con semáforo Revisar");
	assert(perf.includes("Seguro"), "hay sugerencias con semáforo Seguro");
	assert(perf.includes("Desactivar las animaciones"), "las animaciones están en la lista");
	assert(perf.includes("No apagues la memoria virtual"), "el mito del pagefile va con su explicación");
	assert(perf.includes("No uses limpiadores de RAM"), "el mito de los limpiadores de RAM va al final");

	// Avanzadas con datos del fixture: sombras e índice de búsqueda.
	await evaluate(`(() => { const d = [...document.querySelectorAll('details')].find(x => x.offsetParent !== null); if (!d) return false; d.open = true; return true; })()`);
	await waitFor("puntos de restauración");
	const advanced = await text();
	assert(advanced.includes("vssadmin"), "el detalle de sombras trae su comando oficial");
	assert(advanced.includes("índice de búsqueda"), "aconseja sobre el índice de búsqueda");
	await sleep(200);
	await shot("p2-avanzadas");

	// Confirmación: se abre y se cancela; nada cambia.
	await click("Aplicar");
	await waitFor("Se cambia este ajuste");
	await sleep(200);
	await shot("p3-confirmar");
	await click("Cancelar");
	await sleep(300);
	assert(!(await text()).includes("Se cambia este ajuste"), "cancelar cierra el diálogo");
	assert((await text()).includes("Aplicar"), "sin aplicar nada, el botón sigue disponible");

	// Apps de inicio: la fila siempre está si hay entradas, y el interruptor
	// también pide confirmación.
	const toggled = await evaluate(`(() => { const list = [...document.querySelectorAll('input[type=checkbox]')].filter(x => x.offsetParent !== null); return list.length; })()`);
	assert(toggled > 0, "la lista de apps de inicio está con sus interruptores");
	const before = await evaluate(`(() => { const c = [...document.querySelectorAll('input[type=checkbox]')].find(x => x.offsetParent !== null && !x.disabled); if (!c) return null; const was = c.checked; c.click(); return was; })()`);
	if (before !== null) {
		const needle = before ? "Dar de baja" : "Habilitar";
		await waitFor(needle, 5000);
		await click("Cancelar");
		await sleep(300);
		assert(!(await text()).includes(needle), "cancelar no toca la app de inicio");
	}

	// Inglés.
	await pick("lang", "lang-en");
	await waitFor("Performance");
	await waitFor("Don't use RAM cleaners");
	await sleep(200);
	await shot("p4-ingles");
	await pick("lang", "lang-es");
	await waitFor("Desactivar la transparencia");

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
