import {
  type KeyboardEvent,
  type PointerEvent as ReactPointerEvent,
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from "react";
import { Button } from "react-bootstrap";
import { useIntl } from "react-intl";
import { faGripVertical } from "@fortawesome/free-solid-svg-icons";
import { Icon } from "./Icon";

export { reorderItems } from "./reorderItems";

/** Distance the pointer travels before a press becomes a drag. */
const dragThreshold = 6;
/** How far outside the list a drop still counts. */
const dropMargin = 40;
/** Holding the pointer this close to the edge scrolls the list. */
const scrollEdge = 36;

interface IGesture {
  source: string;
  group: string;
  element: HTMLElement;
  pointerID: number;
  startX: number;
  startY: number;
  x: number;
  y: number;
  /** Set once the press has become a drag. */
  scrollers?: HTMLElement[];
}

interface IDrag {
  source: string;
  group: string;
  target?: string;
  /** The item lands after the target rather than before it. */
  after: boolean;
}

/** `after`: the source was above the target, so it lands below it. */
export type ReorderMove = (
  source: string,
  target: string,
  after: boolean,
  group: string
) => void;

/** What can scroll around the list, innermost first, ending with the page. */
function scrollParents(element: HTMLElement) {
  const page = (document.scrollingElement ??
    document.documentElement) as HTMLElement;
  const result: HTMLElement[] = [];
  for (let node = element.parentElement; node; node = node.parentElement) {
    if (
      node !== page &&
      node.scrollHeight > node.clientHeight &&
      /auto|scroll/.test(getComputedStyle(node).overflowY)
    )
      result.push(node);
  }
  return [...result, page];
}

function visibleBox(scroller: HTMLElement) {
  const box =
    scroller === (document.scrollingElement ?? document.documentElement)
      ? { left: 0, top: 0, right: window.innerWidth, bottom: Infinity }
      : scroller.getBoundingClientRect();
  return {
    left: box.left,
    right: box.right,
    top: Math.max(box.top, 0),
    bottom: Math.min(box.bottom, window.innerHeight),
  };
}

/** Menus and dialogs may close when Escape is released, not pressed. */
function suppressEscapeRelease() {
  const block = (event: globalThis.KeyboardEvent) => {
    if (event.key !== "Escape") return;
    event.stopPropagation();
    window.removeEventListener("keyup", block, true);
  };
  window.addEventListener("keyup", block, true);
}

/** Swallow the click that ends a drag, so it does not also press the row. */
function suppressClick(released: boolean) {
  const block = (event: Event) => {
    event.preventDefault();
    event.stopPropagation();
  };
  const finish = () =>
    setTimeout(() => window.removeEventListener("click", block, true));
  window.addEventListener("click", block, true);
  if (released) finish();
  else {
    window.addEventListener("pointerup", finish, { once: true });
    window.addEventListener("pointercancel", finish, { once: true });
  }
}

export interface IReorder {
  /** Spread on each row. `grab` lets a mouse drag the row from anywhere. */
  row: (
    id: string,
    options?: { group?: string; grab?: boolean }
  ) => {
    "data-reorder-id": string;
    "data-reorder-group": string;
    onPointerDown?: (event: ReactPointerEvent<HTMLElement>) => void;
  };
  /** The row's drag state as a class name, or "". */
  rowClass: (id: string, group?: string) => string;
  start: (
    event: ReactPointerEvent<HTMLElement>,
    id: string,
    group?: string
  ) => void;
  step: (handle: HTMLElement, id: string, by: -1 | 1, group?: string) => void;
}

/**
 * Reordering a vertical list by dragging, with a mouse, pen or finger, or
 * with the arrow keys on a focused ReorderHandle. Nothing moves until the
 * drop, so Escape or letting go elsewhere leaves the order alone. Rows only
 * move within their group.
 */
export function useReorder(onMove: ReorderMove, disabled = false): IReorder {
  const scope = useId();
  const gesture = useRef<IGesture>();
  const cleanup = useRef<() => void>();
  const latest = useRef({ onMove, disabled });
  latest.current = { onMove, disabled };
  const [drag, setDrag] = useState<IDrag>();

  const rows = useCallback(
    (group: string) =>
      [
        ...document.querySelectorAll<HTMLElement>(
          `[data-reorder-group="${CSS.escape(`${scope}${group}`)}"]`
        ),
      ].filter((row) => row.getClientRects().length > 0),
    [scope]
  );

  const stop = useCallback(() => {
    gesture.current = undefined;
    cleanup.current?.();
    cleanup.current = undefined;
    setDrag(undefined);
  }, []);
  useEffect(() => () => cleanup.current?.(), []);
  useEffect(() => {
    if (disabled) stop();
  }, [disabled, stop]);

  const start = useCallback(
    (event: ReactPointerEvent<HTMLElement>, source: string, group = "") => {
      if (
        latest.current.disabled ||
        event.button !== 0 ||
        // Opens the context menu on a Mac.
        (event.pointerType === "mouse" && event.ctrlKey) ||
        !event.isPrimary ||
        gesture.current
      )
        return;
      const current: IGesture = {
        source,
        group,
        element: event.currentTarget,
        pointerID: event.pointerId,
        startX: event.clientX,
        startY: event.clientY,
        x: event.clientX,
        y: event.clientY,
      };
      gesture.current = current;
      let frame = 0;

      const find = (): IDrag => {
        const nothing = { source, group, after: false };
        if (!current.scrollers) return nothing;
        const box = visibleBox(current.scrollers[0]);
        if (
          current.x < box.left - dropMargin ||
          current.x > box.right + dropMargin ||
          current.y < box.top - dropMargin ||
          current.y > box.bottom + dropMargin
        )
          return nothing;
        const y = Math.min(Math.max(current.y, box.top), box.bottom);
        const list = rows(group);
        let best = dropMargin;
        let at = -1;
        list.forEach((row, index) => {
          const rect = row.getBoundingClientRect();
          if (
            current.x < rect.left - dropMargin ||
            current.x > rect.right + dropMargin
          )
            return;
          const distance = Math.max(rect.top - y, y - rect.bottom, 0);
          if (distance < best) {
            best = distance;
            at = index;
          }
        });
        const from = list.findIndex((row) => row.dataset.reorderId === source);
        if (at < 0 || from < 0 || at === from) return nothing;
        return {
          source,
          group,
          target: list[at].dataset.reorderId,
          after: at > from,
        };
      };

      // Near an edge, bring the rows beyond it into view, and no further.
      const scroll = (scrollers: HTMLElement[]) => {
        const list = rows(group);
        if (!list.length) return;
        const first = list[0].getBoundingClientRect();
        const last = list[list.length - 1].getBoundingClientRect();
        if (
          current.x < first.left - dropMargin ||
          current.x > first.right + dropMargin
        )
          return;
        for (const scroller of scrollers) {
          const box = visibleBox(scroller);
          const up =
            current.y < box.top + scrollEdge &&
            current.y > box.top - dropMargin &&
            first.top < box.top + scrollEdge;
          const down =
            current.y > box.bottom - scrollEdge &&
            current.y < box.bottom + dropMargin &&
            last.bottom > box.bottom - scrollEdge;
          if (!up && !down) continue;
          const before = scroller.scrollTop;
          scroller.scrollTop += up ? -8 : 8;
          if (scroller.scrollTop !== before) return;
        }
      };

      const tick = () => {
        if (!current.scrollers) return;
        scroll(current.scrollers);
        const next = find();
        setDrag((value) =>
          value?.target === next.target && value?.after === next.after
            ? value
            : next
        );
        frame = requestAnimationFrame(tick);
      };

      const move = (e: PointerEvent) => {
        if (e.pointerId !== current.pointerID) return;
        // The release went elsewhere, such as to a context menu.
        if (e.pointerType === "mouse" && !(e.buttons & 1)) return stop();
        current.x = e.clientX;
        current.y = e.clientY;
        if (
          current.scrollers ||
          Math.hypot(current.x - current.startX, current.y - current.startY) <
            dragThreshold
        )
          return;
        current.scrollers = scrollParents(current.element);
        current.element.setPointerCapture(current.pointerID);
        setDrag({ source, group, after: false });
        tick();
      };
      const up = (e: PointerEvent) => {
        if (e.pointerId !== current.pointerID) return;
        current.x = e.clientX;
        current.y = e.clientY;
        const { target, after } = find();
        if (current.scrollers) suppressClick(true);
        stop();
        if (target && !latest.current.disabled)
          latest.current.onMove(source, target, after, group);
      };
      const cancel = (e: PointerEvent) => {
        if (e.pointerId === current.pointerID) stop();
      };
      // Escape ends the drag only, not the dialog or menu around the list.
      const key = (e: globalThis.KeyboardEvent) => {
        if (e.key !== "Escape" || !current.scrollers) return;
        e.preventDefault();
        e.stopPropagation();
        suppressClick(false);
        suppressEscapeRelease();
        stop();
      };
      // Links, pictures and text in a row would otherwise start their own
      // drag or selection and end this one.
      const block = (e: Event) => e.preventDefault();

      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", up);
      window.addEventListener("pointercancel", cancel);
      window.addEventListener("keydown", key, true);
      window.addEventListener("blur", stop);
      window.addEventListener("dragstart", block, true);
      window.addEventListener("selectstart", block, true);
      cleanup.current = () => {
        cancelAnimationFrame(frame);
        window.removeEventListener("pointermove", move);
        window.removeEventListener("pointerup", up);
        window.removeEventListener("pointercancel", cancel);
        window.removeEventListener("keydown", key, true);
        window.removeEventListener("blur", stop);
        window.removeEventListener("dragstart", block, true);
        window.removeEventListener("selectstart", block, true);
        if (current.element.hasPointerCapture(current.pointerID))
          current.element.releasePointerCapture(current.pointerID);
      };
    },
    [rows, stop]
  );

  const step = useCallback(
    (handle: HTMLElement, id: string, by: -1 | 1, group = "") => {
      if (latest.current.disabled) return;
      const ids = rows(group).map((row) => row.dataset.reorderId);
      const at = ids.indexOf(id);
      const target = at < 0 ? undefined : ids[at + by];
      if (!target) return;
      latest.current.onMove(id, target, by === 1, group);
      // Moving the row in the page can drop focus from its handle.
      requestAnimationFrame(() => {
        if (!handle.isConnected) return;
        handle.focus({ preventScroll: true });
        handle.scrollIntoView({ block: "nearest" });
      });
    },
    [rows]
  );

  return useMemo(
    () => ({
      row: (id, { group = "", grab = false } = {}) => ({
        "data-reorder-id": id,
        "data-reorder-group": `${scope}${group}`,
        onPointerDown: grab
          ? (event) => {
              // Touch keeps scrolling the page; it drags by the handle.
              if (
                event.pointerType === "mouse" &&
                !(event.target as Element).closest(
                  "input, textarea, select, [contenteditable]"
                )
              )
                start(event, id, group);
            }
          : undefined,
      }),
      rowClass: (id, group = "") => {
        if (drag?.group !== group) return "";
        if (drag.source === id) return " reorder-dragging";
        if (drag.target !== id) return "";
        return drag.after ? " reorder-after" : " reorder-before";
      },
      start,
      step,
    }),
    [drag, scope, start, step]
  );
}

/** The grip that drags a row; the Up and Down arrow keys move it too. */
export const ReorderHandle: React.FC<{
  reorder: IReorder;
  id: string;
  group?: string;
  /** What the row is called, for screen readers. */
  label: string;
  disabled?: boolean;
}> = ({ reorder, id, group, label, disabled }) => {
  const intl = useIntl();
  return (
    <Button
      variant="secondary"
      size="sm"
      className="minimal reorder-handle"
      aria-label={intl.formatMessage({ id: "reorder.handle" }, { item: label })}
      aria-keyshortcuts="ArrowUp ArrowDown"
      title={intl.formatMessage({ id: "reorder.help" })}
      disabled={disabled}
      onPointerDown={(event: ReactPointerEvent<HTMLElement>) => {
        // Safari does not focus a clicked button; the arrow keys need it.
        event.currentTarget.focus({ preventScroll: true });
        reorder.start(event, id, group);
      }}
      onKeyDown={(event: KeyboardEvent<HTMLElement>) => {
        if (event.key !== "ArrowUp" && event.key !== "ArrowDown") return;
        event.preventDefault();
        event.stopPropagation();
        reorder.step(
          event.currentTarget,
          id,
          event.key === "ArrowUp" ? -1 : 1,
          group
        );
      }}
    >
      <Icon icon={faGripVertical} />
    </Button>
  );
};
