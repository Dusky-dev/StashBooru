import {
  faBan,
  faCheck,
  faCircle,
  faCircleExclamation,
  faCog,
  faHourglassStart,
  faTimes,
} from "@fortawesome/free-solid-svg-icons";
import React, { useEffect, useRef, useState } from "react";
import { Alert, Button, Card, ProgressBar } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { humanizeDuration } from "src/utils/duration";
import { Icon } from "src/components/Shared/Icon";
import { mutateStopJob } from "src/core/StashService";
import * as GQL from "src/core/generated-graphql";
import { useJobNotices } from "src/hooks/JobQueue";
import { JobNotice, jobKey } from "src/hooks/jobQueueState";
import {
  JobErrorDetails,
  JobStatusBadge,
} from "src/components/Shared/JobFeedback";

interface IJob {
  job: JobNotice;
  expiresAt?: number;
  onDismiss: () => void;
  label?: (job: JobNotice) => string;
  highlighted?: boolean;
}

const Task: React.FC<IJob> = ({
  job,
  expiresAt,
  onDismiss,
  label,
  highlighted = false,
}) => {
  const description = label?.(job) ?? job.description;
  const intl = useIntl();
  const { locale } = intl;
  const [stopping, setStopping] = useState(false);
  const [className, setClassName] = useState("");
  const [actionMessage, setActionMessage] = useState("");
  const mounted = useRef(true);

  useEffect(() => {
    const timer = window.setTimeout(() => setClassName("fade-in"));
    return () => {
      mounted.current = false;
      window.clearTimeout(timer);
    };
  }, []);

  useEffect(() => {
    if (expiresAt === undefined) {
      setClassName("fade-in");
      return;
    }
    const timer = window.setTimeout(
      () => setClassName("fade-out"),
      Math.max(0, expiresAt - Date.now() - 200)
    );
    return () => window.clearTimeout(timer);
  }, [expiresAt]);

  async function stopJob() {
    setStopping(true);
    setActionMessage(
      intl.formatMessage({
        id: "job_table.stop_requesting",
        defaultMessage: "Requesting stop…",
      })
    );
    try {
      await mutateStopJob(job.id);
      if (mounted.current)
        setActionMessage(
          intl.formatMessage({
            id: "job_table.stop_requested",
            defaultMessage: "Stop requested; waiting for a job update.",
          })
        );
    } catch (e) {
      if (mounted.current) {
        setActionMessage(String(e));
        setStopping(false);
      }
    }
  }

  function canStop() {
    return (
      !stopping &&
      (job.status === GQL.JobStatus.Ready ||
        job.status === GQL.JobStatus.Running)
    );
  }

  function getStatusClass() {
    switch (job.status) {
      case GQL.JobStatus.Ready:
        return "ready";
      case GQL.JobStatus.Running:
        return "running";
      case GQL.JobStatus.Stopping:
        return "stopping";
      case GQL.JobStatus.Finished:
        return "finished";
      case GQL.JobStatus.Cancelled:
        return "cancelled";
      case GQL.JobStatus.Failed:
        return "failed";
    }
  }

  function getStatusIcon() {
    let icon = faCircle;
    let iconClass = "";
    switch (job.status) {
      case GQL.JobStatus.Ready:
        icon = faHourglassStart;
        break;
      case GQL.JobStatus.Running:
        icon = faCog;
        iconClass = "fa-spin";
        break;
      case GQL.JobStatus.Stopping:
        icon = faCog;
        iconClass = "fa-spin";
        break;
      case GQL.JobStatus.Finished:
        icon = faCheck;
        break;
      case GQL.JobStatus.Cancelled:
        icon = faBan;
        break;
      case GQL.JobStatus.Failed:
        icon = faCircleExclamation;
        break;
    }

    return <Icon icon={icon} className={`fa-fw ${iconClass}`} />;
  }

  function maybeRenderProgress() {
    if (
      job.status === GQL.JobStatus.Running &&
      job.progress !== undefined &&
      job.progress !== null
    ) {
      const progress = job.progress * 100;
      return (
        <ProgressBar
          animated
          now={progress}
          label={`${progress.toFixed(0)}%`}
        />
      );
    }
  }

  function maybeRenderETA() {
    if (
      job.status === GQL.JobStatus.Running &&
      job.startTime !== null &&
      job.startTime !== undefined &&
      job.progress !== null &&
      job.progress !== undefined &&
      job.progress > 0
    ) {
      const now = new Date();
      const start = new Date(job.startTime);
      const nowMS = now.valueOf();
      const startMS = start.valueOf();
      const elapsed = nowMS - startMS;
      const remaining = (elapsed * (1 - job.progress)) / job.progress;
      const remainingStr = humanizeDuration(remaining, locale);
      return (
        <span className="job-eta">
          <FormattedMessage id="eta" />: {remainingStr}
        </span>
      );
    }
  }

  function maybeRenderSubTasks() {
    if (
      job.status === GQL.JobStatus.Running ||
      job.status === GQL.JobStatus.Stopping
    ) {
      return (
        <div>
          {/* XXbiome-ignore-start react/no-array-index-key: intentional */}
          {(job.subTasks ?? []).map((t, i) => (
            <div className="job-subtask" key={i}>
              {t}
            </div>
          ))}
          {/* XXbiome-ignore-end react/no-array-index-key: intentional */}
        </div>
      );
    }

    if (job.status === GQL.JobStatus.Failed) {
      return (
        <>
          <JobErrorDetails error={job.error} />
          <div className="job-actions">
            <Button size="sm" variant="secondary" onClick={onDismiss}>
              <FormattedMessage
                id="job_table.dismiss"
                defaultMessage="Dismiss"
              />
            </Button>
          </div>
        </>
      );
    }
  }

  return (
    <li
      className={`job ${className}${highlighted ? " job-highlighted" : ""}`}
      data-job-key={jobKey(job)}
    >
      <div>
        {[
          GQL.JobStatus.Ready,
          GQL.JobStatus.Running,
          GQL.JobStatus.Stopping,
        ].includes(job.status as GQL.JobStatus) && (
          <Button
            className="minimal stop"
            size="sm"
            onClick={() => stopJob()}
            disabled={!canStop()}
            aria-label={intl.formatMessage(
              { id: "job_table.stop", defaultMessage: "Stop {description}" },
              { description }
            )}
          >
            <Icon icon={faTimes} />
          </Button>
        )}
        <div className={`job-status ${getStatusClass()}`}>
          <div className="job-description">
            <div>
              {getStatusIcon()}
              <span>{description}</span> <JobStatusBadge status={job.status} />
              {highlighted && (
                <span className="job-highlight-note">
                  {" · "}
                  <FormattedMessage id="processing_queue.started_here" />
                </span>
              )}
            </div>
            {maybeRenderETA()}
          </div>
          <div>{maybeRenderProgress()}</div>
          {maybeRenderSubTasks()}
          <div role="status">{actionMessage}</div>
        </div>
      </div>
    </li>
  );
};

export interface JobTableProps {
  /** Show only the jobs this returns true for. */
  filter?: (job: JobNotice) => boolean;
  /** Friendlier text for a job's description. */
  label?: (job: JobNotice) => string;
  /** Mark this job as the one the surrounding view started. */
  highlightJobID?: number;
  emptyMessage?: string;
  /** Leave out the explanation above the table (for embedded queues). */
  compact?: boolean;
  className?: string;
}

export const JobTable: React.FC<JobTableProps> = ({
  filter,
  label,
  highlightJobID,
  emptyMessage,
  compact = false,
  className,
}) => {
  const intl = useIntl();
  const {
    entries: allEntries,
    error,
    storageWarning,
    dismiss,
    refresh,
  } = useJobNotices();
  const entries = filter
    ? allEntries.filter(({ job }) => filter(job))
    : allEntries;
  const failed = entries.some(({ job }) => job.status === GQL.JobStatus.Failed);
  // Job IDs restart with the server, so a retained failure can share the
  // highlighted ID: mark only the newest job with it.
  const highlightKey =
    highlightJobID && highlightJobID > 0
      ? entries
          .map(({ job }) => job)
          .filter((job) => job.id === String(highlightJobID))
          .sort((a, b) => Date.parse(b.addTime) - Date.parse(a.addTime))
          .map(jobKey)[0]
      : undefined;
  function dismissFailures() {
    if (!filter) return dismiss();
    for (const { job } of entries) {
      if (job.status === GQL.JobStatus.Failed) dismiss(jobKey(job));
    }
  }

  return (
    <>
      {!compact && (
        <p className="small text-muted px-2">
          <FormattedMessage
            id="job_table.about"
            defaultMessage="Live queue: completed and cancelled jobs leave after about ten seconds. Failed-job notices survive refresh in this tab; closing the tab ends them. Jobs completed while disconnected are not recovered as history."
          />
        </p>
      )}
      <Card className={`job-table${className ? ` ${className}` : ""}`}>
        <div className="job-actions">
          {failed && (
            <>
              <small>
                <FormattedMessage
                  id="job_table.failed_kept"
                  defaultMessage="Failed jobs stay here until dismissed in this browser tab."
                />
              </small>
              <Button size="sm" variant="secondary" onClick={dismissFailures}>
                <FormattedMessage
                  id="job_table.dismiss_all"
                  defaultMessage="Dismiss all failures"
                />
              </Button>
            </>
          )}
          <Button size="sm" variant="link" onClick={refresh}>
            <FormattedMessage
              id="job_table.refresh"
              defaultMessage="Refresh jobs"
            />
          </Button>
        </div>
        {error && (
          <Alert variant="warning">
            <FormattedMessage
              id="job_table.unavailable"
              defaultMessage="Job updates are unavailable. Server work may continue; Refresh jobs retries."
            />
            <JobErrorDetails error={error} />
          </Alert>
        )}
        {storageWarning && (
          <Alert variant="warning">
            <FormattedMessage
              id="job_table.storage_unavailable"
              defaultMessage="Browser storage is unavailable. Failed jobs will be kept until you leave or refresh this application."
            />
          </Alert>
        )}
        <ul>
          {!entries.length && !error ? (
            <li className="empty-queue-message fade-in">
              {emptyMessage ??
                intl.formatMessage({ id: "config.tasks.empty_queue" })}
            </li>
          ) : undefined}
          {entries.map(({ job, expiresAt }) => (
            <Task
              job={job}
              expiresAt={expiresAt}
              key={jobKey(job)}
              onDismiss={() => dismiss(jobKey(job))}
              label={label}
              highlighted={!!highlightKey && jobKey(job) === highlightKey}
            />
          ))}
        </ul>
      </Card>
    </>
  );
};
