import { useEffect, useRef, useState } from "preact/hooks";
import { CleanupService, PerformanceService } from "../bindings/el-buscador";
import { chipStyles } from "./advice";
import { primaryButton, secondaryButton, focusRing } from "./cleanup";
import { DIALOG_TITLE, Dialog } from "./dialog";
import { useI18n } from "./i18n";
import { failToast } from "./toast";

type Report = Awaited<ReturnType<typeof PerformanceService.Recommendations>>;
type Suggestion = NonNullable<Report["suggestions"]>[number];
type Startup = NonNullable<Report["startups"]>[number];

// pending es lo que está por hacerse: nada cambia sin el paso de confirmación.
type Pending = { kind: "apply" | "revert" | "restore"; rec: Suggestion } | { kind: "startup-off" | "startup-on"; entry: Startup };

export function Performance(props: { onOpen: (tab: "dev" | "dups") => void; onExplore: (path: string) => void; simple?: boolean }) {
	const { t, format } = useI18n();
	const [report, setReport] = useState<Report | null>(null);
	const [failed, setFailed] = useState(false);
	const [busy, setBusy] = useState(false);
	const [pending, setPending] = useState<Pending | null>(null);

	// Ajustes que cambian la apariencia o el comportamiento de Windows sin
	// liberar disco: solo se muestran en la vista avanzada.
	const cosmetic = new Set(["transparency", "animations", "menu-delay", "game-dvr", "power-plan"]);

	function reload() {
		PerformanceService.Recommendations()
			.then((next) => setReport(next))
			.catch(console.error);
	}

	useEffect(() => {
		let current = true;
		PerformanceService.Recommendations()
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

	if (failed) return <p class="py-6 text-red-300">{t.perfFailed}</p>;
	if (!report) return <p class="py-6 text-gray-400">{t.loading}</p>;

	const all = report.suggestions ?? [];
	const recs = props.simple ? all.filter((rec) => !cosmetic.has(rec.id)) : all;
	const hidden = all.length - recs.length;

	async function run(perform: () => Promise<unknown>) {
		setBusy(true);
		try {
			await perform();
			setPending(null);
			reload();
		} catch (err) {
			console.error(err);
			setPending(null);
			setFailed(true);
		} finally {
			setBusy(false);
		}
	}

	async function confirmAction() {
		if (!pending) return;
		switch (pending.kind) {
			case "apply":
				await run(() => PerformanceService.Apply(pending.rec.id));
				return;
			case "revert":
				await run(() => PerformanceService.Revert(pending.rec.id));
				return;
			case "restore":
				await run(() => PerformanceService.Restore(pending.rec.id));
				return;
			case "startup-off":
				await run(() => PerformanceService.SetStartup(pending.entry.name, pending.entry.scope, pending.entry.kind, false));
				return;
			case "startup-on":
				await run(() => PerformanceService.SetStartup(pending.entry.name, pending.entry.scope, pending.entry.kind, true));
		}
	}

	return (
		<div class="flex flex-col gap-3">
			{report.total > 0 && <p class="text-sm text-gray-400">{t.perfFreeNote(format.size(report.free), format.size(report.total))}</p>}
			{recs.length === 0 && hidden === 0 && <p class="py-6 text-gray-400">{t.perfNothing}</p>}
			{hidden > 0 && <p class="text-xs text-gray-500">{t.perfSimpleNote}</p>}
			<ul class="divide-y divide-gray-800/70">
				{recs.map((rec) => (
					<SuggestionRow
						key={rec.id}
						rec={rec}
						startups={rec.id === "startup-apps" ? (report.startups ?? []) : []}
						onOpen={props.onOpen}
						onExplore={props.onExplore}
						onAsk={(kind) => setPending({ kind, rec })}
						onStartupAsk={(entry, kind) => setPending({ kind, entry })}
					/>
				))}
			</ul>
			{pending && (
				<Confirm pending={pending} busy={busy} onCancel={() => setPending(null)} onConfirm={confirmAction} />
			)}
		</div>
	);
}

function SuggestionRow(props: {
	rec: Suggestion;
	startups: Startup[];
	onOpen: (tab: "dev" | "dups") => void;
	onExplore: (path: string) => void;
	onAsk: (kind: "apply" | "revert" | "restore") => void;
	onStartupAsk: (entry: Startup, kind: "startup-off" | "startup-on") => void;
}) {
	const { rec, onOpen, onExplore, onAsk, onStartupAsk } = props;
	const { t, format, lang } = useI18n();

	let action = null;
	switch (rec.action) {
		case "dev":
			action = <button type="button" onClick={() => onOpen("dev")} class={secondaryButton}>{t.perfSeeDev}</button>;
			break;
		case "dups":
			action = <button type="button" onClick={() => onOpen("dups")} class={secondaryButton}>{t.perfSeeDups}</button>;
			break;
		case "explore":
			action = <button type="button" onClick={() => onExplore(rec.path)} class={secondaryButton}>{t.seeInExplore}</button>;
			break;
		case "bin":
			action = (
				<button
					type="button"
					onClick={() => CleanupService.OpenRecycleBin().catch(failToast(t.binFailed))}
					class={`shrink-0 cursor-pointer rounded border border-gray-700 px-2 py-0.5 text-xs text-gray-300 hover:bg-gray-800 ${focusRing}`}
				>
					{t.openBin}
				</button>
			);
			break;
	}
	if (action === null && !rec.needsAdmin && rec.state !== "info") {
		if (rec.state === "available") {
			action = (
				<button type="button" onClick={() => onAsk("apply")} class={primaryButton}>
					{t.perfApply}
				</button>
			);
		} else if (rec.state === "applied") {
			action = (
				<button type="button" onClick={() => onAsk(rec.canRevert ? "revert" : "restore")} class={secondaryButton}>
					{rec.canRevert ? t.perfUndo : t.perfRestore}
				</button>
			);
		}
	}

	return (
		<li class="px-2 py-2">
			<div class="flex items-baseline gap-4">
				<span class="min-w-0 flex-1 font-medium" dir="auto">
					{rec.title[lang]}
				</span>
				{rec.level !== "keep" && <Chip level={rec.level} />}
				{rec.size > 0 && <span class="shrink-0 font-medium tabular-nums">{format.size(rec.size)}</span>}
			</div>
			<p class="mt-0.5 text-xs text-gray-400" dir="auto">
				{rec.detail[lang]}
				{rec.needsAdmin && ` ${t.perfNeedsAdmin}.`}
			</p>
			{(action || rec.state === "applied") && (
				<div class="mt-2 flex items-center gap-2">
					{action}
					{rec.state === "applied" && <span class="text-xs text-emerald-300">{t.perfApplied}</span>}
				</div>
			)}
			{rec.id === "startup-apps" && props.startups.length > 0 && <StartupList startups={props.startups} onAsk={onStartupAsk} />}
		</li>
	);
}

function Chip({ level }: { level: string }) {
	const { t } = useI18n();
	const labels: Record<string, string> = { safe: t.levelSafe, review: t.levelReview, keep: t.levelKeep };
	return <span class={`shrink-0 rounded-full px-2 py-0.5 text-xs font-medium ${chipStyles[level]}`}>{labels[level]}</span>;
}

function StartupList({ startups, onAsk }: { startups: Startup[]; onAsk: (entry: Startup, kind: "startup-off" | "startup-on") => void }) {
	const { t } = useI18n();
	return (
		<ul class="mt-3 ml-2 flex flex-col gap-1 border-l border-gray-800 pl-3">
			{startups.map((entry) => (
				<li key={`${entry.scope}-${entry.kind}-${entry.name}`} class="flex items-baseline gap-3 text-sm">
					<input
						type="checkbox"
						checked={entry.enabled}
						disabled={!entry.canToggle}
						aria-label={t.perfStartupToggle(entry.name)}
						onChange={() => onAsk(entry, entry.enabled ? "startup-off" : "startup-on")}
						class={`mt-1 h-4 w-4 shrink-0 cursor-pointer accent-emerald-400 ${focusRing} ${entry.canToggle ? "" : "cursor-not-allowed opacity-40"}`}
					/>
					<span class="min-w-0 flex-1 truncate" title={entry.command} dir="ltr">
						{entry.name}
					</span>
					<span class={`shrink-0 text-xs ${entry.enabled ? "text-gray-400" : "text-amber-300"}`}>
						{entry.enabled ? t.perfStartupEnabled : t.perfStartupDisabled}
					</span>
					{entry.scope === "system" && <span class="shrink-0 text-xs text-gray-500">{t.perfStartupSystemNote}</span>}
				</li>
			))}
		</ul>
	);
}

function Confirm(props: {
	pending: Pending;
	busy: boolean;
	onCancel: () => void;
	onConfirm: () => Promise<void>;
}) {
	const { t, lang } = useI18n();
	const pending = props.pending;
	const cancelRef = useRef<HTMLButtonElement>(null);
	useEffect(() => cancelRef.current?.focus(), []);
	let title = "";
	let body = "";
	switch (pending.kind) {
		case "apply":
			title = pending.rec.title[lang];
			body = t.perfConfirmBody;
			break;
		case "revert":
			title = `${pending.rec.title[lang]}: ${t.perfUndo}`;
			body = t.perfConfirmUndoBody;
			break;
		case "restore":
			title = `${pending.rec.title[lang]}: ${t.perfRestore}`;
			body = t.perfConfirmUndoBody;
			break;
		case "startup-off":
			title = t.perfConfirmStartupOff(pending.entry.name);
			body = t.perfConfirmStartupBody;
			break;
		case "startup-on":
			title = t.perfConfirmStartupOn(pending.entry.name);
			body = t.perfConfirmStartupBody;
			break;
	}
	const actionLabel = pending.kind === "revert" ? t.perfUndo : pending.kind === "restore" ? t.perfRestore : t.perfApply;
	return (
		<Dialog locked={props.busy} onClose={props.onCancel} class="max-w-md">
			<h2 id={DIALOG_TITLE} class="text-lg font-semibold" dir="auto">
				{title}
			</h2>
			<p class="mt-2 text-sm text-gray-300" dir="auto">
				{body}
			</p>
			<div class="mt-5 flex justify-end gap-2">
				<button ref={cancelRef} type="button" onClick={props.onCancel} disabled={props.busy} class={secondaryButton}>
					{t.cancel}
				</button>
				<button type="button" onClick={props.onConfirm} disabled={props.busy} class={primaryButton}>
					{actionLabel}
				</button>
			</div>
		</Dialog>
	);
}
