import React, { useCallback, useContext, useMemo, useState } from "react";
import { Button } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import {
  faArrowDown,
  faArrowUp,
  faEye,
  faXmark,
} from "@fortawesome/free-solid-svg-icons";
import { Icon } from "src/components/Shared/Icon";
import { arrangeDetails } from "./detailsOrder";

const hiddenKey = "stashbooru.imageDetails.hidden";

function readHidden(): ReadonlySet<string> {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(hiddenKey) ?? "[]");
    return new Set(
      Array.isArray(value)
        ? value.filter((item): item is string => typeof item === "string")
        : []
    );
  } catch {
    return new Set();
  }
}

function storeHidden(hidden: ReadonlySet<string>) {
  try {
    localStorage.setItem(hiddenKey, JSON.stringify([...hidden]));
  } catch {
    // Private windows may refuse storage; the choice lasts for this visit.
  }
}

const orderKey = "stashbooru.imageDetails.order";

/** Each group's parts in the order the user placed them. */
type DetailsOrders = Readonly<Record<string, readonly string[]>>;

function readOrders(): DetailsOrders {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(orderKey) ?? "{}");
    if (!value || typeof value !== "object" || Array.isArray(value)) return {};
    const result: Record<string, string[]> = {};
    for (const [group, ids] of Object.entries(value)) {
      if (Array.isArray(ids))
        result[group] = ids.filter(
          (id): id is string => typeof id === "string"
        );
    }
    return result;
  } catch {
    return {};
  }
}

function storeOrders(orders: DetailsOrders) {
  try {
    if (Object.keys(orders).length === 0) localStorage.removeItem(orderKey);
    else localStorage.setItem(orderKey, JSON.stringify(orders));
  } catch {
    // Private windows may refuse storage; the order lasts for this visit.
  }
}

interface IDetailsCustomize {
  editing: boolean;
  hidden: ReadonlySet<string>;
  toggle: (id: string) => void;
  orders: DetailsOrders;
  /** Put `id` just before or after `target` in its group. */
  place: (
    group: string,
    defaults: readonly string[],
    id: string,
    target: string,
    after: boolean
  ) => void;
}

// Without a provider (e.g. the Video page) items render normally.
const DetailsCustomizeContext = React.createContext<
  IDetailsCustomize | undefined
>(undefined);

/** Whether the Image details panel is being customized, and what it hides. */
export function useImageDetailsCustomize() {
  const [editing, setEditing] = useState(false);
  const [hidden, setHidden] = useState(readHidden);
  const toggle = useCallback((id: string) => {
    setHidden((current) => {
      const next = new Set(current);
      if (!next.delete(id)) next.add(id);
      storeHidden(next);
      return next;
    });
  }, []);
  const reset = useCallback(() => {
    const next = new Set<string>();
    storeHidden(next);
    setHidden(next);
  }, []);
  const [orders, setOrders] = useState(readOrders);
  const place = useCallback(
    (
      group: string,
      defaults: readonly string[],
      id: string,
      target: string,
      after: boolean
    ) => {
      if (id === target) return;
      setOrders((current) => {
        const order = arrangeDetails(current[group], defaults).filter(
          (item) => item !== id
        );
        const at = order.indexOf(target);
        if (at < 0) return current;
        order.splice(after ? at + 1 : at, 0, id);
        const next = { ...current, [group]: order };
        storeOrders(next);
        return next;
      });
    },
    []
  );
  const resetOrder = useCallback(() => {
    storeOrders({});
    setOrders({});
  }, []);
  const moved = Object.keys(orders).length > 0;
  const context = useMemo(
    () => ({ editing, hidden, toggle, orders, place }),
    [editing, hidden, toggle, orders, place]
  );
  return {
    editing,
    setEditing,
    hidden,
    reset,
    moved,
    resetOrder,
    context,
  };
}

export const ImageDetailsCustomizeProvider: React.FC<
  React.PropsWithChildren<{ value: IDetailsCustomize }>
> = ({ value, children }) => (
  <DetailsCustomizeContext.Provider value={value}>
    {children}
  </DetailsCustomizeContext.Provider>
);

interface IDetailsGroupSlot {
  group: string;
  defaults: readonly string[];
  first: boolean;
  last: boolean;
}

const DetailsGroupContext = React.createContext<IDetailsGroupSlot | undefined>(
  undefined
);

export interface IDetailsEntry {
  id: string;
  /** Falsy when this media has nothing to show for the part. */
  node: React.ReactNode;
}

/**
 * Parts of the Image details panel that can be rearranged among
 * themselves. List them in their default order, present or not, so that a
 * part missing on one Image keeps its place for the next.
 */
export const DetailsGroup: React.FC<{
  id: string;
  items: readonly IDetailsEntry[];
}> = ({ id: group, items }) => {
  const customize = useContext(DetailsCustomizeContext);
  const defaults = items.map((item) => item.id);
  const nodes = new Map(items.map((item) => [item.id, item.node]));
  const present = arrangeDetails(customize?.orders[group], defaults).filter(
    (id) => !!nodes.get(id)
  );
  return (
    <>
      {present.map((id, index) => (
        <DetailsGroupContext.Provider
          key={id}
          value={{
            group,
            defaults,
            first: index === 0,
            last: index === present.length - 1,
          }}
        >
          {nodes.get(id)}
        </DetailsGroupContext.Provider>
      ))}
    </>
  );
};

/**
 * The neighbour a part swaps places with: the nearest one shown in the
 * same group, skipping parts that have nothing to show for this Image.
 */
function neighbour(element: HTMLElement, group: string, step: -1 | 1) {
  const ids: string[] = [];
  document
    .querySelectorAll<HTMLElement>(`[data-details-group="${group}"]`)
    .forEach((item) => {
      const id = item.dataset.detailsItem;
      if (id && item.offsetParent !== null && !ids.includes(id)) ids.push(id);
    });
  const at = ids.indexOf(element.dataset.detailsItem ?? "");
  return at < 0 ? undefined : ids[at + step];
}

/** Whether the user removed this details part (so it should not fetch). */
export function useDetailsItemRemoved(id: string) {
  return !!useContext(DetailsCustomizeContext)?.hidden.has(id);
}

/**
 * One removable part of the Image details panel. Removed parts are gone
 * outside customize mode; while customizing they are shown faded with a
 * button to bring them back. `row` marks a label/value pair in a details
 * list.
 */
export const DetailsItem: React.FC<
  React.PropsWithChildren<{
    id: string;
    label: string;
    row?: boolean;
    /** Holds parts of its own: its buttons go above it, not beside. */
    stacked?: boolean;
  }>
> = ({ id, label, row, stacked, children }) => {
  const intl = useIntl();
  const customize = useContext(DetailsCustomizeContext);
  const slot = useContext(DetailsGroupContext);
  const [dropAt, setDropAt] = useState<"before" | "after">();
  const removed = !!customize?.hidden.has(id);
  if (!customize || (!customize.editing && !removed)) return <>{children}</>;
  if (!customize.editing) return null;
  const action = intl.formatMessage(
    {
      id: removed
        ? "image_details.customize.restore"
        : "image_details.customize.remove",
    },
    { item: label }
  );
  const moveLabel = (key: string) =>
    intl.formatMessage(
      { id: `image_details.customize.${key}` },
      { item: label }
    );
  const move = (button: HTMLElement, step: -1 | 1) => {
    if (!slot) return;
    const element = button.closest<HTMLElement>("[data-details-item]");
    const target = element && neighbour(element, slot.group, step);
    if (target)
      customize.place(slot.group, slot.defaults, id, target, step === 1);
  };
  // Dragging works within a group: the drop lands before or after the part
  // under the pointer, by which half it is over.
  const dragProps: React.HTMLAttributes<HTMLDivElement> = slot
    ? {
        draggable: true,
        onDragStart: (event) => {
          event.stopPropagation();
          event.dataTransfer.effectAllowed = "move";
          event.dataTransfer.setData(
            "application/x-stashbooru-details",
            `${slot.group}\n${id}`
          );
          event.dataTransfer.setData(`x-details-group/${slot.group}`, "");
        },
        onDragOver: (event) => {
          if (
            !event.dataTransfer.types.includes(`x-details-group/${slot.group}`)
          )
            return;
          event.preventDefault();
          event.stopPropagation();
          event.dataTransfer.dropEffect = "move";
          const box = event.currentTarget.getBoundingClientRect();
          setDropAt(
            event.clientY > box.top + box.height / 2 ? "after" : "before"
          );
        },
        onDragLeave: () => setDropAt(undefined),
        onDrop: (event) => {
          setDropAt(undefined);
          const [group, dragged] = event.dataTransfer
            .getData("application/x-stashbooru-details")
            .split("\n");
          if (group !== slot.group || !dragged) return;
          event.preventDefault();
          event.stopPropagation();
          const box = event.currentTarget.getBoundingClientRect();
          customize.place(
            slot.group,
            slot.defaults,
            dragged,
            id,
            event.clientY > box.top + box.height / 2
          );
        },
      }
    : {};
  return (
    <div
      className={`image-details-item${row ? " image-details-item-row" : ""}${stacked ? " image-details-item-stacked" : ""}${removed ? " removed" : ""}${dropAt ? ` drop-${dropAt}` : ""}`}
      data-details-item={id}
      data-details-group={slot?.group}
      {...dragProps}
    >
      <div className="image-details-item-content" aria-hidden={removed}>
        {children}
      </div>
      <div className="image-details-item-actions">
        {slot && (
          <span className="image-details-item-movers">
            <Button
              variant="secondary"
              size="sm"
              className="image-details-item-move"
              aria-label={moveLabel("move_up")}
              title={moveLabel("move_up")}
              disabled={slot.first}
              onClick={(event) => move(event.currentTarget, -1)}
            >
              <Icon icon={faArrowUp} />
            </Button>
            <Button
              variant="secondary"
              size="sm"
              className="image-details-item-move"
              aria-label={moveLabel("move_down")}
              title={moveLabel("move_down")}
              disabled={slot.last}
              onClick={(event) => move(event.currentTarget, 1)}
            >
              <Icon icon={faArrowDown} />
            </Button>
          </span>
        )}
        <Button
          variant="secondary"
          size="sm"
          className="image-details-item-toggle"
          aria-label={action}
          title={action}
          aria-pressed={removed}
          onClick={() => customize.toggle(id)}
        >
          <Icon icon={removed ? faEye : faXmark} />
        </Button>
      </div>
    </div>
  );
};

/** Shown above the Details tab while customizing. */
export const ImageDetailsCustomizeBar: React.FC<{
  hiddenCount: number;
  onReset: () => void;
  moved: boolean;
  onResetOrder: () => void;
  onDone: () => void;
}> = ({ hiddenCount, onReset, moved, onResetOrder, onDone }) => (
  <div className="image-details-customize-bar" role="status">
    <p className="mb-2 small">
      <FormattedMessage id="image_details.customize.help" />
    </p>
    <div className="d-flex align-items-center flex-wrap image-details-customize-actions">
      <Button
        variant="secondary"
        size="sm"
        disabled={hiddenCount === 0}
        onClick={onReset}
      >
        <FormattedMessage
          id="image_details.customize.reset"
          values={{ count: hiddenCount }}
        />
      </Button>
      <Button
        variant="secondary"
        size="sm"
        className="ml-2 image-details-reset-order"
        disabled={!moved}
        onClick={onResetOrder}
      >
        <FormattedMessage id="image_details.customize.reset_order" />
      </Button>
      <Button
        variant="primary"
        size="sm"
        className="ml-auto image-details-customize-done"
        onClick={onDone}
      >
        <FormattedMessage id="image_details.customize.done" />
      </Button>
    </div>
  </div>
);
