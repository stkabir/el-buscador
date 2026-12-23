// Publica una versión: sube la etiqueta y GitHub Actions compila y crea el release
// (.github/workflows/release.yml). El texto de la etiqueta son las novedades.
// Uso: pnpm release 1.2.3 "Qué cambió en esta versión"
import { execFileSync, spawnSync } from "node:child_process";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

const REPO = "stkabir/el-buscador";
const USAGE = 'pnpm release 1.2.3 "Qué cambió en esta versión"';
const root = join(import.meta.dirname, "..");

function fail(message) {
  console.error(`\n${message}`);
  process.exit(1);
}

function git(...args) {
  try {
    return execFileSync("git", args, { cwd: root, encoding: "utf8" }).trim();
  } catch {
    fail(`Falló: git ${args.join(" ")}`);
  }
}

// La versión no vive en ningún archivo: el workflow la toma de la etiqueta.
const [version = "", ...words] = process.argv.slice(2);
const notes = words.join(" ").trim();
if (!/^\d+\.\d+\.\d+$/.test(version) || !notes) fail(`Indica la versión y las novedades: ${USAGE}`);
const tag = `v${version}`;

if (git("status", "--porcelain")) fail("Hay cambios sin confirmar. Haz el commit antes de publicar.");

git("fetch", "origin", "main", "--tags");
if (git("rev-parse", "HEAD") !== git("rev-parse", "origin/main")) {
  fail("Tu commit no es el último de origin/main. Sincroniza main (git pull / git push) antes de publicar.");
}
const last = git("tag", "--list", "v*", "--sort=-version:refname").split("\n")[0];
const parts = (text) => text.replace("v", "").split(".").map(Number);
const [a, b] = [parts(tag), parts(last || "v0.0.0")];
// El actualizador ignora una versión que no sea mayor.
if ((a[0] - b[0] || a[1] - b[1] || a[2] - b[2]) <= 0) fail(`La versión debe ser mayor que la última publicada (${last}).`);
if (spawnSync("gh", ["auth", "status"], { stdio: "ignore" }).status !== 0) {
  fail("GitHub CLI no está listo. Ejecuta: gh auth login");
}

// verbatim: sin esto, git borraría las líneas de las novedades que empiezan con #.
git("tag", "--annotate", "--cleanup=verbatim", "--message", notes, tag);
if (spawnSync("git", ["push", "origin", `refs/tags/${tag}`], { cwd: root, stdio: "inherit" }).status !== 0) {
  git("tag", "--delete", tag);
  fail(`No se pudo subir la etiqueta ${tag}. No se publicó nada.`);
}
console.log(`\nEtiqueta ${tag} publicada. GitHub está compilando; puedes salir con Ctrl+C sin detenerlo.`);

function findRun() {
  const list = spawnSync(
    "gh",
    ["run", "list", "--repo", REPO, "--workflow", "release.yml", "--branch", tag, "--limit", "1", "--json", "databaseId", "--jq", ".[0].databaseId // empty"],
    { encoding: "utf8" },
  );
  return list.stdout?.trim();
}

// El workflow tarda unos segundos en aparecer.
let run = findRun();
for (let attempt = 0; !run && attempt < 10; attempt++) {
  await sleep(3000);
  run = findRun();
}
if (!run) fail(`No se encontró el workflow. Revísalo en https://github.com/${REPO}/actions`);

const watch = spawnSync("gh", ["run", "watch", run, "--repo", REPO, "--exit-status", "--interval", "15"], { stdio: "inherit" });
if (watch.status !== 0) {
  fail(`El workflow falló o se perdió la conexión: https://github.com/${REPO}/actions/runs/${run}\nPara reintentarlo: gh run rerun ${run} --failed --repo ${REPO}`);
}
console.log(`\nPublicado: https://github.com/${REPO}/releases/tag/${tag}`);
