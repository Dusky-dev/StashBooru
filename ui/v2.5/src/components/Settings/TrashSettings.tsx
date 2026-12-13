import React, { useEffect, useRef, useState } from "react";
import { Alert, Button, Form } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { Link } from "react-router-dom";
import { faTrashAlt } from "@fortawesome/free-solid-svg-icons";
import { FileSize } from "../Shared/FileSize";
import { ModalComponent } from "../Shared/Modal";
import {
  CacheBudgetNote,
  budgetCache,
  notifyCacheBudgetChanged,
  saveBudgetCacheSize,
  useCacheBudget,
} from "./CacheBudgetSettings";
import { TrashSettingsValue, useTrash } from "../Trash/useTrash";

/** True when saving `next` can delete items the current settings keep. */
function limitsTighten(
  current: TrashSettingsValue,
  next: TrashSettingsValue,
  managedSize: boolean
): boolean {
  const lower = (was: number, now: number) =>
    now > 0 && (was === 0 || now < was);
  return (
    lower(current.retentionDays, next.retentionDays) ||
    (!managedSize && lower(current.maxSizeGiB, next.maxSizeGiB))
  );
}

export const TrashSettings: React.FC = () => {
  const intl = useIntl();
  const { status, error, busy, act, refresh } = useTrash();
  const [draft, setDraft] = useState<TrashSettingsValue>();
  const [confirmDisable, setConfirmDisable] = useState(false);
  // With the main cache size on, the size box is the trash's row there.
  const budget = useCacheBudget();
  const managed = budgetCache(budget, "trash");
  // Cache sizes can change the trash's own limit too; follow it.
  const ownBytes = budget?.caches.find((c) => c.id === "trash")?.ownLimitBytes;
  const seenOwn = useRef<number>();
  useEffect(() => {
    if (ownBytes === undefined) return;
    const first = seenOwn.current === undefined;
    seenOwn.current = ownBytes;
    if (first) return;
    const gib = ownBytes < 0 ? 0 : Math.round(ownBytes / 1024 ** 3);
    setDraft((previous) =>
      previous ? { ...previous, maxSizeGiB: gib } : previous
    );
    refresh().catch(() => {});
  }, [ownBytes, refresh]);
  const savedShare =
    managed?.sizeGiB === null || managed === undefined
      ? ""
      : String(managed.sizeGiB);
  const [share, setShare] = useState(savedShare);
  const [shareError, setShareError] = useState("");
  const [savingShare, setSavingShare] = useState(false);
  useEffect(() => setShare(savedShare), [savedShare]);
  const shareGiB = share.trim() === "" ? null : Number(share);
  const shareValid =
    shareGiB === null || (Number.isFinite(shareGiB) && shareGiB >= 0);

  useEffect(() => {
    if (status) setDraft((previous) => previous ?? status.settings);
  }, [status]);

  if (!status || !draft) {
    return error ? <Alert variant="danger">{error}</Alert> : null;
  }

  const settingsChanged =
    draft.enabled !== status.settings.enabled ||
    draft.retentionDays !== status.settings.retentionDays ||
    draft.maxSizeGiB !== status.settings.maxSizeGiB;
  const shareChanged = !!managed && share !== savedShare;
  const changed = settingsChanged || shareChanged;

  /** `emptied`: the trash was just emptied to turn it off. */
  async function save(emptied = false) {
    if (!draft || !status) return;
    // Turning the trash off with items still in it empties it first, so
    // nothing lingers on disk with no way to reach it from the navbar.
    if (
      !emptied &&
      status.settings.enabled &&
      !draft.enabled &&
      status.items.length > 0
    ) {
      setConfirmDisable(true);
      return;
    }
    if (
      !emptied &&
      status.items.length > 0 &&
      limitsTighten(status.settings, draft, !!managed) &&
      !window.confirm(intl.formatMessage({ id: "config.trash.limits_confirm" }))
    ) {
      return;
    }
    if (shareChanged) {
      // The cache size save asks about trimming itself.
      setSavingShare(true);
      setShareError("");
      try {
        if (!(await saveBudgetCacheSize(intl, "trash", shareGiB))) return;
      } catch (cause) {
        setShareError(cause instanceof Error ? cause.message : String(cause));
        return;
      } finally {
        setSavingShare(false);
      }
    }
    if (settingsChanged) {
      await act({ action: "settings", settings: draft });
      if (draft.maxSizeGiB !== status.settings.maxSizeGiB)
        notifyCacheBudgetChanged();
    }
  }

  async function emptyAndDisable() {
    setConfirmDisable(false);
    // Empty first: if that fails, the trash stays on with its items.
    if (await act({ action: "empty" })) await save(true);
  }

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
          {managed ? (
            <Form.Control
              id="trash-max-size"
              type="number"
              min={0}
              step={0.25}
              value={share}
              placeholder={intl.formatMessage({
                id: "config.cache_budget.automatic",
              })}
              isInvalid={!shareValid}
              onChange={(e) => setShare(e.currentTarget.value)}
            />
          ) : (
            <Form.Control
              id="trash-max-size"
              type="number"
              min={0}
              value={draft.maxSizeGiB}
              onChange={(e) =>
                setDraft({
                  ...draft,
                  maxSizeGiB: Math.max(0, Number(e.currentTarget.value) || 0),
                })
              }
            />
          )}
        </Form.Label>
        <CacheBudgetNote limitBytes={managed?.limitBytes} />
        <Button
          className="mb-3"
          disabled={!changed || !shareValid || busy || savingShare}
          onClick={() => void save()}
        >
          <FormattedMessage id="actions.save" />
        </Button>
      </Form.Group>
      <Form.Text muted>
        <FormattedMessage id="config.trash.limits_help" />
      </Form.Text>
      {(error || shareError) && (
        <Alert variant="danger">{error || shareError}</Alert>
      )}
      <ModalComponent
        show={confirmDisable}
        icon={faTrashAlt}
        header={intl.formatMessage({
          id: "config.trash.disable_confirm_title",
        })}
        dialogClassName="trash-disable-confirm"
        onHide={() => setConfirmDisable(false)}
        accept={{
          text: intl.formatMessage({
            id: "config.trash.disable_confirm_action",
          }),
          variant: "danger",
          onClick: () => void emptyAndDisable(),
        }}
        cancel={{
          variant: "secondary",
          onClick: () => setConfirmDisable(false),
        }}
      >
        <FormattedMessage
          id="config.trash.disable_confirm"
          values={{ count: status.items.length }}
        />
      </ModalComponent>
      <div className="d-flex align-items-center mt-3">
        <strong className="mr-3 trash-usage">
          <FormattedMessage
            id="config.trash.usage"
            values={{
              count: status.items.length,
              size: <FileSize size={status.usage} />,
            }}
          />
        </strong>
        <Link to="/trash" className="btn btn-secondary btn-sm trash-open">
          <FormattedMessage id="trash_page.open" />
        </Link>
      </div>
    </div>
  );
};
