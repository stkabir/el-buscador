import { createContext } from "preact";
import { useContext, useEffect, useState } from "preact/hooks";
import { SystemService, UpdateService } from "../bindings/el-buscador";
import { focusRing } from "./cleanup";
import { useI18n, type Dictionary } from "./i18n";
import type { MenuAction } from "./menu";
import { system } from "./system";
import { failToast, showToast } from "./toast";

type Status = Awaited<ReturnType<typeof UpdateService.Status>>;

const POLL_MS = 500;

/** Lo que comparten la barra de aviso, la versión y el menú. */
export function useUpdates(t: Dictionary) {
  const [status, setStatus] = useState<Status | null>(null);
  const [hidden, setHidden] = useState(false);

  useEffect(() => {
    // La versión instalada se sabe al instante; revisar tarda lo que tarde la red.
    // Revisar no debe estorbar el arranque, y sin internet no pasa nada.
    UpdateService.Status()
      .then((next) => {
        setStatus(next);
        return system.selfUpdate ? UpdateService.Check() : next;
      })
      .then(setStatus)
      .catch(console.error);
  }, []);

  const active = status?.state === "available" || status?.state === "failed" || status?.state === "installing";
  useEffect(() => {
    if (!active) return;
    const timer = setInterval(() => {
      UpdateService.Status().then(setStatus).catch(console.error);
    }, POLL_MS);
    return () => clearInterval(timer);
  }, [active]);

  async function check() {
    try {
      const next = await UpdateService.Check();
      setStatus(next);
      setHidden(false);
      if (next.state !== "available") showToast(t.updateNone);
    } catch (err) {
      failToast(t.actionFailed)(err);
    }
  }

  async function install() {
    try {
      await UpdateService.Install();
      setStatus(await UpdateService.Status());
    } catch (err) {
      failToast(t.updateFailed)(err);
    }
  }

  return { status, active, hidden, hide: () => setHidden(true), check, install };
}

export const Updates = createContext<ReturnType<typeof useUpdates> | null>(null);

/** La opción del menú, con la versión instalada a la derecha. */
export function useUpdateEntry(): MenuAction {
  const { t } = useI18n();
  const updates = useContext(Updates);
  const status = updates?.status;
  const value = status?.version === "dev" ? "dev" : status?.version;
  // Sin actualización propia, las versiones nuevas se descargan a mano.
  if (!system.selfUpdate) {
    return {
      id: "update",
      label: t.updatePage,
      icon: "update",
      value,
      action: () => void SystemService.OpenReleases().catch(failToast(t.actionFailed)),
    };
  }
  return {
    id: "update",
    label: t.updateCheck,
    icon: "update",
    value,
    // En desarrollo no hay contra qué comparar, y revisar no debe pisar una instalación.
    disabled: !status || status.version === "dev" || status.state === "installing" || status.state === "checking",
    action: () => void updates?.check(),
  };
}

/** Avisa si hay versión nueva. Nada se instala sin que el usuario lo pida. */
export function UpdateBar() {
  const { t, format } = useI18n();
  const updates = useContext(Updates);
  if (!updates) return null;
  const { status, active, hidden, hide, install } = updates;
  const installing = status?.state === "installing";

  if (!status || !active || hidden) return null;

  const percent = status.total > 0 ? Math.round((status.written / status.total) * 100) : 0;

  const button = `shrink-0 cursor-pointer rounded-md border border-emerald-400/60 px-3 py-1 text-xs font-medium hover:bg-emerald-400/10 disabled:cursor-not-allowed disabled:opacity-40 ${focusRing}`;

  return (
    <div class="flex flex-wrap items-center gap-3 bg-emerald-950 px-6 py-2 text-sm text-emerald-100" role="status">
      {installing ? (
        <p class="flex-1">{status.total > 0 && percent < 100 ? t.updateDownloading(format.number(percent)) : t.updateRestarting}</p>
      ) : status.state === "failed" ? (
        <>
          <p class="min-w-0 flex-1">{t.updateFailed}</p>
          <button type="button" class={button} disabled={status.busy} onClick={install}>
            {t.updateRetry}
          </button>
        </>
      ) : (
        <>
          <p class="min-w-0 flex-1">
            {t.updateAvailable(status.available)}
            {status.busy && ` ${t.updateBusy}`}
          </p>
          <button type="button" class={button} disabled={status.busy} onClick={install}>
            {t.updateAction}
          </button>
        </>
      )}
      {!installing && (
        <button type="button" class={`shrink-0 cursor-pointer rounded px-2 py-1 text-xs text-emerald-200 hover:bg-emerald-400/10 ${focusRing}`} onClick={hide}>
          {t.updateLater}
        </button>
      )}
    </div>
  );
}

/** Muestra la versión instalada, útil para reportar un problema. */
export function VersionNote() {
  const { t } = useI18n();
  const version = useContext(Updates)?.status?.version;
  if (!version) return null;
  return <p class="mt-2 text-xs text-gray-500">{version === "dev" ? t.versionDev : t.version(version)}</p>;
}
