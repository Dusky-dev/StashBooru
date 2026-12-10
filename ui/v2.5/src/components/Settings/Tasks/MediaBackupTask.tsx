import React, { useCallback, useEffect, useState } from "react";
import { Alert, Button, Form, Table } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";

interface MediaBackupSnapshot {
  snapshot: string;
  files: number;
  logicalBytes: number;
}

interface MediaBackupStatus {
  destination: string;
  roots: string[];
  snapshots: MediaBackupSnapshot[];
  busy: boolean;
  available: boolean;
}

const strong = (chunks: React.ReactNode) => <strong>{chunks}</strong>;

interface BackupJob {
  jobID: number;
}

async function readResponse<T>(response: Response): Promise<T> {
  if (!response.ok) {
    throw new Error((await response.text()) || response.statusText);
  }
  return (await response.json()) as T;
}

export const MediaBackupTask: React.FC = () => {
  const intl = useIntl();
  const [status, setStatus] = useState<MediaBackupStatus>();
  const [destination, setDestination] = useState("");
  const [output, setOutput] = useState("");
  const [selectedSnapshot, setSelectedSnapshot] = useState("");
  const [acknowledged, setAcknowledged] = useState(false);
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [lastJob, setLastJob] = useState<number>();

  const refresh = useCallback(
    async (signal?: AbortSignal) => {
      const response = await fetch("image/media-backup", { signal });
      const value = await readResponse<MediaBackupStatus>(response);
      if (signal?.aborted) return;
      if (
        !value ||
        typeof value.destination !== "string" ||
        !Array.isArray(value.roots) ||
        !Array.isArray(value.snapshots)
      ) {
        throw new Error(
          intl.formatMessage({ id: "config.tasks.media_backup.incompatible" })
        );
      }
      setStatus(value);
      setDestination((previous) =>
        previous === "" ? value.destination : previous
      );
      setLoading(false);
    },
    [intl]
  );

  useEffect(() => {
    const controller = new AbortController();
    void refresh(controller.signal).catch((cause: unknown) => {
      if (controller.signal.aborted) return;
      setError(cause instanceof Error ? cause.message : String(cause));
      setLoading(false);
    });
    return () => controller.abort();
  }, [refresh]);

  async function act(
    action: "config" | "backup" | "verify" | "restore",
    snapshot?: string
  ) {
    setBusy(true);
    setError("");
    setMessage("");
    try {
      const response = await fetch("image/media-backup", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          action,
          ...(action === "config" ? { destination } : {}),
          ...(snapshot ? { snapshot } : {}),
          ...(action === "restore" ? { output } : {}),
        }),
      });
      if (action === "config") {
        const result = await readResponse<{ destination: string }>(response);
        setDestination(result.destination);
        setMessage(
          intl.formatMessage({
            id: "config.tasks.media_backup.destination_saved",
          })
        );
      } else {
        const result = await readResponse<BackupJob>(response);
        setLastJob(result.jobID);
        setMessage(
          intl.formatMessage(
            { id: "config.tasks.media_backup.queued" },
            { action, id: result.jobID }
          )
        );
      }
      await refresh();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      setBusy(false);
    }
  }

  const disabled = busy || status?.busy || !status?.available;
  const savedDestination =
    !!status?.destination && destination === status.destination;

  return (
    <section id="media-backup-task" aria-labelledby="media-backup-heading">
      <h2 id="media-backup-heading">
        <FormattedMessage id="config.tasks.media_backup.heading" />
      </h2>
      <p>
        <FormattedMessage id="config.tasks.media_backup.intro" />
      </p>
      <Alert variant="warning">
        <FormattedMessage
          id="config.tasks.media_backup.experimental"
          values={{ strong }}
        />
      </Alert>
      {loading && (
        <p role="status">
          <FormattedMessage id="config.tasks.media_backup.loading" />
        </p>
      )}
      {error && <Alert variant="danger">{error}</Alert>}
      {message && (
        <Alert variant="info" role="status">
          {message}
        </Alert>
      )}
      {status && !status.available && (
        <Alert variant="warning">
          <FormattedMessage id="config.tasks.media_backup.unavailable" />
        </Alert>
      )}
      <Form.Group>
        <Form.Label htmlFor="media-backup-destination">
          <FormattedMessage id="config.tasks.media_backup.destination" />
        </Form.Label>
        <Form.Control
          id="media-backup-destination"
          type="text"
          value={destination}
          disabled={busy || !!status?.busy}
          placeholder="/mnt/backup-drive/stashbooru"
          onChange={(event) => {
            setDestination(event.currentTarget.value);
            setMessage("");
          }}
        />
        <Form.Text className="text-muted">
          <FormattedMessage id="config.tasks.media_backup.destination_help" />
        </Form.Text>
      </Form.Group>
      <Button
        variant="secondary"
        disabled={busy || !!status?.busy || !destination.trim()}
        onClick={() => void act("config")}
      >
        <FormattedMessage id="config.tasks.media_backup.save_destination" />
      </Button>
      <Button
        variant="primary"
        className="ml-2"
        disabled={disabled || !savedDestination || status?.roots?.length === 0}
        onClick={() => void act("backup")}
      >
        <FormattedMessage id="config.tasks.media_backup.back_up" />
      </Button>
      <Button
        variant="secondary"
        className="ml-2"
        disabled={busy}
        onClick={() => {
          setError("");
          void refresh().catch((cause: unknown) =>
            setError(cause instanceof Error ? cause.message : String(cause))
          );
        }}
      >
        <FormattedMessage id="config.tasks.media_backup.refresh" />
      </Button>
      {lastJob !== undefined && (
        <p className="small text-muted mt-2">
          <FormattedMessage
            id="config.tasks.media_backup.last_job"
            values={{ id: lastJob }}
          />
        </p>
      )}
      <p className="small text-muted mt-3">
        <FormattedMessage
          id="config.tasks.media_backup.roots"
          values={{ count: status?.roots?.length ?? 0 }}
        />
        {status?.busy
          ? intl.formatMessage({ id: "config.tasks.media_backup.running" })
          : ""}
      </p>
      {!!status?.snapshots?.length && (
        <>
          <h3>
            <FormattedMessage id="config.tasks.media_backup.snapshots" />
          </h3>
          <Table responsive size="sm">
            <thead>
              <tr>
                <th>
                  <FormattedMessage id="config.tasks.media_backup.column_snapshot" />
                </th>
                <th>
                  <FormattedMessage id="config.tasks.media_backup.column_files" />
                </th>
                <th>
                  <FormattedMessage id="config.tasks.media_backup.column_size" />
                </th>
                <th>
                  <FormattedMessage id="config.tasks.media_backup.column_actions" />
                </th>
              </tr>
            </thead>
            <tbody>
              {status.snapshots.map((snapshot) => (
                <tr key={snapshot.snapshot}>
                  <td className="text-break">{snapshot.snapshot}</td>
                  <td>{snapshot.files.toLocaleString()}</td>
                  <td>
                    <FormattedMessage
                      id="config.tasks.media_backup.size_gib"
                      values={{
                        size: (snapshot.logicalBytes / 1024 ** 3).toFixed(2),
                      }}
                    />
                  </td>
                  <td>
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={disabled}
                      onClick={() => void act("verify", snapshot.snapshot)}
                    >
                      <FormattedMessage id="config.tasks.media_backup.verify" />
                    </Button>{" "}
                    <Button
                      size="sm"
                      variant="outline-secondary"
                      disabled={disabled}
                      onClick={() => {
                        setSelectedSnapshot(snapshot.snapshot);
                        setAcknowledged(false);
                        setOutput("");
                        setError("");
                      }}
                    >
                      <FormattedMessage id="config.tasks.media_backup.restore_to" />
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </Table>
        </>
      )}
      {selectedSnapshot && (
        <div className="mt-3">
          <Alert variant="warning">
            <FormattedMessage
              id="config.tasks.media_backup.restore_warning"
              values={{ strong }}
            />
          </Alert>
          <h3>
            <FormattedMessage
              id="config.tasks.media_backup.restore_heading"
              values={{ snapshot: selectedSnapshot }}
            />
          </h3>
          <Form.Group>
            <Form.Label htmlFor="media-backup-output">
              <FormattedMessage id="config.tasks.media_backup.restore_output" />
            </Form.Label>
            <Form.Control
              id="media-backup-output"
              value={output}
              disabled={disabled}
              onChange={(event) => {
                setOutput(event.currentTarget.value);
                setAcknowledged(false);
              }}
              placeholder="/mnt/recovery/snapshot"
            />
            <Form.Text className="text-muted">
              <FormattedMessage id="config.tasks.media_backup.restore_output_help" />
            </Form.Text>
          </Form.Group>
          <Form.Check
            id="media-backup-confirm"
            type="checkbox"
            checked={acknowledged}
            disabled={disabled}
            onChange={(event) => setAcknowledged(event.currentTarget.checked)}
            label={intl.formatMessage({
              id: "config.tasks.media_backup.confirm",
            })}
          />
          <Button
            variant="secondary"
            disabled={disabled || !acknowledged || !output.trim()}
            onClick={() => void act("restore", selectedSnapshot)}
          >
            <FormattedMessage id="config.tasks.media_backup.reconstruct" />
          </Button>{" "}
          <Button
            variant="outline-secondary"
            disabled={disabled}
            onClick={() => setSelectedSnapshot("")}
          >
            <FormattedMessage id="actions.cancel" />
          </Button>
        </div>
      )}
    </section>
  );
};
