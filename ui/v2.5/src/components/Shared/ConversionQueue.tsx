import { useState } from "react";
import { Button } from "react-bootstrap";
import { JobTable } from "src/components/Settings/Tasks/JobTable";
import { useOptionalJobNotices } from "src/hooks/JobQueue";
import type { JobNotice } from "src/hooks/jobQueueState";

// Server job descriptions (internal/api/routes_media_conversion*.go and
// routes_image_upscale*.go). Keep these in step with the server.
const converterPrefix = "Media converter: ";
const converterActions: Record<string, string> = {
  start: "Convert media",
  "restore-targets": "Revert to originals",
  restore: "Restore original",
  recover: "Recover interrupted conversion",
  configure: "Apply restore cache size",
  review: "Review conversions",
};
const upscaleCopyDescription = "Upscale images (create copies)";
const upscaleRestorePrefix = "Image upscaling restore: ";
const upscaleRestoreActions: Record<string, string> = {
  replace: "Upscale images (replace originals)",
};

export const isConversionJob = (job: JobNotice) =>
  job.description.startsWith(converterPrefix);
export const isUpscalingJob = (job: JobNotice) =>
  job.description === upscaleCopyDescription ||
  job.description.startsWith(upscaleRestorePrefix);

export function processingJobLabel(job: JobNotice) {
  if (job.description.startsWith(converterPrefix)) {
    const action = job.description.slice(converterPrefix.length);
    return converterActions[action] ?? `Media converter: ${action}`;
  }
  if (job.description.startsWith(upscaleRestorePrefix)) {
    const action = job.description.slice(upscaleRestorePrefix.length);
    return upscaleRestoreActions[action] ?? job.description;
  }
  return job.description;
}

const activeStatuses = ["READY", "RUNNING", "STOPPING"];

/**
 * The live job queue, limited to one kind of processing job, shown inside a
 * dialog so people don't have to leave it to follow or stop their work.
 */
export function ProcessingQueue({
  title,
  filter,
  highlightJobID,
  emptyMessage,
}: {
  title: string;
  filter: (job: JobNotice) => boolean;
  highlightJobID?: number;
  emptyMessage: string;
}) {
  const notices = useOptionalJobNotices();
  const [open, setOpen] = useState(true);
  if (!notices) return null;
  const jobs = notices.entries.map(({ job }) => job).filter(filter);
  const running = jobs.filter((job) => job.status === "RUNNING").length;
  const queued = jobs.filter((job) => job.status === "READY").length;
  const counts = [
    running ? `${running} running` : "",
    queued ? `${queued} queued` : "",
  ]
    .filter(Boolean)
    .join(", ");
  const active = jobs.some((job) => activeStatuses.includes(job.status));
  const id = `processing-queue-${title.toLowerCase().replace(/\W+/g, "-")}`;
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
          {open ? "Hide" : "Show"}
        </Button>
      </div>
      {open && (
        <div id={id} className="processing-queue-jobs">
          {jobs.length || active ? (
            <JobTable
              compact
              filter={filter}
              label={processingJobLabel}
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
      title="Conversion queue"
      filter={isConversionJob}
      highlightJobID={highlightJobID}
      emptyMessage="No conversions are queued or running."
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
      title="Upscaling queue"
      filter={isUpscalingJob}
      highlightJobID={highlightJobID}
      emptyMessage="No upscaling jobs are queued or running."
    />
  );
}
