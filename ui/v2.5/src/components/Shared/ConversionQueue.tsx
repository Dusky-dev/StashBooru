import { useState } from "react";
import { type IntlShape, useIntl } from "react-intl";
import { Button } from "react-bootstrap";
import { JobTable } from "src/components/Settings/Tasks/JobTable";
import { useOptionalJobNotices } from "src/hooks/JobQueue";
import type { JobNotice } from "src/hooks/jobQueueState";

// Server job descriptions (internal/api/routes_media_conversion*.go and
// routes_image_upscale*.go). Keep these in step with the server.
const converterPrefix = "Media converter: ";
const converterActions: Record<string, string> = {
  start: "start",
  "restore-targets": "restore_targets",
  restore: "restore",
  recover: "recover",
  configure: "configure",
  estimate: "estimate",
};
const upscaleCopyDescription = "Upscale images (create copies)";
const upscaleRestorePrefix = "Image upscaling restore: ";
const upscaleRestoreActions: Record<string, string> = {
  replace: "upscale_replace",
  configure: "upscale_configure",
  restore: "upscale_restore",
  recover: "upscale_recover",
};

export const isConversionJob = (job: JobNotice) =>
  job.description.startsWith(converterPrefix);
export const isUpscalingJob = (job: JobNotice) =>
  job.description === upscaleCopyDescription ||
  job.description.startsWith(upscaleRestorePrefix);

export function processingJobLabel(intl: IntlShape, job: JobNotice) {
  const message = (key: string | undefined) =>
    key
      ? intl.formatMessage({ id: `processing_queue.job.${key}` })
      : job.description;
  if (job.description.startsWith(converterPrefix))
    return message(
      converterActions[job.description.slice(converterPrefix.length)]
    );
  if (job.description === upscaleCopyDescription)
    return message("upscale_copies");
  if (job.description.startsWith(upscaleRestorePrefix))
    return message(
      upscaleRestoreActions[job.description.slice(upscaleRestorePrefix.length)]
    );
  return job.description;
}

const activeStatuses = ["READY", "RUNNING", "STOPPING"];

/**
 * The live job queue, limited to one kind of processing job, shown inside a
 * dialog so people don't have to leave it to follow or stop their work.
 */
export function ProcessingQueue({
  kind,
  filter,
  highlightJobID,
}: {
  kind: "conversion" | "upscaling";
  filter: (job: JobNotice) => boolean;
  highlightJobID?: number;
}) {
  const intl = useIntl();
  const notices = useOptionalJobNotices();
  const [open, setOpen] = useState(true);
  if (!notices) return null;
  const title = intl.formatMessage({ id: `processing_queue.${kind}_title` });
  const emptyMessage = intl.formatMessage({
    id: `processing_queue.${kind}_empty`,
  });
  const jobs = notices.entries.map(({ job }) => job).filter(filter);
  const running = jobs.filter((job) => job.status === "RUNNING").length;
  const queued = jobs.filter((job) => job.status === "READY").length;
  const counts =
    running || queued
      ? intl.formatMessage(
          { id: "processing_queue.counts" },
          { running, queued, separator: running && queued ? ", " : "" }
        )
      : "";
  const active = jobs.some((job) => activeStatuses.includes(job.status));
  const id = `processing-queue-${kind}`;
  return (
    <section className="processing-queue mb-3" aria-label={title}>
      <div className="d-flex align-items-center justify-content-between">
        <h2 className="h6 mb-1">
          {title}
          {counts && <span className="text-muted"> ({counts})</span>}
        </h2>
        <Button
          size="sm"
          variant="link"
          aria-expanded={open}
          aria-controls={id}
          onClick={() => setOpen((value) => !value)}
        >
          {intl.formatMessage({
            id: open ? "processing_queue.hide" : "processing_queue.show",
          })}
        </Button>
      </div>
      {open && (
        <div id={id} className="processing-queue-jobs">
          {jobs.length || active || notices.error ? (
            <JobTable
              compact
              filter={filter}
              label={(job) => processingJobLabel(intl, job)}
              highlightJobID={highlightJobID}
              emptyMessage={emptyMessage}
            />
          ) : (
            <p className="small text-muted mb-0">{emptyMessage}</p>
          )}
        </div>
      )}
    </section>
  );
}

export function ConversionQueue({
  highlightJobID,
}: {
  highlightJobID?: number;
}) {
  return (
    <ProcessingQueue
      kind="conversion"
      filter={isConversionJob}
      highlightJobID={highlightJobID}
    />
  );
}

export function UpscalingQueue({
  highlightJobID,
}: {
  highlightJobID?: number;
}) {
  return (
    <ProcessingQueue
      kind="upscaling"
      filter={isUpscalingJob}
      highlightJobID={highlightJobID}
    />
  );
}
