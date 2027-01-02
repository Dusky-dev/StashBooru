import React, {
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { Button } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { faEye, faXmark } from "@fortawesome/free-solid-svg-icons";
import { Icon } from "src/components/Shared/Icon";
import {
  type IReorder,
  ReorderHandle,
  useReorder,
} from "src/components/Shared/Reorder";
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
  reorder: IReorder;
  /** Each group's default order, needed to place a part in it. */
  setDefaults: (group: string, defaults: readonly string[]) => void;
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
  const defaults = useRef<Record<string, readonly string[]>>({});
  const setDefaults = useCallback((group: string, value: readonly string[]) => {
    defaults.current[group] = value;
  }, []);
  // Put `id` just before or after `target` in its group.
  const reorder = useReorder((id, target, after, group) => {
    const groupDefaults = defaults.current[group];
    if (!groupDefaults) return;
    setOrders((current) => {
      const order = arrangeDetails(current[group], groupDefaults).filter(
        (item) => item !== id
      );
      const at = order.indexOf(target);
      if (at < 0) return current;
      order.splice(after ? at + 1 : at, 0, id);
      const next = { ...current, [group]: order };
      storeOrders(next);
      return next;
    });
  }, !editing);
  const resetOrder = useCallback(() => {
    storeOrders({});
    setOrders({});
  }, []);
  const moved = Object.keys(orders).length > 0;
  const context = useMemo(
    () => ({ editing, hidden, toggle, orders, reorder, setDefaults }),
    [editing, hidden, toggle, orders, reorder, setDefaults]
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
  /** Nothing else is shown in the group, so there is nowhere to move. */
  only: boolean;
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
  const setDefaults = customize?.setDefaults;
  useEffect(() => setDefaults?.(group, defaults));
  const nodes = new Map(items.map((item) => [item.id, item.node]));
  const present = arrangeDetails(customize?.orders[group], defaults).filter(
    (id) => !!nodes.get(id)
  );
  return (
    <>
      {present.map((id) => (
        <DetailsGroupContext.Provider
          key={id}
          value={{
            group,
            only: present.length < 2,
          }}
        >
          {nodes.get(id)}
        </DetailsGroupContext.Provider>
      ))}
    </>
  );
};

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
  return (
    <div
      className={`image-details-item${row ? " image-details-item-row" : ""}${stacked ? " image-details-item-stacked" : ""}${removed ? " removed" : ""}${slot ? customize.reorder.rowClass(id, slot.group) : ""}`}
      data-details-item={id}
      data-details-group={slot?.group}
      {...(slot
        ? customize.reorder.row(id, { group: slot.group, grab: !slot.only })
        : {})}
    >
      <div className="image-details-item-content" aria-hidden={removed}>
        {children}
      </div>
      <div className="image-details-item-actions">
        {slot && (
          <ReorderHandle
            reorder={customize.reorder}
            id={id}
            group={slot.group}
            label={label}
            disabled={slot.only}
          />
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
