import { useEffect, useRef, useState, type ReactNode } from "react";
import { Badge, Button, ProgressBar } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { Link } from "react-router-dom";
import { copyText } from "src/utils/clipboard";

const statusLabels = {
  queued: "Queued",
  running: "Running",
  stopping: "Stopping",
  completed: "Completed",
  cancelled: "Cancelled",
  failed: "Failed",
  completed_with_errors: "Completed with errors",
};

export function JobStatusBadge({
  status,
  hasErrors = false,
}: {
  status: string;
  hasErrors?: boolean;
}) {
  const intl = useIntl();
  const states: Record<string, [keyof typeof statusLabels, string]> = {
    ready: ["queued", "secondary"],
    queued: ["queued", "secondary"],
    running: ["running", "primary"],
    stopping: ["stopping", "warning"],
    finished: ["completed", "success"],
    complete: ["completed", "success"],
    cancelled: ["cancelled", "secondary"],
    failed: ["failed", "danger"],
  };
  const known = states[status.toLowerCase()];
  if (!known) return <Badge variant="secondary">{status}</Badge>;
  const [name, variant] = known;
  const partial = name === "completed" && hasErrors;
  const label = partial ? "completed_with_errors" : name;
  return (
    <Badge variant={partial ? "warning" : variant}>
      {intl.formatMessage({
        id: `job_table.status.${label}`,
        defaultMessage: statusLabels[label],
      })}
    </Badge>
  );
}

// Keep full error text available to copy even when a caller limits visible rows.
export function JobErrorDetails({
  error,
  children,
}: {
  error?: string | null;
  children?: ReactNode;
}) {
  const intl = useIntl();
  const [feedback, setFeedback] = useState<{
    error: typeof error;
    message: string;
  }>();
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  async function copy() {
    try {
      await copyText(error ?? "");
      if (mounted.current)
        setFeedback({
          error,
          message: intl.formatMessage({
            id: "job_table.error_copied",
            defaultMessage: "Error copied.",
          }),
        });
    } catch (cause) {
      if (mounted.current) setFeedback({ error, message: String(cause) });
    }
  }
  return (
    <div className="job-error-details">
      <div
        className="job-error"
        style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}
      >
        {children ??
          (error ||
            intl.formatMessage({
              id: "job_table.no_details",
              defaultMessage: "No error details supplied.",
            }))}
      </div>
      <Button
        size="sm"
        variant="secondary"
        disabled={!error}
        onClick={() => void copy()}
      >
        <FormattedMessage
          id="job_table.copy_error"
          defaultMessage="Copy error"
        />
      </Button>
      <div role="status">
        {feedback?.error === error ? feedback?.message : ""}
      </div>
    </div>
  );
}

export interface ProcessingJobItem {
  target: { kind: "image" | "scene"; id: number };
  error?: string;
}
export interface ProcessingJob {
  jobID: number;
  status: string;
  total: number;
  error?: string;
  backend?: string;
  notice?: string;
  action?: string;
  items: ProcessingJobItem[];
}
function itemLabel(item: ProcessingJobItem) {
  return item.target.id > 0
    ? `${item.target.kind === "image" ? "Image" : "Video"} #${item.target.id}`
    : "Unknown item";
}

export function ProcessingJobFeedback({
  job,
  onCancel,
  cancelling = false,
  onNavigate,
}: {
  job: ProcessingJob;
  onCancel: () => void;
  cancelling?: boolean;
  onNavigate: () => void;
}) {
  const errors = job.items.filter((item) => item.error);
  const errorText = [
    job.error,
    ...errors.map((item) => `${itemLabel(item)}: ${item.error}`),
  ]
    .filter(Boolean)
    .join("\n");
  const active = ["queued", "running"].includes(job.status.toLowerCase());
  return (
    <section className="mb-3" aria-label="Conversion job feedback">
      <div role="status">
        <strong>
          {job.action ?? "Conversion"} job #{job.jobID}
        </strong>{" "}
        <JobStatusBadge status={job.status} hasErrors={!!errorText} />
        <span>
          {" "}
          · {job.items.length}/{job.total} processed
        </span>
        {job.backend && <span> · {job.backend} worker</span>}
      </div>
      {job.notice && <p className="text-muted">{job.notice}</p>}
      {active && (
        <>
          <ProgressBar
            animated
            now={job.total ? (100 * job.items.length) / job.total : 0}
          />
          <Button
            size="sm"
            variant="secondary"
            className="my-2"
            disabled={cancelling}
            onClick={onCancel}
          >
            {cancelling ? "Requesting cancellation…" : "Cancel remaining work"}
          </Button>
        </>
      )}
      {errorText && (
        <div className="bg-dark border rounded p-2 my-2">
          <JobErrorDetails error={errorText}>
            {job.error && <div>{job.error}</div>}
            <div
              role="log"
              aria-label="Conversion errors"
              style={{ maxHeight: "12rem", overflowY: "auto" }}
            >
              {errors.slice(0, 50).map((item, index) => (
                <div
                  key={`${item.target.kind}-${item.target.id}-${index}`}
                  className="text-danger"
                >
                  {Number.isSafeInteger(item.target.id) &&
                  item.target.id > 0 ? (
                    <Link
                      to={`/${item.target.kind === "image" ? "images" : "scenes"}/${item.target.id}`}
                      onClick={onNavigate}
                    >
                      {itemLabel(item)}
                    </Link>
                  ) : (
                    itemLabel(item)
                  )}
                  : {item.error}
                </div>
              ))}
            </div>
            {errors.length > 50 && (
              <p>
                Showing 50 of {errors.length} item errors. Copy error includes
                all returned errors.
              </p>
            )}
          </JobErrorDetails>
        </div>
      )}
      <p className="small text-muted mb-1">
        Cancellation stops remaining work; completed results are retained. Live
        job details are temporary; saved conversion records and available
        originals are in History.
      </p>
    </section>
  );
}
