import { createPortal } from "preact/compat";
import { useEffect, useRef, useState } from "preact/hooks";
import { PhotosService } from "../bindings/el-buscador";
import { BinOver, Finished, RevealButton, Running, focusRing, primaryButton, secondaryButton } from "./cleanup";
import { SuggestedBadge } from "./duplicates";
import { useI18n } from "./i18n";
import { Segmented, Spinner, elapsedText, useElapsed, useStoredView } from "./views";

type Report = Awaited<ReturnType<typeof PhotosService.Report>>;
type Group = NonNullable<Report["groups"]>[number];
type Copy = NonNullable<Group["photos"]>[number];
type SearchStatus = Awaited<ReturnType<typeof PhotosService.Status>>;
type CleanStatus = Awaited<ReturnType<typeof PhotosService.CleanStatus>>;
type BinSpace = Awaited<ReturnType<typeof PhotosService.BinSpace>>;
type Thumb = NonNullable<Awaited<ReturnType<typeof PhotosService.Thumbnails>>>[number];

const POLL_MS = 250;
const PAGE = 20;

// Kept guarda la foto que se conserva por grupo (la llave es la primera del grupo).
type Kept = Record<string, string[]>;

function groupKey(group: Group): string {
	return group.photos?.[0]?.path ?? "";
}

function photosOf(group: Group): Copy[] {
	return group.photos ?? [];
}

// Lo que se borraría: lo que no se conserva y no está bloqueado.
function toDelete(group: Group, keep?: string[]): Copy[] {
	if (!keep || keep.length === 0) return [];
	return photosOf(group).filter((copy) => !copy.locked && !keep.includes(copy.path));
}

/** La foto que sugerimos conservar: la más grande suele ser la de mejor calidad.
    Solo con ganadora clara; en empate de tamaño no se sugiere nada. */
function suggestedPhoto(photos: Copy[]): string | undefined {
	if (photos.length < 2) return undefined;
	const sorted = [...photos].sort((a, b) => b.size - a.size);
	return sorted[0].size > sorted[1].size ? sorted[0].path : undefined;
}

export function Photos(props: { onDialog: (open: boolean) => void; onCleaned: (paths: string[]) => void; onRescan: () => void }) {
	const { onDialog, onCleaned, onRescan } = props;
	const { t, format } = useI18n();	const [status, setStatus] = useState<SearchStatus | null>(null);
	const [report, setReport] = useState<Report | null>(null);
	const [failed, setFailed] = useState(false);
	const [kept, setKept] = useState<Kept>({});
	const [shown, setShown] = useState(PAGE);
	const [confirming, setConfirming] = useState(false);
	const [view, setView] = useStoredView<"grid" | "list">("photos", "grid");

	const searching = status?.state === "searching";

	async function refresh(next: SearchStatus) {
		if (next.state === "done") setReport(await PhotosService.Report());
		setStatus(next);
	}

	// Si ya hay una búsqueda de antes, la muestra en vez de ofrecer otra.
	useEffect(() => {
		PhotosService.Status()
			.then((next) => (next.state === "idle" ? undefined : refresh(next)))
			.catch(console.error);
	}, []);

	useEffect(() => {
		if (!searching) return;
		const timer = setInterval(() => {
			PhotosService.Status().then(refresh).catch(console.error);
		}, POLL_MS);
		return () => clearInterval(timer);
	}, [searching]);

	async function start() {
		setFailed(false);
		setReport(null);
		setKept({});
		setShown(PAGE);
		try {
			await PhotosService.Start();
			await refresh(await PhotosService.Status());
		} catch (err) {
			console.error(err);
			setFailed(true);
		}
	}

	const groups = (report?.groups ?? []).slice(0, shown);
	const anything = groups.some((group) => toDelete(group, kept[groupKey(group)]).length > 0);
	const chosen = groups.flatMap((group) => toDelete(group, kept[groupKey(group)]).map((copy) => copy.path));
	const chosenSize = groups.reduce(
		(total, group) => total + toDelete(group, kept[groupKey(group)]).reduce((sum, copy) => sum + copy.size, 0),
		0,
	);

	return (
		<div class="flex min-h-0 flex-1 flex-col gap-3">
			{!report && !searching && (
				<div class="flex flex-col items-center gap-4 py-10 text-center">
					<h2 class="text-lg font-semibold">{t.photosIntroTitle}</h2>
					<p class="max-w-2xl text-sm text-gray-400">{t.photosIntroBody}</p>
					<button type="button" onClick={start} class={primaryButton}>
						{t.photosStart}
					</button>
					{failed && <p class="text-red-300">{t.dupFailed}</p>}
				</div>
			)}
			{searching && status && (
				<div class="flex flex-col items-center gap-6 py-10 text-center" role="status">
					<SearchElapsed phase={status.progress.phase} done={status.progress.done} total={status.progress.total} current={status.progress.current} />
					<button type="button" onClick={() => PhotosService.Cancel().catch(console.error)} class={secondaryButton}>
						{t.cancel}
					</button>
				</div>
			)}
			{report && (
				<>
					<div class="flex flex-wrap items-center justify-between gap-2">
						<p class="text-sm font-medium" aria-live="polite">
							{(report.groups ?? []).length === 0
								? report.canceled ? t.dupStopped : t.photosNone
								: t.photosFound(format.size(report.reclaimable), format.number((report.groups ?? []).length))}
						</p>
						<Segmented
							label={t.photosViewGrid}
							value={view}
							options={[
								{ id: "grid", label: t.photosViewGrid, hint: t.photosIntroBody },
								{ id: "list", label: t.photosViewList, hint: t.viewListHint },
							]}
							onChange={setView}
						/>
					</div>
					{(report.groups ?? []).length > 0 && report.hashed > 0 && (
						<p class="text-xs text-gray-400">
							{t.photosSkippedNote(
								format.number(report.skippedCloud),
								format.number(report.skippedFormat),
								format.number(report.unreadable + report.tooBig + report.skippedSize),
							)}
						</p>
					)}
					{(report.groups ?? []).length === 0 ? (
						<p class="py-6 text-gray-400">{report.canceled ? t.dupStopped : t.photosNone}</p>
					) : (
						groups.map((group) => (
							<PhotoGroupRow
								key={groupKey(group)}
								group={group}
								view={view}
								kept={kept[groupKey(group)]}
								onKeep={(path) => setKept((current) => ({ ...current, [groupKey(group)]: [path] }))}
								onRemoved={(paths) => {
									onCleaned(paths);
									setKept((current) => {
										const next = { ...current };
										for (const key of Object.keys(next)) {
											next[key] = next[key].filter((kept) => !paths.includes(kept));
										}
										return next;
									});
								}}
							/>
						))
					)}
					{(report.groups ?? []).length > shown && (
						<button type="button" onClick={() => setShown(shown + PAGE)} class={secondaryButton}>
							{t.dupShowMore(format.number((report.groups ?? []).length - shown))}
						</button>
					)}
					{report.canceled && (report.groups ?? []).length > 0 && <p class="text-xs text-amber-200">{t.dupStopped}</p>}
					{anything && (
						<div class="sticky bottom-0 mt-3 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-gray-700 bg-gray-900 px-4 py-3" role="status">
							<p class="text-sm font-medium">{t.photosSelected(format.number(chosen.length), format.size(chosenSize))}</p>
							<div class="flex gap-2">
								<button type="button" onClick={() => setKept({})} class={secondaryButton}>
									{t.clearSelection}
								</button>
								<button
									type="button"
									class={primaryButton}
									onClick={() => {
										setConfirming(true);
										onDialog(true);
									}}
								>
									{t.cleanSelected}
								</button>
							</div>
						</div>
					)}
				</>
			)}
			{confirming && (
				createPortal(
					<CleanDialog
						groups={report?.groups ?? []}
						kept={kept}
						onClose={async () => {
							setConfirming(false);
							onDialog(false);
							setReport(await PhotosService.Report());
						}}
						onCleaned={onCleaned}
						onRescan={() => {
							setConfirming(false);
							onDialog(false);
							onRescan();
						}}
					/>,
					document.body,
				)
			)}
		</div>
	);
}

/** La búsqueda de fotos en curso, con su spinner y su reloj. */
function SearchElapsed(props: { phase: string; done: number; total: number; current: string }) {
	const { t, format } = useI18n();
	const seconds = useElapsed();
	return (
		<div>
			<Spinner class="mx-auto mb-4 block" />
			<h2 class="text-lg font-semibold">{props.phase === "compare" ? t.photosComparing : t.photosHashing}</h2>
			<p class="mt-2 text-gray-400">
				{t.photosProgress(format.number(props.done), format.number(props.total))}
				{seconds > 0 && ` · ${t.elapsed(elapsedText(seconds))}`}
			</p>
			<p class="mt-2 max-w-2xl truncate text-xs text-gray-500" dir="ltr" title={props.current}>
				{props.current}
			</p>
		</div>
	);
}

function PhotoGroupRow(props: {
	group: Group;
	view: "grid" | "list";
	kept?: string[];
	onKeep: (path: string) => void;
	onRemoved: (paths: string[]) => void;
}) {
	const { group, view, kept, onKeep } = props;
	if (view === "grid") return <ThumbGroup group={group} kept={kept} onKeep={onKeep} />;
	return <ListGroup group={group} kept={kept} onKeep={onKeep} />;
}

/** El grupo en mosaico: miniaturas de verdad, con el radio de conservar sobre
    cada foto. Las miniaturas se piden por grupo y quedan en caché de disco. */
function ThumbGroup(props: { group: Group; kept?: string[]; onKeep: (path: string) => void }) {
	const { group, kept, onKeep } = props;
	const { t, format } = useI18n();
	const photos = photosOf(group);
	const suggestion = suggestedPhoto(photos);
	const [thumbs, setThumbs] = useState<Record<string, Thumb>>({});

	useEffect(() => {
		let current = true;
		PhotosService.Thumbnails(photos.map((photo) => photo.path), 256)
			.then((results) => {
				if (current && results) {
					const next: Record<string, Thumb> = {};
					for (const thumb of results) next[thumb.path] = thumb;
					setThumbs(next);
				}
			})
			.catch(console.error);
		return () => {
			current = false;
		};
	}, [group]);

	return (
		<section class="rounded-lg border border-gray-800 bg-gray-900/40 px-3 py-2">
			<p class="px-1 pb-1 text-sm font-medium">{t.photosCopies(format.number(photos.length), format.size(group.size))}</p>
			<div class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-2 px-1 pb-1">
				{photos.map((copy) => {
					const keptThis = kept?.includes(copy.path);
					const thumb = thumbs[copy.path];
					const suggested = !keptThis && suggestion === copy.path;
					return (
						<div key={copy.path} class={`rounded-lg border p-1 ${keptThis ? "border-emerald-400" : copy.locked ? "border-red-900/70" : "border-gray-800"}`}>
							<label class="block cursor-pointer">
								<input
									type="radio"
									class="sr-only"
									checked={!!keptThis}
									onChange={() => onKeep(copy.path)}
									aria-label={t.dupKeepLegend(copy.path)}
								/>
								<div class="relative aspect-square overflow-hidden rounded bg-gray-950">
									{!thumb && <div class="absolute inset-0 animate-pulse bg-gray-800" aria-hidden="true" />}
									{thumb?.state === "ok" && thumb.data && (
										<img src={thumb.data} alt={copy.path.slice(copy.path.lastIndexOf("\\") + 1)} class="h-full w-full object-cover" loading="lazy" />
									)}
									{thumb && thumb.state === "cloud" && <TileNote text={t.photosThumbCloud} mark="☁" />}
									{thumb && thumb.state !== "ok" && thumb.state !== "cloud" && <TileNote text={t.photosThumbError} mark="!" />}
									{suggested && (
										<span class="absolute left-1 top-1 z-10">
											<SuggestedBadge hint={t.photosSuggestedHint} />
										</span>
									)}
									<div class="absolute right-1 top-1 z-10 rounded bg-gray-950/80">
										<RevealButton path={copy.path} onReveal={(target) => PhotosService.Reveal(target)} />
									</div>
								</div>
							</label>
							<div class="mt-1 flex items-baseline justify-between gap-1">
								<span class="min-w-0 flex-1 truncate text-xs text-gray-300" title={copy.path} dir="auto">
									{copy.path.slice(copy.path.lastIndexOf("\\") + 1)}
								</span>
								<span class="shrink-0 text-xs tabular-nums text-gray-500">{format.size(copy.size)}</span>
							</div>
							{keptThis && <p class="text-xs text-emerald-300">{t.dupKeeping}</p>}
							{!keptThis && !copy.locked && <p class="text-xs text-gray-500">{t.dupRemoving}</p>}
							{copy.locked === "tracked" && <p class="text-xs text-red-300">{t.dupLockedGit}</p>}
							{copy.locked === "keep" && <p class="text-xs text-red-300">{t.dupLockedKeep}</p>}
							{copy.locked === "manual" && <p class="text-xs text-red-300">{t.dupLockedManual}</p>}
							{copy.synced && copy.size > 0 && <p class="text-xs text-gray-500">{t.dupSynced}</p>}
						</div>
					);
				})}
			</div>
		</section>
	);
}

/** Tile sin imagen: la foto está solo en la nube o no se pudo leer. */
function TileNote({ text, mark }: { text: string; mark: string }) {
	return (
		<div class="absolute inset-0 flex flex-col items-center justify-center gap-1 p-2 text-center" title={text}>
			<span class="text-lg text-gray-500" aria-hidden="true">
				{mark}
			</span>
			<span class="text-[10px] text-gray-400">{text}</span>
		</div>
	);
}

function ListGroup(props: { group: Group; kept?: string[]; onKeep: (path: string) => void }) {
	const { group, kept, onKeep } = props;
	const { t, format } = useI18n();
	const photos = photosOf(group);
	const suggestion = suggestedPhoto(photos);

	return (
		<section class="rounded-lg border border-gray-800 bg-gray-900/40 px-3 py-2">
			<p class="px-1 pb-1 text-sm font-medium">{t.photosCopies(format.number(photos.length), format.size(group.size))}</p>
			<ul class="divide-y divide-gray-800/70">
				{photos.map((copy) => {
					const keptThis = kept?.includes(copy.path);
					return (
						<li key={copy.path} class="flex items-start gap-2 px-1 py-2">
							<input
								type="radio"
								checked={!!keptThis}
								onChange={() => onKeep(copy.path)}
								aria-label={t.dupKeepLegend(copy.path)}
								class={`mt-1 h-4 w-4 shrink-0 cursor-pointer accent-emerald-400 ${focusRing}`}
							/>
							<div class="min-w-0 flex-1">
								<div class="flex items-baseline gap-3">
									<span class="min-w-0 flex-1 truncate" title={copy.path} dir="auto">
										{copy.path.slice(copy.path.lastIndexOf("\\") + 1)}
									</span>
									<span class="shrink-0 text-xs text-gray-500" dir="ltr">
										{format.number(copy.width)}×{format.number(copy.height)}
									</span>
									<span class="shrink-0 font-medium tabular-nums">{format.size(copy.size)}</span>
								</div>
								<p class="truncate text-xs text-gray-500" dir="ltr">
									{copy.path}
								</p>
								{!keptThis && suggestion === copy.path && <p class="mt-0.5"><SuggestedBadge hint={t.photosSuggestedHint} /></p>}
								{keptThis && <p class="text-xs text-emerald-300">{t.dupKeeping}</p>}
								{!keptThis && !copy.locked && <p class="text-xs text-gray-500">{t.dupRemoving}</p>}
								{copy.locked === "tracked" && <p class="text-xs text-red-300">{t.dupLockedGit}</p>}
								{copy.locked === "keep" && <p class="text-xs text-red-300">{t.dupLockedKeep}</p>}
								{copy.locked === "manual" && <p class="text-xs text-red-300">{t.dupLockedManual}</p>}
								{copy.synced && copy.size > 0 && <p class="text-xs text-gray-500">{t.dupSynced}</p>}
							</div>
							<RevealButton path={copy.path} onReveal={(target) => PhotosService.Reveal(target)} />
						</li>
					);
				})}
			</ul>
		</section>
	);
}

// CleanDialog es el mismo diálogo de la limpieza guiada, con los totales de
// fotos: cada grupo pesa distinto, así que la suma va foto por foto.
function CleanDialog(props: { groups: Group[]; kept: Kept; onClose: () => void; onCleaned: (paths: string[]) => void; onRescan: () => void }) {
	const { groups, kept, onClose, onCleaned, onRescan } = props;
	const { t, format } = useI18n();
	const [reviewed, setReviewed] = useState(false);
	const [bin, setBin] = useState<BinSpace | null>(null);
	const [status, setStatus] = useState<CleanStatus | null>(null);
	const [failed, setFailed] = useState(false);
	const reported = useRef(false);
	const cancelRef = useRef<HTMLButtonElement>(null);

	const decided = groups
		.map((group) => ({ group, keep: kept[groupKey(group)] ?? [], remove: toDelete(group, kept[groupKey(group)]) }))
		.filter((item) => item.remove.length > 0);
	const total = decided.reduce((sum, item) => sum + item.remove.reduce((acc, copy) => acc + copy.size, 0), 0);
	const synced = decided.some((item) => item.remove.some((copy) => copy.synced));

	const running = status?.state === "running";
	const done = status?.state === "done";

	useEffect(() => cancelRef.current?.focus(), []);

	useEffect(() => {
		PhotosService.BinSpace().then(setBin).catch(console.error);
	}, []);

	const overBin = !!bin && bin.known && total > bin.room;

	useEffect(() => {
		if (!running) return;
		const timer = setInterval(() => {
			PhotosService.CleanStatus().then(setStatus).catch(console.error);
		}, POLL_MS);
		return () => clearInterval(timer);
	}, [running]);

	useEffect(() => {
		if (!done || reported.current || !status) return;
		reported.current = true;
		onCleaned((status.outcomes ?? []).filter((o) => o.status === "done").map((o) => o.path));
	}, [done]);

	useEffect(() => {
		function onKey(event: KeyboardEvent) {
			if (event.key === "Escape" && !running) onClose();
		}
		document.addEventListener("keydown", onKey);
		return () => document.removeEventListener("keydown", onKey);
	}, [running]);

	async function start() {
		try {
			await PhotosService.Clean(decided.map((item) => ({ keep: item.keep[0], delete: item.remove.map((copy) => copy.path) })));
			setStatus(await PhotosService.CleanStatus());
		} catch (err) {
			console.error(err);
			setFailed(true);
		}
	}

	let body;
	if (status && done) {
		body = <Finished status={status} onClose={onClose} onRescan={onRescan} />;
	} else if (status) {
		body = <Running status={status} onStop={() => PhotosService.CancelClean().catch(console.error)} />;
	} else {
		body = (
			<>
				<h2 id="photos-clean-title" class="text-xl font-semibold">
					{t.confirmTitle(format.size(total))}
				</h2>
				<p class="mt-1 text-sm text-gray-300">{t.photosConfirmIntro}</p>
				{synced && (
					<p class="mt-3 rounded-lg bg-red-950/70 px-3 py-2 text-sm text-red-200" role="alert">
						{t.syncedWarning}
					</p>
				)}
				{failed && <p class="mt-3 text-sm text-red-300">{t.dupFailed}</p>}
				{overBin && bin && <BinOver total={total} room={bin.room} />}
				<div class="mt-3 min-h-0 flex-1 overflow-y-auto">
					<ul class="divide-y divide-gray-800">
						{decided.map((item) => (
							<li key={item.group.photos?.[0]?.path ?? ""} class="py-2">
								{item.keep.map((path) => (
									<p key={path} class="text-sm break-all text-emerald-300">
										{t.dupKeeping}: {path}
									</p>
								))}
								{item.remove.map((copy) => (
									<p key={copy.path} class="mt-0.5 text-sm break-all text-gray-200">
										{t.dupRemoving}: {copy.path} <span class="tabular-nums text-gray-400">({format.size(copy.size)})</span>
									</p>
								))}
							</li>
						))}
					</ul>
				</div>
				<label class="mt-3 flex cursor-pointer items-start gap-2 rounded-lg bg-amber-950/60 px-3 py-2 text-sm text-amber-100">
					<input type="checkbox" class="mt-0.5 accent-amber-300" checked={reviewed} onChange={(event) => setReviewed(event.currentTarget.checked)} />
					{t.photosReviewConfirm}
				</label>
				<div class="mt-4 flex justify-end gap-2">
					<button ref={cancelRef} type="button" class={secondaryButton} onClick={onClose}>
						{t.cancel}
					</button>
					<button type="button" class={primaryButton} disabled={!reviewed || overBin || !bin} onClick={start}>
						{t.confirmAction}
					</button>
				</div>
			</>
		);
	}

	return createPortal(
		<div
			class="fixed inset-0 z-50 flex flex-col bg-gray-950/95 p-6"
			role="dialog"
			aria-modal="true"
			aria-labelledby="photos-clean-title"
		>
			<div class="mx-auto flex min-h-0 w-full max-w-2xl flex-1 flex-col">{body}</div>
		</div>,
		document.body,
	);
}
