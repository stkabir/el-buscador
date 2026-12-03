import { useEffect, useState } from "preact/hooks";
import { CleanupService, SearchService } from "../bindings/el-buscador";
import { RevealButton, focusRing, primaryButton, secondaryButton } from "./cleanup";
import { LevelChip, type Advice } from "./advice";
import { useI18n } from "./i18n";
import { GroupedEntries, ViewToggle, byFolder, byType, elapsedText, useElapsed, useStoredView, type ViewMode } from "./views";

type NameResult = Awaited<ReturnType<typeof SearchService.Name>>;
type NameEntry = NonNullable<NameResult["results"]>[number];
type ContentStatus = Awaited<ReturnType<typeof SearchService.ContentStatus>>;
type ContentReport = Awaited<ReturnType<typeof SearchService.ContentReport>>;
type ContentMatch = NonNullable<ContentReport["matches"]>[number];

const POLL_MS = 250;
const NAME_LIMIT = 200;
const MB = 1024 ** 2;
const GB = 1024 ** 3;

export function Search({ onExplore, simple }: { onExplore: (path: string) => void; simple?: boolean }) {
  const { t } = useI18n();
  const [mode, setMode] = useState<"name" | "content">("name");
  // En la vista simple no se ofrece buscar dentro del contenido: es una
  // herramienta de programación. Solo queda buscar por nombre.
  const modes: { id: "name" | "content"; label: string }[] = [
    { id: "name", label: t.searchModeName },
    ...(simple ? [] : [{ id: "content" as const, label: t.searchModeContent }]),
  ];

  return (
    <div class="flex h-full flex-col gap-4">
      {modes.length > 1 && (
        <div class="flex gap-1" role="tablist" aria-label={t.tabSearch}>
          {modes.map(({ id, label }) => (
            <button
              key={id}
              type="button"
              role="tab"
              aria-selected={mode === id}
              onClick={() => setMode(id)}
              class={`cursor-pointer rounded-lg px-4 py-1.5 text-sm ${focusRing} ${
                mode === id ? "bg-gray-800 text-white" : "text-gray-400 hover:bg-gray-800/50"
              }`}
            >
              {label}
            </button>
          ))}
        </div>
      )}
      {mode === "name" || simple ? <NameFinder onExplore={onExplore} simple={simple} /> : <ContentFinder />}
    </div>
  );
}

const sizeChips = [0, 100 * MB, GB];
const extChips = ["", "iso", "zip", "mp4", "log", "txt"];

function NameFinder({ onExplore, simple }: { onExplore: (path: string) => void; simple?: boolean }) {
  const { t, format } = useI18n();
  const [query, setQuery] = useState("");
  const [debounced, setDebounced] = useState("");
  const [minSize, setMinSize] = useState(0);
  const [ext, setExt] = useState("");
  const [result, setResult] = useState<NameResult | null>(null);
  const [failed, setFailed] = useState(false);
  const [saved, setView] = useStoredView<ViewMode>("search", simple ? "types" : "list");
  const view: ViewMode = ["list", "folders", "types"].includes(saved) ? saved : "list";

  useEffect(() => {
    const timer = setTimeout(() => setDebounced(query.trim()), 250);
    return () => clearTimeout(timer);
  }, [query]);

  const sizeLabels = [t.searchAnySize, t.searchOver100, t.searchOver1gb];
  const extLabels = [t.searchExtAll, ".iso", ".zip", ".mp4", ".log", ".txt"];

  useEffect(() => {
    if (debounced === "" && minSize === 0 && ext === "") {
      setResult(null);
      return;
    }
    let current = true;
    SearchService.Name(debounced, minSize, ext ? [ext] : [], NAME_LIMIT)
      .then((next) => {
        if (current) {
          setResult(next);
          setFailed(false);
        }
      })
      .catch((err) => {
        console.error(err);
        if (current) setFailed(true);
      });
    return () => {
      current = false;
    };
  }, [debounced, minSize, ext]);

  const idle = debounced === "" && minSize === 0 && ext === "";
  const entries = result?.results ?? [];

  return (
    <>
      <input
        type="search"
        value={query}
        onInput={(event) => setQuery((event.target as HTMLInputElement).value)}
        placeholder={t.searchNamePlaceholder}
        aria-label={t.searchNamePlaceholder}
        class={`w-full rounded-lg border border-gray-700 bg-gray-900 px-4 py-2.5 text-gray-100 placeholder:text-gray-500 ${focusRing}`}
      />
      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="text-sm text-gray-400">{t.searchNameHint}</p>
        <ViewToggle value={view} modes={["list", "folders", "types"]} onChange={setView} />
      </div>

      <details class="text-sm text-gray-300">
        <summary class="cursor-pointer select-none w-fit hover:text-white">{t.searchAdvanced}</summary>
        <div class="mt-2 flex flex-wrap gap-2" role="group" aria-label={t.searchAdvanced}>
          {sizeChips.map((value, index) => (
            <Chip key={value} active={minSize === value} onClick={() => setMinSize(value)}>
              {sizeLabels[index]}
            </Chip>
          ))}
          {extChips.map((value, index) => (
            <Chip key={value || "all"} active={ext === value} onClick={() => setExt(value)}>
              {extLabels[index]}
            </Chip>
          ))}
        </div>
      </details>

      {failed && <p class="text-red-300">{t.dupFailed}</p>}
      {idle ? (
        <p class="py-4 text-gray-400">{t.searchTypeToStart}</p>
      ) : (
        <div class="min-h-0 flex-1 overflow-y-auto">
          {result && entries.length === 0 && <p class="py-4 text-gray-400">{t.searchNothing}</p>}
          {result && entries.length > 0 && (
            <p class="py-2 text-sm text-gray-400" aria-live="polite">
              {t.searchResults(format.number(result.total), result.total)}
            </p>
          )}
          {result?.truncated && <p class="pb-2 text-sm text-amber-200">{t.searchMore}</p>}
          {view === "list" ? (
            <ul class="divide-y divide-gray-800/70">
              {entries.map((entry) => (
                <NameRow key={entry.path} entry={entry} advice={result?.advice?.[entry.path]} onExplore={onExplore} />
              ))}
            </ul>
          ) : (
            <GroupedEntries
              groups={view === "folders" ? byFolder(entries) : byType(entries)}
              countLabel={t.countItems}
              collapsed={view === "folders"}
              renderRows={(rows) => (
                <ul class="divide-y divide-gray-800/70">
                  {rows.map((entry) => (
                    <NameRow key={entry.path} entry={entry} advice={result?.advice?.[entry.path]} onExplore={onExplore} />
                  ))}
                </ul>
              )}
            />
          )}
        </div>
      )}
    </>
  );
}

function Chip(props: { active: boolean; onClick: () => void; children: string }) {
  return (
    <button
      type="button"
      aria-pressed={props.active}
      onClick={props.onClick}
      class={`cursor-pointer rounded-lg border px-3 py-1 text-sm ${focusRing} ${
        props.active ? "border-emerald-400 text-white" : "border-gray-700 text-gray-300 hover:bg-gray-800"
      }`}
    >
      {props.children}
    </button>
  );
}

function NameRow(props: { entry: NameEntry; advice: Advice | undefined; onExplore: (path: string) => void }) {
  const { entry, onExplore } = props;
  const { t, format } = useI18n();
  const size = entry.size + entry.cloud;

  return (
    <li class="flex items-start gap-2 px-2 py-2">
      <div class="min-w-0 flex-1">
        <div class="flex items-baseline gap-4">
          <span class="min-w-0 flex-1 truncate" title={entry.path}>
            {entry.isDir && <span class="sr-only">{t.folderPrefix}</span>}
            {entry.name}
          </span>
          {props.advice && <LevelChip advice={props.advice} />}
          <span class="shrink-0 font-medium tabular-nums">
            {entry.size === 0 && entry.cloud > 0 ? t.inCloud : format.size(size)}
          </span>
        </div>
        <p class="truncate text-xs text-gray-500">{entry.path}</p>
      </div>
      <div class="flex shrink-0 items-start gap-1">
        <button
          type="button"
          onClick={() => onExplore(entry.isDir ? entry.path : folderOf(entry.path))}
          class={`shrink-0 cursor-pointer rounded border border-gray-700 px-2 py-0.5 text-xs text-gray-300 hover:bg-gray-800 ${focusRing}`}
        >
          {t.seeInExplore}
        </button>
        <RevealButton path={entry.path} onReveal={(target) => CleanupService.Reveal(target)} />
      </div>
    </li>
  );
}

function ContentFinder() {
  const { t, format } = useI18n();
  const [query, setQuery] = useState("");
  const [anyFile, setAnyFile] = useState(false);
  const [status, setStatus] = useState<ContentStatus | null>(null);
  const [report, setReport] = useState<ContentReport | null>(null);
  const [failed, setFailed] = useState(false);
  const seconds = useElapsed();

  async function refresh(next: ContentStatus) {
    if (next.state === "done") {
      try {
        setReport(await SearchService.ContentReport());
      } catch (err) {
        console.error(err);
        setFailed(true);
      }
    }
    setStatus(next);
  }

  // Si ya hay una búsqueda de antes, la retoma en vez de ofrecer otra.
  useEffect(() => {
    SearchService.ContentStatus()
      .then((next) => (next.state === "idle" ? undefined : refresh(next)))
      .catch(console.error);
  }, []);

  const searching = status?.state === "searching";
  useEffect(() => {
    if (!searching) return;
    const timer = setInterval(() => {
      SearchService.ContentStatus().then(refresh).catch(console.error);
    }, POLL_MS);
    return () => clearInterval(timer);
  }, [searching]);

  async function start() {
    setFailed(false);
    setReport(null);
    try {
      await SearchService.StartContent(query.trim(), [], anyFile);
      refresh(await SearchService.ContentStatus());
    } catch (err) {
      console.error(err);
      setFailed(true);
    }
  }

  const progress = status?.progress;
  const matches = report?.matches ?? [];

  return (
    <div class="flex min-h-0 flex-1 flex-col gap-3">
      <input
        type="search"
        value={query}
        onInput={(event) => setQuery((event.target as HTMLInputElement).value)}
        placeholder={t.searchContentPlaceholder}
        aria-label={t.searchContentPlaceholder}
        class={`w-full rounded-lg border border-gray-700 bg-gray-900 px-4 py-2.5 text-gray-100 placeholder:text-gray-500 ${focusRing}`}
      />
      <p class="text-sm text-gray-400">{t.searchContentNote}</p>
      <label class="flex w-fit cursor-pointer items-center gap-2 text-sm text-gray-300">
        <input type="checkbox" checked={anyFile} onChange={(event) => setAnyFile((event.target as HTMLInputElement).checked)} class="h-4 w-4 cursor-pointer accent-emerald-400" />
        {t.searchAnyFile}
      </label>

      {searching ? (
        <div class="flex flex-col gap-3 rounded-lg border border-gray-700 bg-gray-900 px-4 py-3" role="status">
          <p class="text-sm font-medium">
            {t.searchProgress(format.number(progress?.files ?? 0), format.number(progress?.total ?? 0), format.size(progress?.bytes ?? 0))}
            {seconds > 0 && ` · ${t.elapsed(elapsedText(seconds))}`}
          </p>
          <p class="min-w-0 truncate text-xs text-gray-500" dir="ltr" title={progress?.current}>
            {progress?.current}
          </p>
          <button type="button" onClick={() => SearchService.CancelContent().catch(console.error)} class={secondaryButton}>
            {t.cancel}
          </button>
        </div>
      ) : (
        <button type="button" onClick={start} disabled={query.trim() === ""} class={`w-fit ${primaryButton}`}>
          {t.searchStart}
        </button>
      )}

      {failed && <p class="text-red-300">{t.dupFailed}</p>}
      {status?.state === "failed" && status.error && <p class="text-red-300">{t.dupFailed}</p>}

      {report && (
        <div class="min-h-0 flex-1 overflow-y-auto">
          <div class="flex flex-col gap-1 py-2" aria-live="polite">
            {report.canceled && <p class="text-sm text-amber-200">{t.searchCanceledNote}</p>}
            {!report.canceled && report.truncated && <p class="text-sm text-amber-200">{t.searchCapNote}</p>}
            {(matches).length === 0 ? (
              <p class="py-4 text-gray-400">{t.searchNoMatches}</p>
            ) : (
              <p class="text-sm text-gray-400">
                {t.searchResults(format.number(matches.length), matches.length)} · {t.searchHits(format.number(report.totalHits), report.totalHits)}
              </p>
            )}
            {report.skippedCloud > 0 && <p class="text-xs text-gray-400">{t.searchSkippedCloud(format.number(report.skippedCloud), report.skippedCloud)}</p>}
            {report.skippedBinary > 0 && <p class="text-xs text-gray-400">{t.searchSkippedBinary(format.number(report.skippedBinary), report.skippedBinary)}</p>}
            {report.unreadable > 0 && <p class="text-xs text-gray-400">{t.dupUnreadable(format.number(report.unreadable))}</p>}
          </div>
          <ul class="divide-y divide-gray-800/70">
            {matches.map((match) => (
              <ContentRow key={match.path} match={match} advice={report.advice?.[match.path]} />
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

function ContentRow(props: { match: ContentMatch; advice: Advice | undefined }) {
  const { match } = props;
  const { t, format } = useI18n();

  return (
    <li class="px-2 py-2">
      <div class="flex items-baseline gap-4">
        <span class="min-w-0 flex-1 truncate" title={match.path}>
          {nameOf(match.path)}
        </span>
        {props.advice && <LevelChip advice={props.advice} />}
        <span class="shrink-0 font-medium tabular-nums">{format.size(match.size)}</span>
        <RevealButton path={match.path} onReveal={(target) => CleanupService.Reveal(target)} />
      </div>
      <p class="truncate text-xs text-gray-500">{match.path}</p>
      <p class="mt-0.5 text-xs text-gray-400">{t.searchHits(format.number(match.count), match.count)}</p>
      <ul class="mt-1 flex flex-col gap-1">
        {(match.hits ?? []).map((hit) => (
          <li class="flex items-baseline gap-3 text-sm">
            <span class="shrink-0 tabular-nums text-gray-500">{t.searchLine(hit.line)}</span>
            <code class="min-w-0 flex-1 truncate text-emerald-200/90" dir="ltr" title={hit.preview}>
              {hit.preview}
            </code>
          </li>
        ))}
      </ul>
    </li>
  );
}

function nameOf(path: string) {
  return path.slice(path.lastIndexOf("\\") + 1);
}

function folderOf(path: string) {
  const index = path.lastIndexOf("\\");
  if (index <= 0) return path;
  const folder = path.slice(0, index);
  // La raíz del disco conserva su diagonal: "C:" solo no es una carpeta del índice.
  return folder.endsWith(":") ? `${folder}\\` : folder;
}
