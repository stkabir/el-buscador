import { createPortal } from "preact/compat";
import { useEffect, useState } from "preact/hooks";
import { useI18n } from "./i18n";

// Avisos breves que se cierran solos. Son para acciones del usuario: algo que se
// hizo sin que se vea en pantalla, o que no se pudo hacer. Los errores de sondeo
// se quedan en la consola.
type Toast = { id: number; text: string; error: boolean };

const SHORT_MS = 3000;
const ERROR_MS = 7000;

let nextId = 1;
let listener: ((toast: Toast) => void) | null = null;

export function showToast(text: string, error = false) {
  listener?.({ id: nextId++, text, error });
}

/** Para un .catch: deja el detalle en la consola y le avisa al usuario. */
export function failToast(text: string) {
  return (err: unknown) => {
    console.error(err);
    showToast(text, true);
  };
}

/** Muestra el último aviso. Va fuera de la app para verse también sobre un diálogo. */
export function ToastHost() {
  const { t } = useI18n();
  const [toast, setToast] = useState<Toast | null>(null);

  useEffect(() => {
    listener = setToast;
    return () => {
      listener = null;
    };
  }, []);

  useEffect(() => {
    if (!toast) return;
    const timer = setTimeout(() => setToast(null), toast.error ? ERROR_MS : SHORT_MS);
    return () => clearTimeout(timer);
  }, [toast]);

  return createPortal(
    <div class="pointer-events-none fixed inset-x-0 bottom-6 z-50 flex justify-center px-6" role="status" aria-live="polite">
      {toast && (
        <div
          key={toast.id}
          class={`pointer-events-auto flex max-w-lg items-center gap-3 rounded-lg border px-4 py-2 text-sm shadow-lg ${
            toast.error ? "border-red-800 bg-red-950 text-red-100" : "border-gray-600 bg-gray-800 text-gray-100"
          }`}
        >
          <span>{toast.text}</span>
          {toast.error && (
            <button
              type="button"
              aria-label={t.close}
              onClick={() => setToast(null)}
              class="flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded hover:bg-red-900 focus-visible:outline-2 focus-visible:outline-emerald-300"
            >
              ✕
            </button>
          )}
        </div>
      )}
    </div>,
    document.body,
  );
}
