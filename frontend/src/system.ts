import { SystemService } from "../bindings/el-buscador";

type Info = Awaited<ReturnType<typeof SystemService.Info>>;

/** En qué sistema corre la app y qué funciones tiene ahí. Se llena antes de pintar. */
export let system: Info = { os: "windows", performance: true, freeUp: true, fastScan: true, selfUpdate: true };

/** La diagonal de las rutas de este sistema. */
export let separator = "\\";

export async function loadSystem() {
  try {
    system = await SystemService.Info();
    separator = system.os === "windows" ? "\\" : "/";
  } catch (err) {
    console.error(err);
  }
}

/** Dos rutas con la misma llave son el mismo archivo. En Linux "A" y "a" son distintos. */
export function pathKey(path: string): string {
  return system.os === "linux" ? path : path.toLowerCase();
}

export function nameOf(path: string): string {
  return path.slice(path.lastIndexOf(separator) + 1) || path;
}

/** La carpeta que contiene path. Un disco de Windows queda como "C:". */
export function folderOf(path: string): string {
  const index = path.lastIndexOf(separator);
  if (index === 0 && separator === "/") return "/";
  return index > 0 ? path.slice(0, index) : path;
}

/** Indica si path está dentro de folder, sin contar a la propia carpeta. */
export function isInside(path: string, folder: string): boolean {
  const prefix = folder.endsWith(separator) ? folder : `${folder}${separator}`;
  return pathKey(path).startsWith(pathKey(prefix));
}
