import React, { useEffect, useMemo, useRef, useState } from "react";
import { Alert, Button, ButtonGroup } from "react-bootstrap";
import { Helmet } from "react-helmet-async";
import { FormattedMessage, useIntl } from "react-intl";
import { Link } from "react-router-dom";
import { FileSize } from "../Shared/FileSize";
import {
  GridCard,
  useCardWidth,
  useContainerDimensions,
} from "../Shared/GridCard/GridCard";
import { Pagination, PaginationIndex } from "../List/Pagination";
import { ZoomSelect, useZoomKeybinds } from "../List/ZoomSlider";
import { zoomWidths } from "../Images/ImageCardGrid";
import { TrashItem, trashImageURL, trashItemTitle, useTrash } from "./useTrash";

const perPage = 40;
const zoomKey = "stashbooru-trash-zoom";

function storedZoom(): number {
  const n = Number(window.localStorage.getItem(zoomKey));
  return Number.isInteger(n) && n >= 0 && n < zoomWidths.length ? n : 1;
}

const TrashCard: React.FC<{
  item: TrashItem;
  width?: number;
  zoomIndex: number;
  busy: boolean;
  selecting: boolean;
  selected: boolean;
  onSelectedChanged: (selected: boolean, shiftKey: boolean) => void;
  act: (...bodies: object[]) => Promise<boolean>;
}> = ({
  item,
  width,
  zoomIndex,
  busy,
  selecting,
  selected,
  onSelectedChanged,
  act,
}) => {
  const intl = useIntl();
  const title = trashItemTitle(item);
  const preview = trashImageURL(item.id);
  let url = "";
  if (item.fullSize) url = trashImageURL(item.id, true);
  else if (item.preview) url = preview;
  return (
    <GridCard
      className={`trash-card zoom-${zoomIndex}`}
      width={width}
      url={url}
      title={title}
      selecting={selecting}
      selected={selected}
      onSelectedChanged={onSelectedChanged}
      image={
        <div className="image-card-preview trash-card-preview">
          {item.kind === "scene" && (
            <span className="trash-card-kind badge badge-info">
              <FormattedMessage id="trash_page.kind_video" />
            </span>
          )}
          {item.preview ? (
            <img
              className="image-card-preview-image"
              loading="lazy"
              alt={title}
              src={preview}
            />
          ) : (
            <span className="trash-card-placeholder">
              <FormattedMessage id="config.trash.no_preview" />
            </span>
          )}
        </div>
      }
      details={
        <div className="trash-card-details">
          <small className="text-muted d-block text-break">
            {item.paths.join(", ")}
          </small>
          <small className="d-block">
            {intl.formatDate(item.deletedAt, {
              dateStyle: "medium",
              timeStyle: "short",
            })}
            {item.size > 0 && (
              <>
                {" · "}
                <FileSize size={item.size} />
              </>
            )}
          </small>
          {item.fileKept && (
            <small className="text-muted d-block">
              <FormattedMessage id="config.trash.file_kept" />
            </small>
          )}
          {item.state === "incomplete" && (
            <small className="text-warning d-block">
              <FormattedMessage id="config.trash.incomplete" />
            </small>
          )}
          {item.error && (
            <small className="text-danger d-block">{item.error}</small>
          )}
          <div className="trash-actions mt-2">
            <Button
              size="sm"
              disabled={busy || item.restoring}
              aria-label={intl.formatMessage(
                { id: "config.trash.restore_label" },
                { title }
              )}
              onClick={() => act({ action: "restore", id: item.id })}
            >
              <FormattedMessage
                id={
                  item.restoring
                    ? "config.trash.restoring"
                    : "config.trash.restore"
                }
              />
            </Button>
            <Button
              size="sm"
              variant="outline-danger"
              disabled={busy || item.restoring}
              onClick={() => {
                if (
                  window.confirm(
                    intl.formatMessage({ id: "config.trash.delete_confirm" })
                  )
                )
                  void act({ action: "delete", id: item.id });
              }}
            >
              <FormattedMessage id="config.trash.delete_forever" />
            </Button>
          </div>
        </div>
      }
    />
  );
};

const Trash: React.FC = () => {
  const intl = useIntl();
  const { status, error, busy, act } = useTrash();
  const [page, setPage] = useState(1);
  const [zoomIndex, setZoomIndex] = useState(storedZoom);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const lastClicked = useRef<string>();
  const [ref, { width }] = useContainerDimensions();
  const cardWidth = useCardWidth(width, zoomIndex, zoomWidths);

  const changeZoom = (value: number) => {
    setZoomIndex(value);
    window.localStorage.setItem(zoomKey, String(value));
  };
  useZoomKeybinds({ zoomIndex, onChangeZoom: changeZoom });

  const items = useMemo(() => status?.items ?? [], [status]);
  const pages = Math.max(1, Math.ceil(items.length / perPage));
  const shown = items.slice((page - 1) * perPage, page * perPage);

  // Keep the page and selection valid as items leave the trash.
  useEffect(() => {
    if (page > pages) setPage(pages);
    setSelected((old) => {
      const ids = new Set(items.map((item) => item.id));
      const kept = new Set([...old].filter((id) => ids.has(id)));
      return kept.size === old.size ? old : kept;
    });
  }, [items, page, pages]);

  const title = intl.formatMessage({ id: "config.trash.heading" });

  function select(id: string, value: boolean, shiftKey: boolean) {
    const next = new Set(selected);
    const from = shown.findIndex((item) => item.id === lastClicked.current);
    const to = shown.findIndex((item) => item.id === id);
    if (shiftKey && from >= 0 && to >= 0) {
      const [a, b] = from < to ? [from, to] : [to, from];
      for (const item of shown.slice(a, b + 1)) next.add(item.id);
    } else if (value) {
      next.add(id);
    } else {
      next.delete(id);
    }
    lastClicked.current = id;
    setSelected(next);
  }

  const chosen = items.filter((item) => selected.has(item.id));
  const restorable = chosen.filter((item) => !item.restoring);

  const restored = Object.entries(status?.restored ?? {}).filter(
    ([id, outcome]) =>
      (outcome.imageId || outcome.sceneId) &&
      !items.some((item) => item.id === id)
  );

  return (
    <main id="trash-page" className="container-fluid">
      <Helmet>
        <title>{`${title} · StashBooru`}</title>
      </Helmet>
      <div className="trash-heading">
        <h1>{title}</h1>
        <p className="text-muted">
          <FormattedMessage id="trash_page.intro" />{" "}
          <Link to="/settings?tab=tasks#trash">
            <FormattedMessage id="trash_page.options" />
          </Link>
        </p>
      </div>

      {status && (
        <div className="trash-toolbar">
          <strong className="trash-usage">
            <FormattedMessage
              id="config.trash.usage"
              values={{
                count: items.length,
                size: <FileSize size={status.usage} />,
              }}
            />
          </strong>
          <ButtonGroup size="sm">
            <Button
              variant="secondary"
              disabled={shown.length === 0}
              onClick={() =>
                setSelected(
                  new Set([...selected, ...shown.map((item) => item.id)])
                )
              }
            >
              <FormattedMessage id="actions.select_all" />
            </Button>
            <Button
              variant="secondary"
              disabled={selected.size === 0}
              onClick={() => setSelected(new Set())}
            >
              <FormattedMessage id="actions.select_none" />
            </Button>
          </ButtonGroup>
          {selected.size > 0 && (
            <ButtonGroup size="sm" className="trash-selection-actions">
              <Button
                disabled={busy || restorable.length === 0}
                onClick={() =>
                  void act(
                    ...restorable.map((item) => ({
                      action: "restore",
                      id: item.id,
                    }))
                  )
                }
              >
                <FormattedMessage
                  id="trash_page.restore_selected"
                  values={{ count: restorable.length }}
                />
              </Button>
              <Button
                variant="outline-danger"
                disabled={busy || restorable.length === 0}
                onClick={() => {
                  if (
                    window.confirm(
                      intl.formatMessage(
                        { id: "trash_page.delete_selected_confirm" },
                        { count: restorable.length }
                      )
                    )
                  )
                    void act(
                      ...restorable.map((item) => ({
                        action: "delete",
                        id: item.id,
                      }))
                    );
                }}
              >
                <FormattedMessage
                  id="trash_page.delete_selected"
                  values={{ count: restorable.length }}
                />
              </Button>
            </ButtonGroup>
          )}
          <Button
            size="sm"
            variant="danger"
            disabled={busy || items.length === 0}
            onClick={() => {
              if (
                window.confirm(
                  intl.formatMessage({ id: "config.trash.empty_confirm" })
                )
              )
                void act({ action: "empty" });
            }}
          >
            <FormattedMessage id="config.trash.empty" />
          </Button>
          <div className="trash-zoom">
            <ZoomSelect zoomIndex={zoomIndex} onChangeZoom={changeZoom} />
          </div>
        </div>
      )}

      {error && <Alert variant="danger">{error}</Alert>}
      {restored.map(([id, outcome]) => (
        <Alert key={id} variant="success" className="trash-restored">
          <FormattedMessage
            id="config.trash.restored"
            values={{
              link: outcome.sceneId ? (
                <Link to={`/scenes/${outcome.sceneId}`}>
                  <FormattedMessage
                    id="config.trash.restored_video_link"
                    values={{ id: outcome.sceneId }}
                  />
                </Link>
              ) : (
                <Link to={`/images/${outcome.imageId}`}>
                  <FormattedMessage
                    id="config.trash.restored_link"
                    values={{ id: outcome.imageId }}
                  />
                </Link>
              ),
            }}
          />
          {outcome.skipped && outcome.skipped.length > 0 && (
            <div>
              <FormattedMessage
                id="config.trash.skipped"
                values={{ list: outcome.skipped.join(", ") }}
              />
            </div>
          )}
        </Alert>
      ))}

      {status && items.length === 0 && (
        <p className="text-muted trash-empty">
          <FormattedMessage id="config.trash.no_items" />
        </p>
      )}
      {pages > 1 && (
        <div className="trash-pagination">
          <PaginationIndex
            itemsPerPage={perPage}
            currentPage={page}
            totalItems={items.length}
          />
          <Pagination
            itemsPerPage={perPage}
            currentPage={page}
            totalItems={items.length}
            onChangePage={setPage}
          />
        </div>
      )}
      <div ref={ref} className="trash-gallery row justify-content-center">
        {shown.map((item) => (
          <TrashCard
            key={item.id}
            item={item}
            width={cardWidth}
            zoomIndex={zoomIndex}
            busy={busy}
            selecting={selected.size > 0}
            selected={selected.has(item.id)}
            onSelectedChanged={(value, shiftKey) =>
              select(item.id, value, shiftKey)
            }
            act={act}
          />
        ))}
      </div>
    </main>
  );
};

export default Trash;
