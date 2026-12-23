// Prueba "Qué creció": escanea un fixture, lo cambia, re-escanea desde la UI y
// comprueba que la comparación aparece. Solo lee.
// Uso: node scripts/e2e-growth.mjs <carpeta de capturas> <e2e.exe>
import { spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const [dir, exe] = process.argv.slice(2);
const port = Number(process.env.EL_BUSCADOR_E2E_PORT ?? 9333);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const MB = 1024 * 1024;

const root = mkdtempSync(join(tmpdir(), "el-buscador-e2e-growth-"));
const put = (rel, size) => {
	const path = join(root, rel);
	mkdirSync(join(path, ".."), { recursive: true });
	writeFileSync(path, Buffer.alloc(size, 1));
	return path;
};
put("proyecto/index.js", 256);
const grew = put("respaldos/video.mp4", 5 * MB);
put("fotos/retrato.jpg", 2 * MB);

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
	await pick("view", "view-advanced");

	// Sin escaneo anterior, la sección lo explica en vez de comparar.
	await click("Qué creció");
	await waitFor("Vuelve a escanear para ver");

	// Cambia el fixture: video.mp4 crece, retrato.jpg se va y llega grande.zip.
	const append = (path, size) => {
		const data = Buffer.alloc(size, 2);
		writeFileSync(path, data, { flag: "a" });
	};
	append(grew, 3 * MB);
	rmSync(join(root, "fotos", "retrato.jpg"));
	const fresh = put("descargas/grande.zip", 4 * MB);

	await click("Volver a escanear");
	await waitFor("Encontramos", 60000);
	await waitFor("Qué creció");
	await sleep(400);
	await click("Qué creció");
	await waitFor("Tu disco creció", 20000);
	await sleep(300);
	await shot("g1-crecio");
	const growth = await text();
	assert(growth.includes("video.mp4") && growth.includes("Creció"), "el video que creció aparece");
	assert(growth.includes("grande.zip") && growth.includes("Nuevo"), "el archivo nuevo aparece");
	assert(growth.includes("retrato.jpg") && growth.includes("Se fue"), "lo que se fue aparece");
	assert(!growth.includes("index.js"), "lo que no cambió no aparece");

	// Inglés.
	await pick("lang", "lang-en");
	await waitFor("What grew");
	await waitFor("Your disk grew", 20000);
	await sleep(200);
	await shot("g2-ingles");
	await pick("lang", "lang-es");
	await waitFor("Qué creció");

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
