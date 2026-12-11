import React, { useCallback, useEffect, useState } from "react";
import { Alert, Button, Form } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { Link } from "react-router-dom";
import { FileSize } from "../Shared/FileSize";
import {
  CacheBudgetNote,
  budgetLimit,
  useCacheBudget,
} from "./CacheBudgetSettings";
import {
  GridCard,
  calculateCardWidth,
  useContainerDimensions,
} from "../Shared/GridCard/GridCard";

export interface TrashSettingsValue {
  enabled: boolean;
  retentionDays: number;
  maxSizeGiB: number;
}

interface TrashItem {
  id: string;
  kind: string;
  mediaId: number;
  title: string;
  deletedAt: string;
  state: string;
  size: number;
  paths: string[];
  fileKept: boolean;
  preview: boolean;
  restoring: boolean;
  error?: string;
}

interface TrashOutcome {
  imageId?: number;
  skipped?: string[];
  error?: string;
}

interface TrashStatus {
  settings: TrashSettingsValue;
  folder: string;
  usage: number;
  items: TrashItem[];
  restored?: Record<string, TrashOutcome>;
}

async function readTrash(response: Response): Promise<TrashStatus> {
  if (!response.ok) {
    throw new Error((await response.text()) || response.statusText);
  }
  const value = (await response.json()) as TrashStatus;
  if (!value || !Array.isArray(value.items) || !value.settings) {
    throw new Error("unexpected trash response");
  }
  return value;
}

/** Reads the trash settings, for the delete dialogs. */
export function useTrashSettings(): TrashSettingsValue | undefined {
  const [settings, setSettings] = useState<TrashSettingsValue>();
  useEffect(() => {
    const controller = new AbortController();
    fetch("image/trash", { signal: controller.signal })
      .then(readTrash)
      .then((value) => setSettings(value.settings))
      .catch(() => {});
    return () => controller.abort();
  }, []);
  return settings;
}

const TrashGallery: React.FC<{
  items: TrashItem[];
  busy: boolean;
  act: (body: object, confirmID?: string) => Promise<void>;
}> = ({ items, busy, act }) => {
  const intl = useIntl();
  const [ref, { width }] = useContainerDimensions();
  const cardWidth = width ? calculateCardWidth(width, 220) : undefined;
  return (
    <div ref={ref} className="trash-gallery row justify-content-center">
      {items.map((item) => {
        const title = item.title || item.paths[0]?.split(/[\\/]/).pop() || "";
        const preview = new URL(
          `image/trash/thumbnail?id=${encodeURIComponent(item.id)}`,
          document.baseURI
        ).href;
        return (
          <GridCard
            key={item.id}
            className="trash-card"
            width={cardWidth}
            url={item.preview ? preview : ""}
            title={title}
            image={
              <div className="image-card-preview trash-card-preview">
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
                    onClick={() =>
                      act(
                        { action: "delete", id: item.id },
                        "config.trash.delete_confirm"
                      )
                    }
                  >
                    <FormattedMessage id="config.trash.delete_forever" />
                  </Button>
                </div>
              </div>
            }
          />
        );
      })}
    </div>
  );
};

export const TrashSettings: React.FC = () => {
  const intl = useIntl();
  const [status, setStatus] = useState<TrashStatus>();
  const [draft, setDraft] = useState<TrashSettingsValue>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const budget = useCacheBudget();
  const managedLimit = budgetLimit(budget, "trash");

  const refresh = useCallback(async (signal?: AbortSignal) => {
    const value = await readTrash(await fetch("image/trash", { signal }));
    if (signal?.aborted) return;
    setStatus(value);
    setDraft((previous) => previous ?? value.settings);
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    refresh(controller.signal).catch((cause: unknown) => {
      if (!controller.signal.aborted) setError(String(cause));
    });
    return () => controller.abort();
  }, [refresh]);

  // Poll while a restore runs.
  const restoring = status?.items.some((item) => item.restoring) ?? false;
  useEffect(() => {
    if (!restoring) return;
    const timer = window.setInterval(() => {
      refresh().catch((cause: unknown) => setError(String(cause)));
    }, 2000);
    return () => window.clearInterval(timer);
  }, [restoring, refresh]);

  async function act(body: object, confirmID?: string) {
    if (confirmID && !window.confirm(intl.formatMessage({ id: confirmID }))) {
      return;
    }
    setBusy(true);
    setError("");
    try {
      const value = await readTrash(
        await fetch("image/trash", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        })
      );
      setStatus(value);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      setBusy(false);
    }
  }

  if (!status || !draft) {
    return error ? <Alert variant="danger">{error}</Alert> : null;
  }

  const restoredIDs = Object.entries(status.restored ?? {}).filter(
    ([id, outcome]) =>
      outcome.imageId && !status.items.some((item) => item.id === id)
  );
  const changed =
    draft.enabled !== status.settings.enabled ||
    draft.retentionDays !== status.settings.retentionDays ||
    draft.maxSizeGiB !== status.settings.maxSizeGiB;

  return (
    <div className="trash-settings p-3">
      <p className="sub-heading">
        <FormattedMessage
          id="config.trash.description"
          values={{ folder: <code>{status.folder}</code> }}
        />
      </p>
      <Form.Check
        id="trash-enabled"
        type="switch"
        checked={draft.enabled}
        label={intl.formatMessage({ id: "config.trash.enabled" })}
        onChange={() => setDraft({ ...draft, enabled: !draft.enabled })}
      />
      <Form.Group className="d-flex flex-wrap align-items-end mt-2">
        <Form.Label className="mr-3">
          <FormattedMessage id="config.trash.retention_days" />
          <Form.Control
            id="trash-retention-days"
            type="number"
            min={0}
            value={draft.retentionDays}
            onChange={(e) =>
              setDraft({
                ...draft,
                retentionDays: Math.max(0, Number(e.currentTarget.value) || 0),
              })
            }
          />
        </Form.Label>
        <Form.Label className="mr-3">
          <FormattedMessage id="config.trash.max_size_gib" />
          <Form.Control
            id="trash-max-size"
            type="number"
            min={0}
            value={draft.maxSizeGiB}
            disabled={managedLimit !== undefined}
            onChange={(e) =>
              setDraft({
                ...draft,
                maxSizeGiB: Math.max(0, Number(e.currentTarget.value) || 0),
              })
            }
          />
        </Form.Label>
        {managedLimit !== undefined && (
          <CacheBudgetNote limitBytes={managedLimit} />
        )}
        <Button
          className="mb-3"
          disabled={!changed || busy}
          onClick={() => act({ action: "settings", settings: draft })}
        >
          <FormattedMessage id="actions.save" />
        </Button>
      </Form.Group>
      <Form.Text muted>
        <FormattedMessage id="config.trash.limits_help" />
      </Form.Text>

      {error && <Alert variant="danger">{error}</Alert>}
      {restoredIDs.map(([id, outcome]) => (
        <Alert key={id} variant="success" className="trash-restored">
          <FormattedMessage
            id="config.trash.restored"
            values={{
              link: (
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

      <div className="d-flex align-items-center mt-3 mb-2">
        <strong className="mr-3">
          <FormattedMessage
            id="config.trash.usage"
            values={{
              count: status.items.length,
              size: <FileSize size={status.usage} />,
            }}
          />
        </strong>
        <Button
          variant="danger"
          size="sm"
          disabled={busy || status.items.length === 0}
          onClick={() => act({ action: "empty" }, "config.trash.empty_confirm")}
        >
          <FormattedMessage id="config.trash.empty" />
        </Button>
      </div>

      {status.items.length === 0 ? (
        <p className="text-muted trash-empty">
          <FormattedMessage id="config.trash.no_items" />
        </p>
      ) : (
        <TrashGallery items={status.items} busy={busy} act={act} />
      )}
    </div>
  );
};
