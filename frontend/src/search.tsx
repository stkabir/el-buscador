import { useEffect, useRef, useState } from "preact/hooks";
import { CleanupService, SearchService } from "../bindings/el-buscador";
import { RevealButton, focusRing, primaryButton, secondaryButton } from "./cleanup";
import { LevelChip, type Advice } from "./advice";
import { useI18n } from "./i18n";
import { MenuRow } from "./menu";
import { useRowMenu } from "./rows";
import { separator } from "./system";
import { failToast } from "./toast";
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

/** focusKey cambia con cada Ctrl+F: pone el cursor en el cuadro de búsqueda. */
export function Search({ simple, focusKey }: { simple?: boolean; focusKey: number }) {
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
      {mode === "name" || simple ? <NameFinder simple={simple} focusKey={focusKey} /> : <ContentFinder focusKey={focusKey} />}
    </div>
  );
}

function useFocusOn(key: number) {
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (key > 0) input.current?.focus();
  }, [key]);
  return input;
}

const sizeChips = [0, 100 * MB, GB];
const extChips = ["", "iso", "zip", "mp4", "log", "txt"];

function NameFinder({ simple, focusKey }: { simple?: boolean; focusKey: number }) {
  const { t, format } = useI18n();
  const [query, setQuery] = useState("");
  const input = useFocusOn(focusKey);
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
  const [filtersOpen, setFiltersOpen] = useState(false);
  const active = [
    ...(minSize > 0 ? [{ label: sizeLabels[sizeChips.indexOf(minSize)], clear: () => setMinSize(0) }] : []),
    ...(ext ? [{ label: extLabels[extChips.indexOf(ext)], clear: () => setExt("") }] : []),
  ];

  return (
    <>
      <input
        ref={input}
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

      <details class="text-sm text-gray-300" onToggle={(event) => setFiltersOpen(event.currentTarget.open)}>
        <summary class={`w-fit cursor-pointer rounded select-none hover:text-white ${focusRing}`}>
          {active.length > 0 ? t.filtersActive(active.length) : t.searchAdvanced}
        </summary>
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
      {!filtersOpen && active.length > 0 && (
        <div class="-mt-1 flex flex-wrap gap-2">
          {active.map((filter) => (
            <button
              key={filter.label}
              type="button"
              onClick={filter.clear}
              aria-label={t.filterRemove(filter.label)}
              title={t.filterRemove(filter.label)}
              class={`flex cursor-pointer items-center gap-2 rounded-lg border border-emerald-400 px-3 py-1 text-sm text-white hover:bg-gray-800 ${focusRing}`}
            >
              {filter.label}
              <span class="text-gray-400" aria-hidden="true">
                ✕
              </span>
            </button>
          ))}
        </div>
      )}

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
                <NameRow key={entry.path} entry={entry} advice={result?.advice?.[entry.path]} />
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
                    <NameRow key={entry.path} entry={entry} advice={result?.advice?.[entry.path]} />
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

function NameRow(props: { entry: NameEntry; advice: Advice | undefined }) {
  const { entry, advice } = props;
  const rowMenu = useRowMenu();
  const { t, format } = useI18n();
  const size = entry.size + entry.cloud;

  return (
    <MenuRow label={t.rowMenu(entry.name)} entries={() => rowMenu({ path: entry.path, size: entry.size, isDir: entry.isDir, advice })}>
      <div class="min-w-0 flex-1">
        <div class="flex items-baseline gap-4">
          <span class="min-w-0 flex-1 truncate" title={entry.path}>
            {entry.isDir && <span class="sr-only">{t.folderPrefix}</span>}
            {entry.name}
          </span>
          {advice && <LevelChip advice={advice} />}
          <span class="shrink-0 font-medium tabular-nums">
            {entry.size === 0 && entry.cloud > 0 ? t.inCloud : format.size(size)}
          </span>
        </div>
        <p class="truncate text-xs text-gray-500">{entry.path}</p>
      </div>
      <RevealButton path={entry.path} onReveal={(target) => CleanupService.Reveal(target)} />
    </MenuRow>
  );
}

function ContentFinder({ focusKey }: { focusKey: number }) {
  const { t, format } = useI18n();
  const [query, setQuery] = useState("");
  const input = useFocusOn(focusKey);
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
        ref={input}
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
          <button type="button" onClick={() => SearchService.CancelContent().catch(failToast(t.actionFailed))} class={secondaryButton}>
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
  const { match, advice } = props;
  const { t, format } = useI18n();
  const rowMenu = useRowMenu();

  return (
    <MenuRow label={t.rowMenu(nameOf(match.path))} entries={() => rowMenu({ path: match.path, size: match.size, advice })}>
      <div class="min-w-0 flex-1">
        <div class="flex items-baseline gap-4">
          <span class="min-w-0 flex-1 truncate" title={match.path}>
            {nameOf(match.path)}
          </span>
          {advice && <LevelChip advice={advice} />}
          <span class="shrink-0 font-medium tabular-nums">{format.size(match.size)}</span>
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
      </div>
      <RevealButton path={match.path} onReveal={(target) => CleanupService.Reveal(target)} />
    </MenuRow>
  );
}

function nameOf(path: string) {
  return path.slice(path.lastIndexOf(separator) + 1);
}
