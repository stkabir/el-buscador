import { ScanService } from "../bindings/el-buscador";
import { useI18n } from "./i18n";

type Summary = Awaited<ReturnType<typeof ScanService.Summary>>;
export type Advice = NonNullable<Summary["dev"]["findings"]>[number]["advice"];
export type AdviceMap = Summary["advice"];

export const chipStyles: Record<string, string> = {
  safe: "bg-emerald-950 text-emerald-300",
  review: "bg-amber-950 text-amber-300",
  keep: "bg-red-950 text-red-300",
};

export function LevelChip({ advice }: { advice: Advice }) {
  const { t } = useI18n();
  const labels: Record<string, string> = { safe: t.levelSafe, review: t.levelReview, keep: t.levelKeep };
  const hints: Record<string, string> = { safe: t.levelSafeHint, review: t.levelReviewHint, keep: t.levelKeepHint };
  return (
    <span
      class={`shrink-0 rounded-full px-2 py-0.5 text-xs font-medium ${chipStyles[advice.level]}`}
      title={hints[advice.level]}
    >
      {labels[advice.level]}
    </span>
  );
}

export function AdviceText({ advice }: { advice: Advice }) {
  const { lang } = useI18n();
  const action = advice.action[lang];
  return (
    <p class="mt-0.5 text-xs text-gray-400">
      {advice.reason[lang]}
      {action && ` ${action}`}
    </p>
  );
}
