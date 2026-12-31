import { useI18n } from "./i18n";
import { focusRing, secondaryButton } from "./cleanup";
import { MenuButton } from "./menu";
import { isInside, separator } from "./system";

export type Crumb = { name: string; path: string };

/** Las carpetas desde la raíz escaneada hasta path. */
export function crumbsOf(root: string, path: string): Crumb[] {
  const base = root.endsWith(separator) ? root.slice(0, -1) : root;
  // En Mac y Linux la raíz es "/", que sin la diagonal se queda sin nombre.
  const list: Crumb[] = [{ name: base || root, path: root }];
  if (!isInside(path, root)) return list;
  let current = base;
  for (const name of path.slice(base.length + 1).split(separator).filter(Boolean)) {
    current = `${current}${separator}${name}`;
    list.push({ name, path: current });
  }
  return list;
}

/** La carpeta de arriba, o undefined en la raíz. */
export function parentOf(root: string, path: string): string | undefined {
  return crumbsOf(root, path).at(-2)?.path;
}

// Con más niveles, los de en medio se juntan en un menú.
const MAX_CRUMBS = 5;

/** Dónde estás y cómo volver a cualquier carpeta de arriba. */
export function Breadcrumbs(props: { root: string; path: string; onPath: (path: string) => void; size?: string }) {
  const { root, path, onPath, size } = props;
  const { t } = useI18n();
  const all = crumbsOf(root, path);
  const parent = parentOf(root, path);
  const hidden = all.length > MAX_CRUMBS ? all.slice(1, -3) : [];
  const shown = hidden.length > 0 ? [all[0], ...all.slice(-3)] : all;

  return (
    <div class="flex items-center gap-3 pt-2">
      <button
        type="button"
        disabled={!parent}
        onClick={() => parent && onPath(parent)}
        title={t.upHint}
        aria-keyshortcuts="Backspace"
        class={`${secondaryButton} !px-3 !py-1 disabled:cursor-not-allowed disabled:opacity-40`}
      >
        {t.up}
      </button>
      <nav class="min-w-0 flex-1" aria-label={t.crumbsLabel} title={path} data-path={path}>
        <ol class="flex min-w-0 items-center text-sm">
          {shown.map((crumb, index) => (
            <li key={crumb.path} class={`flex min-w-0 items-center ${index === 0 ? "shrink-0" : ""}`}>
              {index > 0 && (
                <span class="shrink-0 px-0.5 text-gray-600" aria-hidden="true">
                  ›
                </span>
              )}
              {index === 1 && hidden.length > 0 && (
                <>
                  <MenuButton label={t.crumbsMore} class="h-7 w-7" entries={() => hidden.map((item) => ({ id: item.path, label: item.name, action: () => onPath(item.path) }))} />
                  <span class="shrink-0 px-0.5 text-gray-600" aria-hidden="true">
                    ›
                  </span>
                </>
              )}
              {crumb === all[all.length - 1] ? (
                <span class="truncate px-1.5 py-1 font-medium text-gray-100" aria-current="location">
                  {crumb.name}
                </span>
              ) : (
                <button type="button" onClick={() => onPath(crumb.path)} class={`min-w-0 cursor-pointer truncate rounded px-1.5 py-1 text-gray-400 hover:bg-gray-800 hover:text-gray-100 ${focusRing}`}>
                  {crumb.name}
                </button>
              )}
            </li>
          ))}
        </ol>
      </nav>
      {size && <p class="shrink-0 text-sm text-gray-400">{size}</p>}
    </div>
  );
}
