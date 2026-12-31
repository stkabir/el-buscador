import { render, type ComponentChildren } from "preact";
import { useContext, useEffect, useMemo, useRef, useState } from "preact/hooks";
import { CleanupService, DiskService, DuplicateService, PhotosService, ScanService } from "../bindings/el-buscador";
import { AdviceText, LevelChip, type Advice, type AdviceMap } from "./advice";
import { CleanupDialog, FreeUpDialog, RevealButton as RevealIcon, focusRing, primaryButton, secondaryButton } from "./cleanup";
import { Breadcrumbs, parentOf } from "./crumbs";
import { DIALOG_TITLE, Dialog } from "./dialog";
import { Duplicates } from "./duplicates";
import { Growth } from "./growth";
import { DiskMap } from "./map";
import { MenuButton, MenuRow, type MenuEntry } from "./menu";
import { Photos } from "./photos";
import { Performance } from "./performance";
import { Selection, canClean, useRowMenu } from "./rows";
import { Search } from "./search";
import { folderOf, loadSystem, nameOf, pathKey, system } from "./system";
import { ToastHost, failToast } from "./toast";
import { UpdateBar, Updates, VersionNote, useUpdateEntry, useUpdates } from "./update";
import { dictionary, I18n, initialLang, makeFormat, saveLang, useI18n, type Lang } from "./i18n";
import { GroupedEntries, Segmented, Spinner, ViewToggle, byFolder, byType, elapsedText, useElapsed, useStoredView, type ViewMode } from "./views";
import "./style.css";

type Usage = NonNullable<Awaited<ReturnType<typeof DiskService.Drives>>>[number];
type Status = Awaited<ReturnType<typeof ScanService.Status>>;
type Summary = Awaited<ReturnType<typeof ScanService.Summary>>;
type Folder = Awaited<ReturnType<typeof ScanService.Listing>>;
type OldFilesResult = Awaited<ReturnType<typeof ScanService.OldFiles>>;
type Entry = NonNullable<Summary["topFiles"]>[number];
type Finding = NonNullable<Summary["dev"]["findings"]>[number];
type Tab = "recover" | "files" | "dirs" | "growth" | "map" | "dev" | "dups" | "photos" | "search" | "perf" | "explore";

const POLL_MS = 250;
const GB = 1024 ** 3;

// La vista simple es la de siempre para quien no quiere más: tarjetas de
// recuperación, mapa, buscar y explorar. La avanzada muestra todas las pestañas.
type Mode = "simple" | "advanced";
const MODE_KEY = "el-buscador-mode";
const SIMPLE_TABS: Tab[] = ["recover", "map", "search", "explore"];

function initialMode(): Mode {
  try {
    const saved = localStorage.getItem(MODE_KEY);
    if (saved === "simple" || saved === "advanced") return saved;
  } catch {
    // Sin almacenamiento se empieza en simple, que es la vista para todos.
  }
  return "simple";
}

/** Cómo se nombra un disco: "D:" en Windows y el nombre de su carpeta en Mac y Linux. */
function driveName(drive: string): string {
  return drive === "/" ? "" : nameOf(drive);
}

function failedStatus(err: unknown): Status {
  return {
    state: "failed",
    error: String(err),
    progress: { files: 0, dirs: 0, size: 0, current: "", phase: "", bytesRead: 0, bytesTotal: 0 },
  };
}

function App() {
  const [lang, setLang] = useState<Lang>(initialLang);
  const [drives, setDrives] = useState<Usage[] | null>(null);
  const [drive, setDrive] = useState("");
  const [usageFailed, setUsageFailed] = useState(false);
  const [status, setStatus] = useState<Status | null>(null);
  const [summary, setSummary] = useState<Summary | null>(null);

  const i18n = useMemo(
    () => ({
      lang,
      t: dictionary(lang),
      format: makeFormat(lang),
      setLang(next: Lang) {
        saveLang(next);
        setLang(next);
      },
    }),
    [lang],
  );

  const updates = useUpdates(i18n.t);

  useEffect(() => {
    document.documentElement.lang = lang;
  }, [lang]);

  useEffect(() => {
    DiskService.Drives()
      .then((next) => {
        setDrives(next ?? []);
        if (!next || next.length === 0) setUsageFailed(true);
      })
      .catch((err) => {
        console.error(err);
        setUsageFailed(true);
      });
  }, [summary]);

  // El del sistema, hasta que se elija otro.
  const usage = drives?.find((item) => item.drive === drive) ?? drives?.[0] ?? null;

  const running = status?.state === "scanning" || status?.state === "analyzing";
  useEffect(() => {
    if (!running) return;
    const timer = setInterval(async () => {
      try {
        const next = await ScanService.Status();
        if (next.state === "done") setSummary(await ScanService.Summary());
        setStatus(next);
      } catch (err) {
        console.error(err);
        setStatus(failedStatus(err));
      }
    }, POLL_MS);
    return () => clearInterval(timer);
  }, [running]);

  async function start() {
    setSummary(null);
    try {
      await ScanService.Start(usage?.drive ?? "");
      const next = await ScanService.Status();
      // Un escaneo muy corto ya pudo terminar: no quedaría nada que sondear.
      if (next.state === "done") setSummary(await ScanService.Summary());
      setStatus(next);
    } catch (err) {
      console.error(err);
      setStatus(failedStatus(err));
    }
  }

  return (
    <I18n.Provider value={i18n}>
      <Updates.Provider value={updates}>
      <div class="flex h-full flex-col">
      <UpdateBar />
      <div class="min-h-0 flex-1">
      {summary ? (
        <Results summary={summary} usage={usage} onRescan={start} />
      ) : running && status ? (
        <Scanning status={status} />
      ) : (
        <Home usage={usage} drives={drives ?? []} onDrive={setDrive} usageFailed={usageFailed} status={status} onStart={start} />
      )}
      </div>
      </div>
      <ToastHost />
      </Updates.Provider>
    </I18n.Provider>
  );
}

/** El menú ⋯ del encabezado: vista, idioma y actualización, con lo elegido a la
    vista. En la pantalla inicial no hay vistas entre las que elegir. */
function SettingsMenu(props: { mode?: Mode; onMode?: (mode: Mode) => void }) {
  const { t, lang, setLang } = useI18n();
  const { mode, onMode } = props;
  const update = useUpdateEntry();

  function entries(): MenuEntry[] {
    const list: MenuEntry[] = [];
    if (mode && onMode) {
      const names: Record<Mode, string> = { simple: t.modeSimple, advanced: t.modeAdvanced };
      list.push({
        id: "view",
        label: t.modeLabel,
        icon: "view",
        value: names[mode],
        options: (["simple", "advanced"] as const).map((id) => ({ id: `view-${id}`, label: names[id], checked: mode === id, action: () => onMode(id) })),
      });
    }
    // Cada idioma se llama a sí mismo: se reconoce aunque la app esté en el otro.
    const languages: Record<Lang, string> = { es: "Español", en: "English" };
    list.push({
      id: "lang",
      label: t.language,
      icon: "language",
      value: languages[lang],
      options: (["es", "en"] as const).map((id) => ({ id: `lang-${id}`, label: languages[id], checked: lang === id, action: () => setLang(id) })),
    });
    list.push("-", update);
    return list;
  }

  return <MenuButton id="settings" label={t.settingsMenu} entries={entries} class="h-9 w-9 border border-gray-700" />;
}

function Home(props: { usage: Usage | null; drives: Usage[]; onDrive: (drive: string) => void; usageFailed: boolean; status: Status | null; onStart: () => void }) {
  const { usage, drives, onDrive, usageFailed, status, onStart } = props;
  const { t, format } = useI18n();
  const usedPercent = usage ? ((usage.total - usage.free) / usage.total) * 100 : 0;
  const [elevated, setElevated] = useState<boolean | null>(null);

  useEffect(() => {
    ScanService.Elevated()
      .then((value) => setElevated(!!value))
      .catch(() => setElevated(false));
  }, []);

  return (
    <main class="relative flex h-full flex-col items-center justify-center gap-8 px-6 text-center">
      <div class="absolute top-4 right-4">
        <SettingsMenu />
      </div>

      <svg viewBox="0 0 100 100" width="64" height="64" class="text-emerald-400" aria-label="El Buscador" role="img">
        <rect x="14" y="14" width="44" height="72" rx="7" fill="currentColor" />
        <rect x="64" y="14" width="22" height="42" rx="6" fill="currentColor" opacity=".7" />
        <rect x="64" y="62" width="22" height="24" rx="6" fill="currentColor" opacity=".4" />
      </svg>

      <section class="w-full max-w-md" aria-live="polite">
        {usageFailed && <h1 class="text-2xl font-semibold">{t.diskReadFailed}</h1>}
        {!usageFailed && !usage && <h1 class="text-2xl font-semibold text-gray-400">{t.checkingDisk}</h1>}
        {usage && (
          <>
            <h1 class="text-2xl font-semibold">{t.diskFree(driveName(usage.drive), format.size(usage.free), format.size(usage.total))}</h1>
            <Bar percent={usedPercent} label={t.spaceUsed} />
          </>
        )}
      </section>

      <button
        type="button"
        onClick={onStart}
        class={`cursor-pointer rounded-xl bg-emerald-400 px-8 py-4 text-lg font-semibold text-gray-950 hover:bg-emerald-300 ${focusRing}`}
      >
        {t.scanButton}
      </button>

      {system.fastScan && elevated === false && <p class="text-xs text-gray-500">{t.adminHint}</p>}

      {drives.length > 1 && (
        <div class="flex flex-wrap items-center justify-center gap-2 text-sm text-gray-400" role="group" aria-label={t.otherDrives}>
          <span>{t.otherDrives}</span>
          {drives.map((item) => (
            <button
              key={item.drive}
              type="button"
              aria-pressed={item.drive === usage?.drive}
              onClick={() => onDrive(item.drive)}
              class={`cursor-pointer rounded-lg border px-3 py-1 ${focusRing} ${item.drive === usage?.drive ? "border-emerald-400 text-white" : "border-gray-700 text-gray-300 hover:bg-gray-800"}`}
            >
              {item.drive === "/" ? t.systemDrive : driveName(item.drive)}
            </button>
          ))}
        </div>
      )}

      <div class="text-sm text-gray-400" role="status">
        {status?.state === "canceled" && <p class="mb-2">{t.canceledNote}</p>}
        {status?.state === "failed" && <p class="mb-2 text-red-300">{t.failedNote}</p>}
        <p>{t.promise}</p>
        <VersionNote />
      </div>
    </main>
  );
}

function Scanning({ status }: { status: Status }) {
  const { t, format } = useI18n();
  const { files, size, current, phase, bytesRead, bytesTotal } = status.progress;
  const analyzing = status.state === "analyzing";
  const reading = phase === "index";
  const building = phase === "build";
  // La lectura del índice NTFS sabe cuánto mide la tabla: es el único avance
  // con porcentaje de verdad. El recorrido de carpetas no lo tiene.
  const percent = bytesTotal > 0 ? Math.min(100, Math.floor((bytesRead / bytesTotal) * 100)) : 0;
  const seconds = useElapsed();

  return (
    <main class="flex h-full flex-col items-center justify-center gap-6 px-6 text-center">
      <div role="status">
        <Spinner class="mx-auto mb-4 block" />
        <h1 class="text-2xl font-semibold">{reading ? t.mftReading : building ? t.mftBuilding : analyzing ? t.checkingProjects : t.checkingDisk}</h1>
        {reading && percent > 0 && <div class="mx-auto mt-3 w-64"><Bar percent={percent} label={t.mftReading} /></div>}
        <p class="mt-2 text-gray-400">
          {reading && percent > 0 && `${percent}% · `}
          {t.progress(format.number(files), format.size(size))}
          {seconds > 0 && ` · ${t.elapsed(elapsedText(seconds))}`}
        </p>
      </div>
      <p class="w-full max-w-2xl truncate text-sm text-gray-500" dir="ltr" title={current}>
        {analyzing || reading || building ? " " : current}
      </p>
      <button
        type="button"
        onClick={() => ScanService.Cancel().catch(failToast(t.actionFailed))}
        class={`cursor-pointer rounded-lg border border-gray-600 px-5 py-2 text-gray-200 hover:bg-gray-800 ${focusRing}`}
      >
        {t.cancel}
      </button>
    </main>
  );
}

function Results(props: { summary: Summary; usage: Usage | null; onRescan: () => void }) {
  const { summary, usage, onRescan } = props;
  const { t, format } = useI18n();
  const [mode, setMode] = useState<Mode>(initialMode);
  const [tab, setTab] = useState<Tab>(initialMode() === "simple" ? "recover" : "files");
  const [selected, setSelected] = useState(new Map<string, number>());
  const [removed, setRemoved] = useState(new Set<string>());
  const [cleaning, setCleaning] = useState<string[] | null>(null);
  const [freeing, setFreeing] = useState<string | null>(null);
  const [confirmingRescan, setConfirmingRescan] = useState(false);
  // La carpeta que se ve en Mapa y en Explorar: pasar de uno al otro no la pierde.
  const [folder, setFolder] = useState(summary.root);
  const [searchFocus, setSearchFocus] = useState(0);

  function switchMode(next: Mode) {
    setMode(next);
    try {
      localStorage.setItem(MODE_KEY, next);
    } catch {
      // Solo se pierde recordar la vista para la próxima vez.
    }
  }

  // Al cambiar de vista, la pestaña se ajusta a lo que existe en ella.
  useEffect(() => {
    if (mode === "simple" && !SIMPLE_TABS.includes(tab)) setTab("recover");
    if (mode === "advanced" && tab === "recover") setTab("files");
  }, [mode]);

  // Un resultado de búsqueda abre su carpeta en Explorar.
  function openInExplorer(path: string) {
    setFolder(path);
    setTab("explore");
  }

  // Un consejo de rendimiento manda a su pestaña.
  function openTab(tab: "dev" | "dups") {
    setTab(tab);
  }

  const selection = useMemo(
    () => ({
      selected,
      removed,
      freeUp: setFreeing,
      explore: openInExplorer,
      toggle(path: string, size: number) {
        setSelected((current) => {
          const next = new Map(current);
          if (!next.delete(path)) next.set(path, size);
          return next;
        });
      },
    }),
    [selected, removed],
  );
  const selectedSize = Array.from(selected.values()).reduce((total, size) => total + size, 0);

  function onCleaned(paths: string[]) {
    setRemoved((current) => new Set(Array.from(current).concat(paths)));
    setSelected((current) => {
      const next = new Map(current);
      for (const path of paths) next.delete(path);
      return next;
    });
  }

  const findings = summary.dev.findings ?? [];
  const used = usage ? usage.total - usage.free : 0;
  const uncounted = used - summary.size;

  const allTabs: { id: Tab; label: string; hint?: string }[] = [
    { id: "recover", label: t.tabRecover },
    { id: "map", label: t.tabMap, hint: t.hintMap },
    { id: "explore", label: t.tabExplore, hint: t.hintExplore },
    { id: "search", label: t.tabSearch, hint: t.hintSearch },
    { id: "growth", label: t.tabGrowth, hint: t.hintGrowth },
    { id: "files", label: t.tabFiles, hint: t.hintFiles },
    { id: "dirs", label: t.tabFolders, hint: t.hintDirs },
    { id: "dups", label: t.tabDuplicates, hint: t.hintDups },
    { id: "photos", label: t.tabPhotos, hint: t.hintPhotos },
    { id: "dev", label: t.tabDev, hint: t.hintDev },
    { id: "perf", label: t.tabPerf, hint: t.hintPerf },
  ];
  const tabs = allTabs.filter(({ id }) => id !== "perf" || system.performance);
  // En simple solo se ven lo esencial y la pestaña en la que ya se está:
  // una tarjeta puede llevar a una vista experta sin quedarte atrapado.
  const visible = tabs.filter(({ id }) => (mode === "advanced" ? id !== "recover" : SIMPLE_TABS.includes(id) || id === tab));
  // La avanzada junta sus secciones por lo que se quiere hacer, en una barra lateral.
  const groups: { label: string; ids: Tab[] }[] = [
    { label: t.navUnderstand, ids: ["map", "explore", "search", "growth"] },
    { label: t.navClean, ids: ["files", "dirs", "dups", "photos", "dev"] },
    ...(system.performance ? [{ label: t.navSystem, ids: ["perf"] as Tab[] }] : []),
  ];

  function requestRescan() {
    if (selected.size > 0) setConfirmingRescan(true);
    else onRescan();
  }

  // Ctrl+F busca, Ctrl+1…9 cambia de sección (⌘ en Mac) y Retroceso sube de carpeta. Con un
  // diálogo o un menú abierto no hacen nada.
  function onShortcut(event: KeyboardEvent) {
    const command = system.os === "darwin" ? event.metaKey : event.ctrlKey;
    if (event.defaultPrevented || event.altKey || event.shiftKey || document.querySelector("[role=dialog], [role=menu]")) return;
    const target = event.target;
    const typing = target instanceof HTMLTextAreaElement || (target instanceof HTMLInputElement && target.type !== "checkbox" && target.type !== "radio");
    if (command && event.key.toLowerCase() === "f") {
      setTab("search");
      setSearchFocus((count) => count + 1);
    } else if (typing) {
      return;
    } else if (command && /^[1-9]$/.test(event.key)) {
      const next = visible[Number(event.key) - 1];
      if (!next) return;
      setTab(next.id);
    } else if (!event.ctrlKey && !event.metaKey && event.key === "Backspace" && (tab === "map" || tab === "explore")) {
      const parent = parentOf(summary.root, folder);
      if (parent) setFolder(parent);
    } else return;
    event.preventDefault();
  }
  const shortcut = useRef(onShortcut);
  shortcut.current = onShortcut;
  useEffect(() => {
    const listen = (event: KeyboardEvent) => shortcut.current(event);
    document.addEventListener("keydown", listen);
    return () => document.removeEventListener("keydown", listen);
  }, []);

  function renderTab(item: (typeof tabs)[number], side: boolean) {
    const { id, label, hint } = item;
    const current = tab === id;
    const position = visible.indexOf(item) + 1;
    const keys = position >= 1 && position <= 9 ? `${system.os === "darwin" ? "⌘" : "Ctrl+"}${position}` : "";
    const style = side
      ? `flex min-h-8 w-full items-center rounded-md px-2 text-left ${current ? "bg-gray-800 font-medium text-white" : "text-gray-400 hover:bg-gray-800/50 hover:text-gray-200"}`
      : `border-b-2 px-4 py-2 ${current ? "border-emerald-400 text-white" : "border-transparent text-gray-400 hover:text-gray-200"}`;
    return (
      <button
        key={id}
        type="button"
        title={[hint, keys && `(${keys})`].filter(Boolean).join(" ")}
        aria-keyshortcuts={keys ? keys.replace("Ctrl", "Control").replace("⌘", "Meta+") : undefined}
        aria-current={current ? "page" : undefined}
        onClick={() => setTab(id)}
        class={`shrink-0 cursor-pointer text-sm focus-visible:outline-2 focus-visible:outline-emerald-300 ${side ? "focus-visible:-outline-offset-2" : ""} ${style}`}
      >
        {label}
      </button>
    );
  }

  return (
    <Selection.Provider value={selection}>
    <main class="mx-auto flex h-full w-full max-w-[1600px] flex-col gap-4 px-6 py-5 xl:px-10">
      <header class="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 class="text-2xl font-semibold">{t.found(format.size(summary.size), format.number(summary.files))}</h1>
          <p class="mt-1 text-sm text-gray-400">
            {usage && `${t.freeNow(format.size(usage.free))} `}
            {summary.cloud > 0 && t.cloudOnly(format.size(summary.cloud))}
          </p>
        </div>
        <div class="flex items-center gap-2">
          <button
            type="button"
            onClick={requestRescan}
            class={`cursor-pointer rounded-lg border border-gray-600 px-4 py-2 text-sm text-gray-200 hover:bg-gray-800 ${focusRing}`}
          >
            {t.rescan}
          </button>
          <SettingsMenu mode={mode} onMode={switchMode} />
        </div>
      </header>

      {summary.unreadable > 0 && !summary.elevated && (
        <p class="rounded-lg bg-amber-950/60 px-4 py-3 text-sm text-amber-200" role="note">
          {t.protectedFolders(format.number(summary.unreadable))}
          {uncounted >= GB && t.unexplained(format.size(uncounted))}
          {t.runAsAdmin}
        </p>
      )}

      {mode === "simple" && (
        <nav class="flex gap-1 border-b border-gray-800" aria-label={t.viewsLabel}>
          {visible.map((item) => renderTab(item, false))}
        </nav>
      )}

      <div class="flex min-h-0 flex-1 gap-6">
      {mode === "advanced" && (
        <nav class="flex w-40 shrink-0 flex-col gap-3 overflow-y-auto" aria-label={t.viewsLabel}>
          {groups.map((group) => (
            <div key={group.label} role="group" aria-label={group.label} class="flex flex-col gap-0.5">
              <p class="px-2 pb-0.5 text-xs font-medium text-gray-500" aria-hidden="true">
                {group.label}
              </p>
              {visible.filter(({ id }) => group.ids.includes(id)).map((item) => renderTab(item, true))}
            </div>
          ))}
        </nav>
      )}
      {/* El margen deja sitio al borde de foco, que el recorte del scroll cortaría. */}
      <div class="relative -m-1 min-w-0 flex-1 overflow-y-auto p-1">
        {tab === "recover" && <Recover summary={summary} onOpen={setTab} />}
        {tab === "files" && <FilesTab summary={summary} advice={summary.advice} simple={mode === "simple"} />}
        {tab === "dirs" && (
          <ListedEntries tab="dirs" entries={summary.topDirs ?? []} advice={summary.advice} showPath simple={mode === "simple"} countLabel={t.countFolders} />
        )}
        {tab === "growth" && <Growth />}
        {tab === "dev" && <DevTrash findings={findings} safeSize={summary.dev.safeSize} />}
        {tab === "explore" && <Explorer root={summary.root} path={folder} onPath={setFolder} />}
        {tab === "map" && <DiskMap root={summary.root} path={folder} onPath={setFolder} removed={removed} onList={() => setTab("explore")} />}
        {tab === "search" && <Search simple={mode === "simple"} focusKey={searchFocus} />}
        {tab === "perf" && <Performance onOpen={openTab} onExplore={openInExplorer} simple={mode === "simple"} />}
        {/* Sigue montada al cambiar de pestaña: una búsqueda larga y sus elecciones no se pierden. */}
        <div hidden={tab !== "dups"} class="h-full">
          <Duplicates onCleaned={onCleaned} onRescan={onRescan} />
        </div>
        <div hidden={tab !== "photos"} class="h-full">
          <Photos onCleaned={onCleaned} onRescan={onRescan} />
        </div>
      </div>
      </div>

      {selected.size > 0 && (
        <div class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-gray-700 bg-gray-900 px-4 py-3" role="status">
          <p class="text-sm font-medium">{t.selectedSummary(format.number(selected.size), format.size(selectedSize))}</p>
          <div class="flex gap-2">
            <button
              type="button"
              onClick={() => setSelected(new Map())}
              class={`cursor-pointer rounded-lg border border-gray-600 px-4 py-2 text-sm text-gray-200 hover:bg-gray-800 ${focusRing}`}
            >
              {t.clearSelection}
            </button>
            <button
              type="button"
              onClick={() => setCleaning(Array.from(selected.keys()))}
              class={`cursor-pointer rounded-lg bg-emerald-400 px-5 py-2 text-sm font-semibold text-gray-950 hover:bg-emerald-300 ${focusRing}`}
            >
              {t.cleanSelected}
            </button>
          </div>
        </div>
      )}
    </main>
    {cleaning && (
      <CleanupDialog paths={cleaning} onClose={() => setCleaning(null)} onCleaned={onCleaned} onRescan={onRescan} />
    )}
    {confirmingRescan && <RescanDialog count={selected.size} onClose={() => setConfirmingRescan(false)} onRescan={onRescan} />}
    {freeing && <FreeUpDialog path={freeing} onClose={() => setFreeing(null)} onRescan={onRescan} />}
    </Selection.Provider>
  );
}

/** Escanear de nuevo empieza de cero: avisa si hay una selección que se perdería. */
function RescanDialog(props: { count: number; onClose: () => void; onRescan: () => void }) {
  const { t, format } = useI18n();
  const cancel = useRef<HTMLButtonElement>(null);
  useEffect(() => cancel.current?.focus(), []);
  return (
    <Dialog onClose={props.onClose} class="max-w-md">
      <h2 id={DIALOG_TITLE} class="text-lg font-semibold">
        {t.rescanTitle}
      </h2>
      <p class="mt-2 text-sm text-gray-300">{t.rescanBody(format.number(props.count), props.count)}</p>
      <div class="mt-5 flex justify-end gap-2">
        <button ref={cancel} type="button" class={secondaryButton} onClick={props.onClose}>
          {t.cancel}
        </button>
        <button type="button" class={primaryButton} onClick={props.onRescan}>
          {t.rescan}
        </button>
      </div>
    </Dialog>
  );
}

/** Las pestañas de listas con sus modos: plana, por carpeta o por tipo. La
    elegida se recuerda por pestaña; el default depende de la vista. lead y
    banner dejan a la pestaña de archivos meter su filtro de antigüedad. */
function ListedEntries(props: {
  tab: string;
  entries: Entry[];
  advice: AdviceMap;
  showPath: boolean;
  simple: boolean;
  countLabel: (n: string, count: number) => string;
  modes?: ViewMode[];
  lead?: ComponentChildren;
  banner?: ComponentChildren;
}) {
  const { t } = useI18n();
  const modes = props.modes ?? ["list", "folders", "types"];
  const [saved, setView] = useStoredView<ViewMode>(props.tab, props.simple ? "types" : "list");
  const view = modes.includes(saved) ? saved : modes[0];
  const groups = view === "folders" ? byFolder(props.entries) : view === "types" ? byType(props.entries) : [];

  return (
    <div class="flex flex-col gap-2">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex flex-wrap items-center gap-2">
          {props.lead}
          <ViewToggle value={view} modes={modes} onChange={setView} />
        </div>
        {view !== "list" && <p class="text-xs text-gray-500">{t.typesNote}</p>}
      </div>
      {props.banner}
      {view === "list" ? (
        <EntryList entries={props.entries} advice={props.advice} showPath={props.showPath} />
      ) : (
        <GroupedEntries
          groups={groups}
          countLabel={props.countLabel}
          collapsed={view === "folders"}
          renderRows={(rows) => <EntryList entries={rows} advice={props.advice} showPath={props.showPath} />}
        />
      )}
    </div>
  );
}

/** La pestaña Archivos: los más pesados de siempre, o los que llevan sin
    abrirse desde hace tiempo. El filtro de antigüedad pregunta al índice. */
function FilesTab(props: { summary: Summary; advice: AdviceMap; simple: boolean }) {
  const { t, format } = useI18n();
  const [age, setAge] = useStoredView<"always" | "6m" | "1y" | "2y">("files-age", "always");
  const days = age === "always" ? 0 : age === "6m" ? 180 : age === "1y" ? 365 : 730;
  const [old, setOld] = useState<OldFilesResult | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (days === 0) {
      setOld(null);
      return;
    }
    let current = true;
    setLoading(true);
    ScanService.OldFiles(days)
      .then((next) => {
        if (current) {
          setOld(next);
          setLoading(false);
        }
      })
      .catch((err) => {
        console.error(err);
        if (current) setLoading(false);
      });
    return () => {
      current = false;
    };
  }, [age]);

  const when = age === "6m" ? t.old6m : age === "1y" ? t.old1y : t.old2y;
  const entries = days === 0 ? (props.summary.topFiles ?? []) : (old?.results ?? []);
  const oldSize = entries.reduce((sum, entry) => sum + entry.size + entry.cloud, 0);

  return (
    <ListedEntries
      tab="files"
      entries={entries}
      advice={props.advice}
      showPath
      simple={props.simple}
      countLabel={t.countFiles}
      lead={
        <Segmented
          label={t.oldFilter}
          value={age}
          options={[
            { id: "always", label: t.oldAlways },
            { id: "6m", label: t.old6m },
            { id: "1y", label: t.old1y },
            { id: "2y", label: t.old2y },
          ]}
          onChange={setAge}
        />
      }
      banner={
        days !== 0 ? (
          loading ? (
            <p class="text-sm text-gray-400">{t.oldLoading}</p>
          ) : old && entries.length === 0 ? (
            <p class="text-sm text-gray-400">{t.oldNothing}</p>
          ) : (
            old && (
              <div class="rounded-lg bg-gray-900/60 px-3 py-2">
                <p class="text-sm text-gray-300">{t.oldHeader(format.number(old.total), format.size(oldSize), when)}</p>
                <p class="text-xs text-gray-500">{t.oldNote}</p>
              </div>
            )
          )
        ) : undefined
      }
    />
  );
}

/** Pantalla de la vista simple: lo que puedes liberar, en tarjetas. Cada una
    abre su vista experta; los números solo aparecen cuando ya son conocidos. */
function Recover({ summary, onOpen }: { summary: Summary; onOpen: (tab: Tab) => void }) {
  const { t, format } = useI18n();
  const [dupSize, setDupSize] = useState<number | null>(null);
  const [photoSize, setPhotoSize] = useState<number | null>(null);

  // Si ya se buscaron repetidos antes, las tarjetas muestran lo que se encontró.
  useEffect(() => {
    DuplicateService.Status()
      .then((status) => (status.state === "done" ? DuplicateService.Report().then((report) => setDupSize(report.reclaimable)) : undefined))
      .catch(console.error);
    PhotosService.Status()
      .then((status) => (status.state === "done" ? PhotosService.Report().then((report) => setPhotoSize(report.reclaimable)) : undefined))
      .catch(console.error);
  }, []);

  const findings = summary.dev.findings ?? [];
  const repeatSize = (dupSize ?? 0) + (photoSize ?? 0);
  const known = summary.dev.safeSize + repeatSize;

  return (
    <div class="flex flex-col gap-4 py-2">
      <div>
        <h2 class="text-xl font-semibold">{known > 0 ? t.recoverTitleKnown(format.size(known)) : t.recoverTitleUnknown}</h2>
        <p class="mt-1 text-sm text-gray-400">{t.recoverSubtitle}</p>
      </div>
      <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <RecoverCard
          title={t.cardRepeatTitle}
          body={t.cardRepeatBody}
          size={repeatSize}
          actions={
            <>
              <button type="button" class={secondaryButton} onClick={() => onOpen("dups")}>
                {t.cardRepeatFiles}
              </button>
              <button type="button" class={secondaryButton} onClick={() => onOpen("photos")}>
                {t.cardRepeatPhotos}
              </button>
            </>
          }
        />
        <RecoverCard
          title={t.cardMapTitle}
          body={t.cardMapBody}
          actions={
            <button type="button" class={secondaryButton} onClick={() => onOpen("map")}>
              {t.cardMapAction}
            </button>
          }
        />
        {system.performance && (
          <RecoverCard
            title={t.cardPerfTitle}
            body={t.cardPerfBody}
            actions={
              <button type="button" class={secondaryButton} onClick={() => onOpen("perf")}>
                {t.cardPerfAction}
              </button>
            }
          />
        )}
        {findings.length > 0 && (
          <RecoverCard
            title={t.cardDevTitle}
            body={t.cardDevBody}
            size={summary.dev.safeSize}
            actions={
              <button type="button" class={secondaryButton} onClick={() => onOpen("dev")}>
                {t.cardDevAction}
              </button>
            }
          />
        )}
      </div>
    </div>
  );
}

function RecoverCard(props: { title: string; body: string; size?: number; actions: ComponentChildren }) {
  const { title, body, size, actions } = props;
  const { t, format } = useI18n();
  return (
    <section class="flex flex-col gap-2 rounded-xl border border-gray-700 bg-gray-900/60 p-4">
      <div class="flex items-baseline justify-between gap-3">
        <h3 class="font-semibold">{title}</h3>
        {size !== undefined && size > 0 && (
          <span class="shrink-0 rounded-full bg-emerald-950 px-2 py-0.5 text-xs font-medium text-emerald-300" title={t.recoverTitleKnown(format.size(size))}>
            {t.cardSize(format.size(size))}
          </span>
        )}
      </div>
      <p class="text-sm text-gray-400">{body}</p>
      <div class="mt-auto flex flex-wrap gap-2">{actions}</div>
    </section>
  );
}

/** Casilla de selección. Solo aparece en lo que la limpieza guiada ofrece. */
function SelectBox({ path, name, size, advice }: { path: string; name: string; size: number; advice: Advice | undefined }) {
  const { t } = useI18n();
  const { selected, toggle } = useContext(Selection);
  if (!canClean(advice)) return <span class="w-4 shrink-0" aria-hidden="true" />;
  return (
    <input
      type="checkbox"
      aria-label={t.selectItem(name)}
      checked={selected.has(path)}
      onChange={() => toggle(path, size)}
      class={`mt-1 h-4 w-4 shrink-0 cursor-pointer accent-emerald-400 ${focusRing}`}
    />
  );
}

function RevealButton({ path }: { path: string }) {
  return <RevealIcon path={path} onReveal={(target) => CleanupService.Reveal(target)} />;
}

function DevTrash({ findings, safeSize }: { findings: Finding[]; safeSize: number }) {
  const { t, format } = useI18n();
  const [saved, setView] = useStoredView<ViewMode>("dev", "list");
  const view = saved === "folders" ? "folders" : "list";
  const projects = findings.filter((finding) => finding.category === "project");
  const caches = findings.filter((finding) => finding.category === "cache");

  if (findings.length === 0) return <p class="py-6 text-gray-400">{t.devEmpty}</p>;

  return (
    <>
      <div class="flex flex-wrap items-start justify-between gap-2 py-2">
        <div>
          <h2 class="text-lg font-semibold">{safeSize > 0 ? t.devRecover(format.size(safeSize)) : t.devNothingSafe}</h2>
          <p class="text-sm text-gray-400">{t.devNote}</p>
        </div>
        <ViewToggle value={view} modes={["list", "folders"]} onChange={setView} />
      </div>
      {view === "list" ? (
        <>
          <FindingList title={t.devCaches} findings={caches} />
          <FindingList title={t.devProjects} findings={projects} />
        </>
      ) : (
        <>
          <FindingFolders title={t.devCaches} findings={caches} />
          <FindingFolders title={t.devProjects} findings={projects} />
        </>
      )}
    </>
  );
}

/** Los mismos hallazgos, pero juntaos por la carpeta que los contiene. */
function FindingFolders({ title, findings }: { title: string; findings: Finding[] }) {
  const { t, format } = useI18n();
  const { removed } = useContext(Selection);
  const visible = findings.filter((finding) => !removed.has(finding.path));
  const map = new Map<string, Finding[]>();
  for (const finding of visible) {
    const folder = folderOf(finding.path);
    const key = pathKey(folder);
    const items = map.get(key) ?? [];
    items.push(finding);
    map.set(key, items);
  }
  const groups = Array.from(map.entries()).sort(
    (a, b) => b[1].reduce((sum, item) => sum + item.size, 0) - a[1].reduce((sum, item) => sum + item.size, 0),
  );
  if (groups.length === 0) return null;

  return (
    <section class="mt-3">
      <h3 class="px-2 text-sm font-medium text-gray-300">{title}</h3>
      {groups.map(([folder, items]) => (
        <div key={folder} class="mt-2">
          <p class="flex items-baseline gap-3 px-2" title={folder}>
            <span class="min-w-0 flex-1 truncate text-sm text-gray-200">{nameOf(folder)}</span>
            <span class="shrink-0 text-xs text-gray-500">{t.countFindings(format.number(items.length), items.length)}</span>
            <span class="shrink-0 font-medium tabular-nums">{format.size(items.reduce((sum, item) => sum + item.size, 0))}</span>
          </p>
          <FindingList title="" findings={items} />
        </div>
      ))}
    </section>
  );
}

function FindingList({ title, findings }: { title: string; findings: Finding[] }) {
  const { t, format } = useI18n();
  const { removed } = useContext(Selection);
  const rowMenu = useRowMenu();
  const visible = findings.filter((finding) => !removed.has(finding.path));
  if (visible.length === 0) return null;
  return (
    <section class="mt-3">
      <h3 class="px-2 text-sm font-medium text-gray-300">{title}</h3>
      <ul class="divide-y divide-gray-800/70">
        {visible.map((finding) => (
          <MenuRow
            key={finding.path}
            label={t.rowMenu(finding.path)}
            entries={() => rowMenu({ path: finding.path, size: finding.size, isDir: true, advice: finding.advice })}
          >
            <SelectBox path={finding.path} name={finding.path} size={finding.size} advice={finding.advice} />
            <div class="min-w-0 flex-1">
              <div class="flex items-baseline gap-4">
                <span class="min-w-0 flex-1 truncate" title={finding.path}>
                  <code class="text-sm text-emerald-300">{finding.kind}</code>
                  {finding.project && <span class="text-gray-300"> · {finding.project}</span>}
                </span>
                <LevelChip advice={finding.advice} />
                <span class="shrink-0 font-medium tabular-nums">{format.size(finding.size)}</span>
              </div>
              <AdviceText advice={finding.advice} />
              {finding.lastActivity > 0 && (
                <p class="text-xs text-gray-500">{t.lastActivity(format.ago(finding.lastActivity))}</p>
              )}
            </div>
            <RevealButton path={finding.path} />
          </MenuRow>
        ))}
      </ul>
    </section>
  );
}

function Explorer({ root, path, onPath }: { root: string; path: string; onPath: (path: string) => void }) {
  const { t, format } = useI18n();
  const [folder, setFolder] = useState<Folder | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let current = true;
    setFailed(false);
    ScanService.Listing(path)
      .then((next) => {
        if (current) setFolder(next);
      })
      .catch((err) => {
        console.error(err);
        if (current) setFailed(true);
      });
    return () => {
      current = false;
    };
  }, [path]);

  if (failed) {
    return (
      <>
        <Breadcrumbs root={root} path={path} onPath={onPath} />
        <p class="py-6 text-red-300">{t.folderOpenFailed}</p>
      </>
    );
  }
  if (!folder) return <p class="py-6 text-gray-400">{t.loading}</p>;

  const entries = [...(folder.dirs ?? []), ...(folder.fileItems ?? [])].sort((a, b) => b.size - a.size);

  return (
    <>
      <Breadcrumbs root={root} path={path} onPath={onPath} size={format.size(folder.size)} />
      {entries.length === 0 && folder.otherFiles === 0 ? (
        <p class="py-6 text-gray-400">{t.emptyFolder}</p>
      ) : (
        <EntryList entries={entries} advice={folder.advice} scale={folder.size} onOpen={(entry) => onPath(entry.path)} />
      )}
      {folder.otherFiles > 0 && (
        <p class="py-3 text-sm text-gray-400">{t.otherFiles(format.number(folder.otherFiles), format.size(folder.otherSize))}</p>
      )}
    </>
  );
}

function EntryList(props: {
  entries: Entry[];
  advice: AdviceMap;
  showPath?: boolean;
  scale?: number;
  onOpen?: (entry: Entry) => void;
}) {
  const { entries, advice, showPath, scale, onOpen } = props;
  const { t, format } = useI18n();
  const { removed } = useContext(Selection);
  const rowMenu = useRowMenu();
  const largest = scale || Math.max(1, ...entries.map((entry) => entry.size));

  function entrySize(entry: Entry) {
    if (entry.unreadable) return t.noAccess;
    if (entry.size === 0 && entry.cloud > 0) return t.inCloud;
    return format.size(entry.size);
  }

  return (
    <ul class="divide-y divide-gray-800/70">
      {entries.filter((entry) => !removed.has(entry.path)).map((entry) => {
        const entryAdvice = advice?.[entry.path];
        const content = (
          <>
            <div class="flex items-baseline gap-4">
              <span class="min-w-0 flex-1 truncate" title={entry.path}>
                {entry.isDir && <span class="sr-only">{t.folderPrefix}</span>}
                {entry.name}
                {entry.isDir && onOpen && <span class="text-gray-500"> ›</span>}
              </span>
              {entryAdvice && <LevelChip advice={entryAdvice} />}
              <span class={`shrink-0 tabular-nums ${entry.unreadable ? "text-gray-400" : "font-medium"}`}>{entrySize(entry)}</span>
            </div>
            {showPath && <p class="truncate text-xs text-gray-500">{entry.path}</p>}
            {entryAdvice && <AdviceText advice={entryAdvice} />}
            <div class="mt-1.5 h-1 overflow-hidden rounded-full bg-gray-800">
              <div class="h-full rounded-full bg-emerald-400/80" style={{ width: `${(entry.size / largest) * 100}%` }} />
            </div>
          </>
        );
        return (
          <MenuRow
            key={entry.path}
            label={t.rowMenu(entry.name)}
            freeUp={system.freeUp && entryAdvice?.synced && entry.size > 0 ? entry.path : undefined}
            entries={() => rowMenu({ path: entry.path, size: entry.size, isDir: entry.isDir, advice: entryAdvice, exploring: !!onOpen })}
          >
            <SelectBox path={entry.path} name={entry.name} size={entry.size} advice={entryAdvice} />
            {entry.isDir && onOpen ? (
              <button
                type="button"
                onClick={() => onOpen(entry)}
                class="block min-w-0 flex-1 cursor-pointer rounded text-left hover:bg-gray-800/60 focus-visible:outline-2 focus-visible:outline-emerald-300"
              >
                {content}
              </button>
            ) : (
              <div class="min-w-0 flex-1">{content}</div>
            )}
            <RevealButton path={entry.path} />
          </MenuRow>
        );
      })}
    </ul>
  );
}

function Bar({ percent, label }: { percent: number; label: string }) {
  return (
    <div
      class="mt-4 h-2 overflow-hidden rounded-full bg-gray-800"
      role="progressbar"
      aria-label={label}
      aria-valuenow={Math.round(percent)}
      aria-valuemin={0}
      aria-valuemax={100}
    >
      <div class="h-full rounded-full bg-emerald-400" style={{ width: `${percent}%` }} />
    </div>
  );
}

void loadSystem().then(() => render(<App />, document.getElementById("app")!));
