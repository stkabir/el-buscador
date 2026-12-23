// Prueba "Fotos similares" en la app real, escaneando solo una carpeta temporal
// con imágenes generadas. Nada se limpia: la confirmación se cancela siempre.
// Uso: node scripts/e2e-photos.mjs <carpeta de capturas> <e2e.exe>
import { spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const [dir, exe] = process.argv.slice(2);
const port = Number(process.env.EL_BUSCADOR_E2E_PORT ?? 9333);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const root = mkdtempSync(join(tmpdir(), "el-buscador-e2e-photos-"));
const mkdirp = (rel) => {
	mkdirSync(join(root, rel, ".."), { recursive: true });
	return join(root, rel);
};

let code = 0;
const app = spawn(exe, [], { stdio: "ignore", env: { ...process.env, EL_BUSCADOR_E2E_ROOT: root } });
try {
	// PNG generator (async por el import dinámico de zlib). El ruido hace que el
	// PNG pese más del mínimo, y como ambas copias usan la misma semilla, las
	// huellas salen idénticas.
	const makePng = async (rel, width, height, tone, seed, vertical) => {
		mkdirSync(join(root, rel, ".."), { recursive: true });
		const path = join(root, rel);
		const zlib = await import("node:zlib");
		const stride = width * 3 + 1;
		const raw = Buffer.alloc(stride * height);
		let state = seed >>> 0 || 1;
		const nextNoise = () => {
			state ^= state << 13; state >>>= 0;
			state ^= state >>> 17;
			state ^= state << 5; state >>>= 0;
			return state % 64;
		};
		for (let y = 0; y < height; y++) {
			raw[y * stride] = 0;
			for (let x = 0; x < width; x++) {
				const at = y * stride + 1 + x * 3;
				const noise = nextNoise();
				raw[at] = tone + noise;
				raw[at + 1] = Math.floor(((vertical ? y : x) * 255) / (vertical ? height : width));
				raw[at + 2] = 60 + noise;
			}
		}
		const crcTable = (() => {
			const table = [];
			for (let n = 0; n < 256; n++) {
				let c = n;
				for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
				table[n] = c >>> 0;
			}
			return table;
		})();
		const crc32 = (buf) => {
			let c = 0xffffffff;
			for (const byte of buf) c = crcTable[(c ^ byte) & 0xff] ^ (c >>> 8);
			return (c ^ 0xffffffff) >>> 0;
		};
		const chunk = (type, data) => {
			const head = Buffer.alloc(4);
			head.writeUInt32BE(data.length);
			const body = Buffer.concat([Buffer.from(type), data]);
			const crc = Buffer.alloc(4);
			crc.writeUInt32BE(crc32(body));
			return Buffer.concat([head, body, crc]);
		};
		const ihdr = Buffer.alloc(13);
		ihdr.writeUInt32BE(width, 0);
		ihdr.writeUInt32BE(height, 4);
		ihdr[8] = 8;
		ihdr[9] = 2;
		writeFileSync(path, Buffer.concat([
			Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
			chunk("IHDR", ihdr),
			chunk("IDAT", zlib.deflateSync(raw, { level: 9 })),
			chunk("IEND", Buffer.alloc(0)),
		]));
		return path;
	};

	await makePng("fotos/original.png", 400, 300, 120, 7, false);
	await makePng("respaldo/copia.png", 400, 300, 120, 7, false); // parecida: mismo degradado y ruido
	await makePng("otra/distinta.png", 400, 300, 20, 991, true); // degradado vertical: distinta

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
	// clickEither acepta varias etiquetas: el idioma quedó guardado de la corrida
	// anterior y la misma pantalla puede estar en español o en inglés.
	const clickEither = async (...labels) => {
		for (const label of labels) {
			const ok = await evaluate(`(() => { const b = [...document.querySelectorAll('button')].filter(x => x.offsetParent !== null && x.innerText.trim().startsWith(${JSON.stringify(label)})).pop(); if (!b) return false; b.click(); return true; })()`);
			if (ok) return;
		}
		throw new Error(`Sin botón: ${labels.join("/")}. Pantalla: ${(await text()).slice(0, 500)}`);
	};
	const waitFor = async (needle, ms = 20000) => {
		const start = Date.now();
		while (Date.now() - start < ms) {
			if ((await text()).includes(needle)) return;
			await sleep(100);
		}
		throw new Error(`Timeout: ${needle}. Pantalla: ${(await text()).slice(0, 600)}`);
	};
	const waitFor2 = async (needles, ms = 20000) => {
		const start = Date.now();
		while (Date.now() - start < ms) {
			const body = await text();
			if (needles.some((needle) => body.includes(needle))) return;
			await sleep(100);
		}
		throw new Error(`Timeout: ${needles.join("/")}. Pantalla: ${(await text()).slice(0, 600)}`);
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
	// El idioma quedó guardado de la corrida anterior: se espera en cualquiera.
	await waitFor2(["libres de", "free of"], 60000);
	await clickEither("Ver lo que más pesa", "See what's taking up space");
	await waitFor2(["Encontramos", "We found"], 60000);
	await pick("view", "view-advanced");

	await clickEither("Fotos similares", "Similar photos");
	await waitFor2(["Buscar fotos parecidas", "Find similar photos"]);
	await sleep(200);
	await shot("ph1-intro");
	await clickEither("Buscar fotos parecidas", "Find similar photos");
	await waitFor2(["Puedes recuperar hasta", "You can recover up to"], 30000);
	await sleep(300);
	await shot("ph2-grupos");
	const groups = await text();
	assert(/fotos parecidas|similar photos/i.test(groups), "encuentra el grupo de fotos parecidas");
	assert(!groups.includes("distinta.png"), "la foto distinta no se mete al grupo");

	// El mosaico trae miniaturas de verdad; la lista no.
	const thumbs = await evaluate("document.querySelectorAll('img').length");
	assert(thumbs >= 2, "el mosaico muestra miniaturas");
	await clickEither("Lista", "List");
	await sleep(300);
	assert((await evaluate("document.querySelectorAll('img').length")) === 0, "la lista no usa miniaturas");
	await clickEither("Mosaico", "Grid");
	await sleep(300);

	// Marca la conservación y pide confirmar; se cancela: nada se toca.
	const radios = await evaluate(`(() => { const r = [...document.querySelectorAll('input[type=radio]')].filter(x => x.offsetParent !== null); if (!r.length) return false; r[r.length - 1].click(); return true; })()`);
	assert(radios, "se puede marcar cuál conservar");
	await sleep(400);
	await waitFor2(["seleccionadas", "selected"], 5000);
	await clickEither("Limpiar…", "Clean…");
	await waitFor2(["¿Limpiar", "Clean"], 10000);
	await sleep(200);
	await shot("ph3-confirmar");
	await clickEither("Cancelar", "Cancel");
	await sleep(300);
	assert(!(await text()).includes("photos-clean-title"), "cancelar cierra el diálogo sin limpiar");

	// Inglés.
	await pick("lang", "lang-en");
	await waitFor2(["Kept", "Se conserva"], 10000);
	await sleep(200);
	await shot("ph4-ingles");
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
