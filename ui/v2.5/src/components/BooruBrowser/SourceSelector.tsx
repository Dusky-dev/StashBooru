import { useState } from "react";
import { Dropdown } from "react-bootstrap";
import { ReorderHandle, reorderItems, useReorder } from "../Shared/Reorder";
import { SourceIcon } from "./SourceIcon";
import { type BooruSource } from "./browser";

export function SourceSelector({
  sources,
  selected,
  order,
  onOrder,
  onSelect,
}: {
  sources: BooruSource[];
  selected?: BooruSource;
  order: string[];
  onOrder: (ids: string[]) => void;
  onSelect: (source: BooruSource) => void;
}) {
  const [show, setShow] = useState(false);
  const ordered = [...sources].sort((a, b) => {
    const ai = order.indexOf(a.id),
      bi = order.indexOf(b.id);
    return (ai < 0 ? order.length : ai) - (bi < 0 ? order.length : bi);
  });
  const reorder = useReorder((source, target) =>
    onOrder(reorderItems(ordered, source, target).map((item) => item.id))
  );
  return (
    <Dropdown
      className="btn-group booru-source-selector"
      show={show}
      onToggle={setShow}
    >
      <Dropdown.Toggle
        variant="secondary"
        id="booru-sources"
        aria-label="Source"
        active={show}
      >
        {selected ? (
          <>
            <SourceIcon key={selected.instance} source={selected} />{" "}
            {selected.name}
          </>
        ) : (
          "Choose source"
        )}
      </Dropdown.Toggle>
      <Dropdown.Menu renderOnMount>
        {ordered.map((source) => (
          <div
            className={`booru-source-option${reorder.rowClass(source.id)}`}
            key={source.id}
            {...reorder.row(source.id, { grab: ordered.length > 1 })}
          >
            <Dropdown.Item
              role="menuitemradio"
              aria-label={source.name}
              aria-checked={selected?.id === source.id}
              active={selected?.id === source.id}
              onClick={() => {
                onSelect(source);
                setShow(false);
              }}
            >
              <SourceIcon source={source} /> {source.name}
            </Dropdown.Item>
            <ReorderHandle
              reorder={reorder}
              id={source.id}
              label={source.name}
              disabled={ordered.length < 2}
            />
          </div>
        ))}
      </Dropdown.Menu>
    </Dropdown>
  );
}
