import type { ComponentChildren } from "preact";
import { createPortal } from "preact/compat";
import { useEffect, useLayoutEffect, useRef } from "preact/hooks";

/** El título de todo diálogo lleva este id: solo hay uno abierto a la vez. */
export const DIALOG_TITLE = "dialog-title";

const FOCUSABLE = "button:not(:disabled), input:not(:disabled), a[href], [tabindex='0']";

/** Ventana sobre la app. Mientras está abierta, lo de atrás no recibe clics ni
    foco. Con locked, Escape no la cierra: hay algo en curso. */
export function Dialog(props: { locked?: boolean; onClose: () => void; class?: string; children: ComponentChildren }) {
  const { locked = false, onClose } = props;
  const panel = useRef<HTMLDivElement>(null);

  // Antes que los efectos de adentro, que son los que eligen el botón inicial.
  useLayoutEffect(() => {
    const opener = document.activeElement;
    const app = document.getElementById("app");
    if (app) app.inert = true;
    panel.current?.focus();
    return () => {
      if (app) app.inert = false;
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus();
    };
  }, []);

  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      if (event.key === "Escape") {
        if (!locked) onClose();
        return;
      }
      if (event.key !== "Tab" || !panel.current) return;
      const stops = Array.from(panel.current.querySelectorAll<HTMLElement>(FOCUSABLE));
      const first = stops[0] ?? panel.current;
      const last = stops[stops.length - 1] ?? panel.current;
      const active = document.activeElement;
      const outside = !panel.current.contains(active) || active === panel.current;
      if (event.shiftKey ? outside || active === first : outside || active === last) {
        event.preventDefault();
        (event.shiftKey ? last : first).focus();
      }
    }
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [locked, onClose]);

  return createPortal(
    <div class="fixed inset-0 z-30 flex items-center justify-center bg-black/70 p-4">
      <div
        ref={panel}
        role="dialog"
        aria-modal="true"
        aria-labelledby={DIALOG_TITLE}
        tabIndex={-1}
        class={`flex max-h-full w-full flex-col rounded-xl border border-gray-700 bg-gray-900 p-5 outline-none ${props.class ?? "max-w-3xl"}`}
      >
        {props.children}
      </div>
    </div>,
    document.body,
  );
}
