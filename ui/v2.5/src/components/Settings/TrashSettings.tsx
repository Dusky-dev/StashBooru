import React, { useEffect, useState } from "react";
import { Alert, Button, Form } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { Link } from "react-router-dom";
import { faTrashAlt } from "@fortawesome/free-solid-svg-icons";
import { FileSize } from "../Shared/FileSize";
import { ModalComponent } from "../Shared/Modal";
import {
  CacheBudgetNote,
  budgetLimit,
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
  const { status, error, busy, act } = useTrash();
  const [draft, setDraft] = useState<TrashSettingsValue>();
  const [confirmDisable, setConfirmDisable] = useState(false);
  const budget = useCacheBudget();
  const managedLimit = budgetLimit(budget, "trash");

  useEffect(() => {
    if (status) setDraft((previous) => previous ?? status.settings);
  }, [status]);

  if (!status || !draft) {
    return error ? <Alert variant="danger">{error}</Alert> : null;
  }

  const changed =
    draft.enabled !== status.settings.enabled ||
    draft.retentionDays !== status.settings.retentionDays ||
    draft.maxSizeGiB !== status.settings.maxSizeGiB;

  function save() {
    // Turning the trash off with items still in it empties it first, so
    // nothing lingers on disk with no way to reach it from the navbar.
    if (
      draft &&
      status?.settings.enabled &&
      !draft.enabled &&
      status.items.length > 0
    ) {
      setConfirmDisable(true);
      return;
    }
    if (
      draft &&
      status &&
      status.items.length > 0 &&
      limitsTighten(status.settings, draft, managedLimit !== undefined) &&
      !window.confirm(intl.formatMessage({ id: "config.trash.limits_confirm" }))
    ) {
      return;
    }
    void act({ action: "settings", settings: draft });
  }

  function emptyAndDisable() {
    setConfirmDisable(false);
    if (!draft) return;
    // Empty first: if that fails, the trash stays on with its items.
    void act({ action: "empty" }, { action: "settings", settings: draft });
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
        <CacheBudgetNote limitBytes={managedLimit} />
        <Button className="mb-3" disabled={!changed || busy} onClick={save}>
          <FormattedMessage id="actions.save" />
        </Button>
      </Form.Group>
      <Form.Text muted>
        <FormattedMessage id="config.trash.limits_help" />
      </Form.Text>
      {error && <Alert variant="danger">{error}</Alert>}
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
          onClick: emptyAndDisable,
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
