import type { ComponentChildren } from "preact";
import { createPortal } from "preact/compat";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { focusRing } from "./cleanup";

// El menú de toda la app: el de ajustes, el de cada fila y el clic derecho. Las
// flechas mueven entre opciones, Inicio y Fin saltan a los extremos, y Escape
// cierra y devuelve el foco a lo que lo abrió.

export type MenuAction = {
  id: string;
  label: string;
  icon?: keyof typeof icons;
  /** Lo que se lee a la derecha, en gris. */
  value?: string;
  /** Una de varias: la elegida lleva palomita. */
  checked?: boolean;
  disabled?: boolean;
  action: () => void;
};
/** Abre sus opciones ahí mismo y dice a la derecha cuál está elegida. */
export type MenuGroup = { id: string; label: string; icon?: keyof typeof icons; value: string; options: MenuAction[] };
export type MenuEntry = MenuAction | MenuGroup | "-";

const icons = {
  reveal: "M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z",
  explore: "M5 12h14M13 6l6 6-6 6",
  copy: "M9 9h10v12H9zM5 15H4V3h11v2",
  select: "M4 4h16v16H4zM8 12l3 3 5-6",
  cloud: "M7 18a4 4 0 0 1-.5-8A6 6 0 0 1 18 9a4.5 4.5 0 0 1 0 9zM12 10v5M10 13l2 2 2-2",
  view: "M4 5h16v14H4zM10 5v14",
  language: "M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18z",
  update: "M20 11a8 8 0 0 0-14-4L4 9M4 4v5h5M4 13a8 8 0 0 0 14 4l2-2M20 20v-5h-5",
};

type Point = { x: number; y: number };

const MARGIN = 6;
const itemClass =
  "flex min-h-8 w-full items-center gap-2.5 rounded-md px-2 py-1 text-left text-sm whitespace-nowrap text-gray-100 enabled:cursor-pointer enabled:hover:bg-gray-700/70 focus-visible:bg-gray-700/70 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-emerald-300 disabled:text-gray-500";

function Icon({ name }: { name?: keyof typeof icons }) {
  if (!name) return null;
  return (
    <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="shrink-0 text-gray-400" aria-hidden="true">
      <path d={icons[name]} />
    </svg>
  );
}

function Menu(props: { label: string; entries: MenuEntry[]; anchor: HTMLElement | null; at: Point | null; onClose: (restoreFocus: boolean) => void }) {
  const { label, entries, anchor, at, onClose } = props;
  const menu = useRef<HTMLDivElement>(null);
  const [expanded, setExpanded] = useState("");

  // Bajo el botón y alineado a su derecha, o en el puntero. Si no cabe abajo, arriba.
  useLayoutEffect(() => {
    const element = menu.current;
    if (!element) return;
    const { offsetWidth: width, offsetHeight: height } = element;
    const rect = anchor?.getBoundingClientRect();
    const x = at ? at.x : (rect?.right ?? 0) - width;
    const below = at ? at.y : (rect?.bottom ?? 0) + 4;
    const above = at ? at.y : (rect?.top ?? 0) - 4;
    const top = below + height <= window.innerHeight - MARGIN ? below : above - height;
    element.style.left = `${Math.max(MARGIN, Math.min(x, window.innerWidth - width - MARGIN))}px`;
    element.style.top = `${Math.max(MARGIN, Math.min(top, window.innerHeight - height - MARGIN))}px`;
  });

  useEffect(() => {
    stops()[0]?.focus();
  }, []);

  useEffect(() => {
    const leave = () => onClose(false);
    const outside = (event: Event) => {
      const target = event.target as Node;
      // El botón que lo abrió lo cierra con su propio clic.
      if (!menu.current?.contains(target) && !(event.type === "pointerdown" && anchor?.contains(target))) leave();
    };
    document.addEventListener("pointerdown", outside, true);
    document.addEventListener("scroll", outside, true);
    window.addEventListener("blur", leave);
    window.addEventListener("resize", leave);
    return () => {
      document.removeEventListener("pointerdown", outside, true);
      document.removeEventListener("scroll", outside, true);
      window.removeEventListener("blur", leave);
      window.removeEventListener("resize", leave);
    };
  }, [anchor, onClose]);

  function stops() {
    return Array.from(menu.current?.querySelectorAll<HTMLElement>("button:not(:disabled)") ?? []);
  }

  function onKeyDown(event: KeyboardEvent) {
    const list = stops();
    const index = list.indexOf(document.activeElement as HTMLElement);
    let next: HTMLElement | undefined;
    if (event.key === "ArrowDown") next = list[(index + 1) % list.length];
    else if (event.key === "ArrowUp") next = list[index <= 0 ? list.length - 1 : index - 1];
    else if (event.key === "Home") next = list[0];
    else if (event.key === "End") next = list[list.length - 1];
    else if (event.key === "Tab") onClose(true);
    else if (event.key === "Escape") {
      event.stopPropagation();
      onClose(true);
    } else return;
    event.preventDefault();
    next?.focus();
  }

  function renderAction(entry: MenuAction, nested = false) {
    const radio = entry.checked !== undefined;
    return (
      <button
        key={entry.id}
        type="button"
        role={radio ? "menuitemradio" : "menuitem"}
        aria-checked={radio ? entry.checked : undefined}
        data-menu-id={entry.id}
        disabled={entry.disabled}
        onClick={() => {
          // Primero el foco: si la acción abre un diálogo, al cerrarlo vuelve al botón.
          onClose(true);
          entry.action();
        }}
        class={`${itemClass} ${nested ? "pl-8" : ""}`}
      >
        <Icon name={entry.icon} />
        <span class="flex-1">{entry.label}</span>
        {entry.value && <span class="pl-4 text-gray-400">{entry.value}</span>}
        {entry.checked && (
          <span class="text-emerald-300" aria-hidden="true">
            ✓
          </span>
        )}
      </button>
    );
  }

  return createPortal(
    <div
      ref={menu}
      role="menu"
      aria-label={label}
      onKeyDown={onKeyDown}
      class="fixed z-20 max-h-[calc(100vh-12px)] min-w-56 overflow-y-auto rounded-lg border border-gray-600 bg-gray-800 p-1 shadow-xl shadow-black/50"
    >
      {entries.map((entry, index) => {
        if (entry === "-") return <div key={index} role="separator" class="mx-2 my-1 h-px bg-gray-700" />;
        if (!("options" in entry)) return renderAction(entry);
        const open = expanded === entry.id;
        return (
          <div key={entry.id} role="none">
            <button
              type="button"
              role="menuitem"
              aria-expanded={open}
              data-menu-id={entry.id}
              onClick={() => setExpanded(open ? "" : entry.id)}
              class={itemClass}
            >
              <Icon name={entry.icon} />
              <span class="flex-1">{entry.label}</span>
              <span class="pl-4 text-gray-400">{entry.value}</span>
              <span class={`text-gray-400 transition-transform motion-reduce:transition-none ${open ? "rotate-90" : ""}`} aria-hidden="true">
                ›
              </span>
            </button>
            {open && (
              <div role="group" aria-label={entry.label}>
                {entry.options.map((option) => renderAction(option, true))}
              </div>
            )}
          </div>
        );
      })}
    </div>,
    document.body,
  );
}

/** Estado de un menú y su botón. open() sin punto lo pone bajo el botón. */
function useMenu(label: string, entries: () => MenuEntry[]) {
  const button = useRef<HTMLButtonElement>(null);
  const [place, setPlace] = useState<{ at: Point | null } | null>(null);
  const close = useRef((restoreFocus: boolean) => {
    setPlace(null);
    if (restoreFocus) button.current?.focus();
  }).current;
  return {
    button,
    isOpen: place !== null,
    open: (at: Point | null = null) => setPlace({ at }),
    close,
    menu: place && <Menu label={label} entries={entries()} anchor={button.current} at={place.at} onClose={close} />,
  };
}

/** Botón que abre un menú. Sin children muestra ⋯. */
export function MenuButton(props: { id?: string; label: string; entries: () => MenuEntry[]; class?: string; children?: ComponentChildren }) {
  const { button, isOpen, open, close, menu } = useMenu(props.label, props.entries);
  return (
    <>
      <button
        ref={button}
        type="button"
        aria-haspopup="menu"
        aria-expanded={isOpen}
        aria-label={props.label}
        title={props.label}
        data-menu-open={props.id}
        onClick={() => (isOpen ? close(true) : open())}
        class={`flex shrink-0 cursor-pointer items-center justify-center rounded-lg text-gray-300 hover:bg-gray-800 hover:text-white aria-expanded:bg-gray-800 ${focusRing} ${props.class ?? "h-8 w-8"}`}
      >
        {props.children ?? <Dots />}
      </button>
      {menu}
    </>
  );
}

function Dots() {
  return (
    <svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" aria-hidden="true">
      <circle cx="5" cy="12" r="1.8" />
      <circle cx="12" cy="12" r="1.8" />
      <circle cx="19" cy="12" r="1.8" />
    </svg>
  );
}

/** Fila de una lista con su menú: el botón ⋯ al final y el clic derecho. */
export function MenuRow(props: { label: string; entries: () => MenuEntry[]; freeUp?: string; children: ComponentChildren }) {
  const { button, isOpen, open, close, menu } = useMenu(props.label, props.entries);
  return (
    <li
      class={`flex items-start gap-2 px-2 py-2 ${isOpen ? "bg-gray-800/40" : ""}`}
      data-free-up={props.freeUp}
      onContextMenu={(event) => {
        event.preventDefault();
        open({ x: event.clientX, y: event.clientY });
      }}
    >
      {props.children}
      <button
        ref={button}
        type="button"
        aria-haspopup="menu"
        aria-expanded={isOpen}
        aria-label={props.label}
        title={props.label}
        onClick={() => (isOpen ? close(true) : open())}
        class={`flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-lg text-gray-500 hover:bg-gray-800 hover:text-gray-200 aria-expanded:text-gray-200 ${focusRing}`}
      >
        <Dots />
      </button>
      {menu}
    </li>
  );
}
