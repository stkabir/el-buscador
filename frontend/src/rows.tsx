import { Clipboard } from "@wailsio/runtime";
import { createContext } from "preact";
import { useContext } from "preact/hooks";
import { CleanupService } from "../bindings/el-buscador";
import type { Advice } from "./advice";
import { useI18n } from "./i18n";
import type { MenuEntry } from "./menu";
import { folderOf as parentFolder, system } from "./system";
import { failToast, showToast } from "./toast";

// Selection es lo marcado para limpiar. Se comparte entre todas las vistas de
// resultados, y removed oculta lo que ya se fue a la papelera.
export const Selection = createContext({
  selected: new Map<string, number>(),
  removed: new Set<string>(),
  toggle: (_path: string, _size: number) => {},
  freeUp: (_path: string) => {},
  explore: (_path: string) => {},
});

export function canClean(advice: Advice | undefined) {
  return !!advice && !advice.manual && (advice.level === "safe" || advice.level === "review");
}

export function folderOf(path: string) {
  const folder = parentFolder(path);
  // La raíz del disco conserva su diagonal: "C:" solo no es una carpeta del índice.
  return folder.endsWith(":") ? `${folder}\\` : folder;
}

export type RowItem = {
  path: string;
  size: number;
  isDir?: boolean;
  advice?: Advice;
  /** Ya no está en el disco: no se puede abrir ni limpiar. */
  gone?: boolean;
  /** La fila ya está en Explorar. */
  exploring?: boolean;
};

/** Las opciones del menú de una fila: solo las que aplican a ese elemento. */
export function useRowMenu() {
  const { t } = useI18n();
  const { selected, toggle, freeUp, explore } = useContext(Selection);

  return (item: RowItem): MenuEntry[] => {
    const { path, size, advice, gone } = item;
    const entries: MenuEntry[] = [];
    if (!gone) {
      entries.push({ id: "reveal", label: t.reveal, icon: "reveal", action: () => void CleanupService.Reveal(path).catch(failToast(t.revealFailed)) });
      if (!item.exploring) {
        entries.push({ id: "explore", label: t.seeInExplore, icon: "explore", action: () => explore(item.isDir ? path : folderOf(path)) });
      }
    }
    entries.push({
      id: "copy",
      label: t.copyPath,
      icon: "copy",
      action: () => void Clipboard.SetText(path).then(() => showToast(t.pathCopied)).catch(failToast(t.copyFailed)),
    });
    if (gone) return entries;
    const cleanup: MenuEntry[] = [];
    if (canClean(advice)) {
      cleanup.push({ id: "select", label: selected.has(path) ? t.unselectAction : t.selectAction, icon: "select", action: () => toggle(path, size) });
    }
    if (system.freeUp && advice?.synced && size > 0) {
      cleanup.push({ id: "free-up", label: t.freeUpAction, icon: "cloud", action: () => freeUp(path) });
    }
    return cleanup.length > 0 ? [...entries, "-", ...cleanup] : entries;
  };
}
