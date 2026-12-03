import type { ComponentChildren } from "preact";
import { useEffect, useState } from "preact/hooks";
import { focusRing } from "./cleanup";
import { useI18n } from "./i18n";

// Modos de vista para las listas: la plana de siempre, junta por carpeta o
// junta por tipo de archivo. Cada pestaña recuerda la última que se usó.
export type ViewMode = "list" | "folders" | "types";

const VIEW_KEY = "el-buscador-view-";

/** Segundos desde que el contador se montó, uno por segundo: el reloj que
    acompaña a toda pantalla de progreso. */
export function useElapsed(): number {
  const [seconds, setSeconds] = useState(0);
  useEffect(() => {
    const timer = setInterval(() => setSeconds((current) => current + 1), 1000);
    return () => clearInterval(timer);
  }, []);
  return seconds;
}

/** El tiempo en formato corto: "12 s", "2 min 5 s". */
export function elapsedText(seconds: number): string {
  if (seconds < 60) return `${seconds} s`;
  const minutes = Math.floor(seconds / 60);
  const rest = seconds % 60;
  return `${minutes} min ${rest} s`;
}

/** Anillo giratorio para las pantallas de progreso; sin librerías. */
export function Spinner(props: { class?: string }) {
  return (
    <span
      class={`inline-block h-8 w-8 shrink-0 animate-spin rounded-full border-2 border-gray-700 border-t-emerald-400 ${props.class ?? ""}`}
      aria-hidden="true"
    />
  );
}

/** Valor persistido por llave; se recuerda aunque cambie el modo de la app. */
export function useStoredView<T extends string>(key: string, fallback: T): [T, (next: T) => void] {
  const [value, setValue] = useState<T>(() => {
    try {
      const saved = localStorage.getItem(VIEW_KEY + key);
      if (saved) return saved as T;
    } catch {
      // Sin almacenamiento se usa el default de la pestaña.
    }
    return fallback;
  });
  function set(next: T) {
    setValue(next);
    try {
      localStorage.setItem(VIEW_KEY + key, next);
    } catch {
      // Solo se pierde recordar la vista para la próxima vez.
    }
  }
  return [value, set];
}

/** Control segmentado compartido: el mismo estilo del conmutador Simple/Avanzada. */
export function Segmented<T extends string>(props: {
  label: string;
  value: T;
  options: { id: T; label: string; hint?: string }[];
  onChange: (next: T) => void;
}) {
  return (
    <div class="flex rounded-lg border border-gray-700 p-0.5" role="group" aria-label={props.label}>
      {props.options.map((option) => (
        <button
          key={option.id}
          type="button"
          title={option.hint}
          aria-pressed={props.value === option.id}
          onClick={() => props.onChange(option.id)}
          class={`cursor-pointer rounded-md px-2.5 py-1.5 text-sm focus-visible:outline-2 focus-visible:outline-emerald-300 ${
            props.value === option.id ? "bg-gray-800 text-white" : "text-gray-400 hover:text-gray-200"
          }`}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}

/** Barra de modos de vista para las pestañas de listas. */
export function ViewToggle(props: { value: ViewMode; modes: ViewMode[]; onChange: (next: ViewMode) => void }) {
  const { t } = useI18n();
  const all: { id: ViewMode; label: string; hint: string }[] = [
    { id: "list", label: t.viewList, hint: t.viewListHint },
    { id: "folders", label: t.viewFolders, hint: t.viewFoldersHint },
    { id: "types", label: t.viewTypes, hint: t.viewTypesHint },
  ];
  const options = all.filter((option) => props.modes.includes(option.id));
  return <Segmented label={t.viewsLabel} value={props.value} options={options} onChange={props.onChange} />;
}

export type EntryGroup<E> = { key: string; label: string; path: string; entries: E[]; total: number };

function nameOf(path: string): string {
  return path.slice(path.lastIndexOf("\\") + 1);
}

export function folderOf(path: string): string {
  const index = path.lastIndexOf("\\");
  return index > 0 ? path.slice(0, index) : path;
}

/** Junta por carpeta padre, del grupo más pesado al más ligero. */
export function byFolder<E extends { path: string; size: number }>(entries: E[]): EntryGroup<E>[] {
  const map = new Map<string, EntryGroup<E>>();
  for (const entry of entries) {
    const folder = folderOf(entry.path);
    let group = map.get(folder.toLowerCase());
    if (!group) {
      group = { key: folder.toLowerCase(), label: nameOf(folder), path: folder, entries: [], total: 0 };
      map.set(folder.toLowerCase(), group);
    }
    group.entries.push(entry);
    group.total += entry.size;
  }
  return Array.from(map.values()).sort((a, b) => b.total - a.total);
}

// Qué extensión cae en cada tipo. Lo que no cae va a Otros, y las carpetas
// también: su nombre no dice su contenido.
const TYPE_RULES: { key: string; exts: Set<string> }[] = [
  {
    key: "videos",
    exts: new Set(["mp4", "mkv", "avi", "mov", "wmv", "m4v", "webm", "flv", "mpg", "mpeg", "ts", "3gp", "vob"]),
  },
  {
    key: "photos",
    exts: new Set(["jpg", "jpeg", "png", "gif", "webp", "bmp", "tif", "tiff", "heic", "heif", "avif", "svg", "psd", "ai", "cr2", "cr3", "nef", "arw", "dng", "rw2", "orf"]),
  },
  { key: "music", exts: new Set(["mp3", "wav", "flac", "aac", "ogg", "m4a", "wma", "opus", "mid"]) },
  { key: "docs", exts: new Set(["pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "rtf", "odt", "epub", "mobi", "md", "csv"]) },
  { key: "archives", exts: new Set(["zip", "rar", "7z", "tar", "gz", "bz2", "xz", "iso", "cab"]) },
  { key: "installers", exts: new Set(["exe", "msi", "msix", "appx", "bat", "cmd", "scr"]) },
  {
    key: "code",
    exts: new Set(["js", "mjs", "cjs", "ts", "tsx", "jsx", "py", "go", "rs", "rb", "php", "java", "kt", "swift", "c", "cpp", "h", "cs", "json", "xml", "yml", "yaml", "html", "css", "sql", "log", "ini", "cfg", "toml"]),
  },
  { key: "disks", exts: new Set(["vhd", "vhdx", "vmdk", "vdi", "qcow2", "img", "dmg", "wim", "esd"]) },
];

function typeOf(entry: { name: string; isDir?: boolean }, labels: Record<string, string>): string {
  if (entry.isDir) return labels.other;
  const name = entry.name.toLowerCase();
  const dot = name.lastIndexOf(".");
  if (dot <= 0 || dot === name.length - 1) return labels.other;
  const ext = name.slice(dot + 1);
  for (const rule of TYPE_RULES) {
    if (rule.exts.has(ext)) return labels[rule.key];
  }
  return labels.other;
}

/** Junta por tipo de archivo (videos, fotos…), del tipo más pesado al más ligero. */
export function byType<E extends { name: string; path: string; size: number; isDir?: boolean }>(entries: E[]): EntryGroup<E>[] {
  const { t } = useI18n();
  const labels: Record<string, string> = {
    videos: t.catVideos, photos: t.catPhotos, music: t.catMusic, docs: t.catDocs,
    archives: t.catArchives, installers: t.catInstallers, code: t.catCode, disks: t.catDisks, other: t.catOther,
  };
  const map = new Map<string, EntryGroup<E>>();
  for (const entry of entries) {
    const label = typeOf(entry, labels);
    let group = map.get(label);
    if (!group) {
      group = { key: label, label, path: label, entries: [], total: 0 };
      map.set(label, group);
    }
    group.entries.push(entry);
    group.total += entry.size;
  }
  return Array.from(map.values()).sort((a, b) => b.total - a.total);
}

/** Lista de grupos colapsables con su total. Los de carpeta arrancan cerrados
    (pueden ser muchos); los de tipo, abiertos (son pocos y dan la vista general).
    Lo abierto/cerrado se calcula del modo, con el clic del usuario encima: así
    los grupos que llegan después (una búsqueda que aún no responde) quedan bien. */
export function GroupedEntries<E>(props: {
  groups: EntryGroup<E>[];
  countLabel: (n: string, count: number) => string;
  renderRows: (entries: E[]) => ComponentChildren;
  collapsed?: boolean;
  maxGroups?: number;
}) {
  const { t, format } = useI18n();
  const { groups, countLabel, renderRows, collapsed = false, maxGroups = 25 } = props;
  const [toggled, setToggled] = useState<Map<string, boolean>>(() => new Map());
  const [shown, setShown] = useState(maxGroups);
  const isOpen = (key: string) => toggled.get(key) ?? !collapsed;
  const biggest = Math.max(1, ...groups.map((group) => group.total));

  function toggle(key: string) {
    setToggled((current) => {
      const next = new Map(current);
      next.set(key, !isOpen(key));
      return next;
    });
  }

  return (
    <>
      <ul class="divide-y divide-gray-800/70">
        {groups.slice(0, shown).map((group) => {
          const expanded = isOpen(group.key);
          return (
            <li key={group.key}>
              <button
                type="button"
                aria-expanded={expanded}
                title={group.path === group.label ? undefined : group.path}
                onClick={() => toggle(group.key)}
                class={`flex w-full items-baseline gap-4 px-2 py-2 text-left ${focusRing} cursor-pointer rounded hover:bg-gray-800/60`}
              >
                <span class={`shrink-0 text-gray-500 transition-transform ${expanded ? "rotate-90" : ""}`} aria-hidden="true">
                  ›
                </span>
                <span class="min-w-0 flex-1 truncate font-medium" dir="auto">
                  {group.label}
                </span>
                <span class="shrink-0 text-sm text-gray-400">{countLabel(format.number(group.entries.length), group.entries.length)}</span>
                <span class="shrink-0 font-medium tabular-nums">{format.size(group.total)}</span>
              </button>
              <div class="mx-2 mb-1 h-1 overflow-hidden rounded-full bg-gray-800">
                <div class="h-full rounded-full bg-emerald-400/80" style={{ width: `${(group.total / biggest) * 100}%` }} />
              </div>
              {expanded && <div class="pb-2">{renderRows(group.entries)}</div>}
            </li>
          );
        })}
      </ul>
      {groups.length > shown && (
        <button type="button" onClick={() => setShown(shown + maxGroups)} class={`mx-auto my-3 block ${secondaryStyle}`}>
          {t.groupShowMore(format.number(groups.length - shown))}
        </button>
      )}
    </>
  );
}

const secondaryStyle = `cursor-pointer rounded-lg border border-gray-600 px-4 py-2 text-sm text-gray-200 hover:bg-gray-800 ${focusRing}`;
