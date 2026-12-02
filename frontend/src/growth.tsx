import { useEffect, useState } from "preact/hooks";
import { CleanupService, ScanService } from "../bindings/el-buscador";
import { RevealButton } from "./cleanup";
import { AdviceText, LevelChip, type Advice } from "./advice";
import { useI18n } from "./i18n";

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

  return (
    <div class="flex flex-col gap-3">
      <p class="py-2 text-sm font-medium" aria-live="polite">
        {summary}
      </p>
      {report.moreCount > 0 && <p class="text-xs text-gray-400">{t.growthMore(format.number(report.moreCount))}</p>}
      <ul class="divide-y divide-gray-800/70">
        {(report.changes ?? []).map((change) => (
          <ChangeRow key={change.path} change={change} advice={report.advice?.[change.path]} />
        ))}
      </ul>
    </div>
  );
}

function ChangeRow(props: { change: Change; advice: Advice | undefined }) {
  const { change } = props;
  const { t, format } = useI18n();
  const advice = props.advice;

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
    <li class="flex items-start gap-2 px-2 py-2">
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
      <RevealButton path={change.path} onReveal={(target) => CleanupService.Reveal(target)} />
    </li>
  );
}
