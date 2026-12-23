import { useEffect, useState } from "preact/hooks";
import { CleanupService, ScanService } from "../bindings/el-buscador";
import { RevealButton } from "./cleanup";
import { MenuRow } from "./menu";
import { useRowMenu } from "./rows";
import { AdviceText, LevelChip, type Advice } from "./advice";
import { useI18n } from "./i18n";
import { GroupedEntries, ViewToggle, byFolder, useStoredView, type ViewMode } from "./views";

type Report = Awaited<ReturnType<typeof ScanService.Changes>>;
type Change = NonNullable<Report["changes"]>[number];

// badgeStyle pinta el tipo de cambio con el color que le toca.
const badgeStyle: Record<string, string> = {
  grew: "bg-amber-950 text-amber-300",
  shrank: "bg-gray-800 text-gray-300",
  new: "bg-sky-950 text-sky-300",
  gone: "bg-gray-800 text-gray-400",
};

export function Growth() {
  const { t, format } = useI18n();
  const [report, setReport] = useState<Report | null>(null);
  const [failed, setFailed] = useState(false);
  const [view, setView] = useStoredView<ViewMode>("growth", "list");

  useEffect(() => {
    let current = true;
    ScanService.Changes()
      .then((next) => {
        if (current) setReport(next);
      })
      .catch((err) => {
        console.error(err);
        if (current) setFailed(true);
      });
    return () => {
      current = false;
    };
  }, []);

  if (failed) return <p class="py-6 text-red-300">{t.growthFailed}</p>;
  if (!report) return <p class="py-6 text-gray-400">{t.loading}</p>;
  if (!report.available) return <p class="py-6 text-gray-400">{t.growthUnavailable}</p>;

  const when = format.ago(report.previousAt);
  let summary: string;
  if (report.total > 0) {
    summary = t.growthGrew(format.size(report.total), when);
  } else if (report.total < 0) {
    summary = t.growthShrank(format.size(-report.total), when);
  } else {
    summary = t.growthSame(when);
  }

  const changes = report.changes ?? [];
  // El total del grupo es cuánto se movió: lo que subió, lo que se fue y lo
  // que llegó. Es la carpeta a la que conviene entrar.
  const moved = changes.map((change) => ({
    name: change.name,
    path: change.path,
    size: change.kind === "gone" ? change.before : change.kind === "new" ? change.size : Math.abs(change.delta),
  }));

  return (
    <div class="flex flex-col gap-3">
      <div class="flex flex-wrap items-center justify-between gap-2 py-2">
        <p class="text-sm font-medium" aria-live="polite">
          {summary}
        </p>
        <ViewToggle value={view} modes={["list", "folders"]} onChange={setView} />
      </div>
      {report.moreCount > 0 && <p class="text-xs text-gray-400">{t.growthMore(format.number(report.moreCount))}</p>}
      {view === "list" ? (
        <ul class="divide-y divide-gray-800/70">
          {changes.map((change) => (
            <ChangeRow key={change.path} change={change} advice={report.advice?.[change.path]} />
          ))}
        </ul>
      ) : (
        <GroupedEntries
          groups={byFolder(moved)}
          countLabel={t.countChanges}
          collapsed
          renderRows={(rows) => (
            <ul class="divide-y divide-gray-800/70">
              {rows.map((entry) => {
                const change = changes.find((item) => item.path === entry.path);
                if (!change) return null;
                return <ChangeRow key={change.path} change={change} advice={report.advice?.[change.path]} />;
              })}
            </ul>
          )}
        />
      )}
    </div>
  );
}

function ChangeRow(props: { change: Change; advice: Advice | undefined }) {
  const { change } = props;
  const { t, format } = useI18n();
  const advice = props.advice;
  const rowMenu = useRowMenu();
  const gone = change.kind === "gone";

  const badges: Record<string, string> = {
    new: t.growthBadgeNew,
    grew: t.growthBadgeGrew,
    shrank: t.growthBadgeShrank,
    gone: t.growthBadgeGone,
  };
  const delta =
    change.kind === "grew"
      ? `+${format.size(change.delta)}`
      : change.kind === "shrank"
        ? `−${format.size(-change.delta)}`
        : change.kind === "gone"
          ? `−${format.size(change.before)}`
          : format.size(change.size);

  return (
    <MenuRow label={t.rowMenu(change.name)} entries={() => rowMenu({ path: change.path, size: change.size, advice, gone })}>
      <div class="min-w-0 flex-1">
        <div class="flex items-baseline gap-3">
          <span class={`shrink-0 rounded-full px-2 py-0.5 text-xs font-medium ${badgeStyle[change.kind]}`}>{badges[change.kind]}</span>
          <span class="min-w-0 flex-1 truncate" title={change.path} dir="auto">
            {change.name}
          </span>
          <span class={`shrink-0 font-medium tabular-nums ${change.kind === "shrank" || change.kind === "gone" ? "text-gray-400" : ""}`}>
            {delta}
          </span>
        </div>
        <p class="truncate text-xs text-gray-500" dir="ltr">
          {change.path}
        </p>
        {advice && <AdviceText advice={advice} />}
      </div>
      {advice && <LevelChip advice={advice} />}
      {!gone && <RevealButton path={change.path} onReveal={(target) => CleanupService.Reveal(target)} />}
    </MenuRow>
  );
}
