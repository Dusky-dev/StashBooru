import { useProcessingJob, sameProcessingJob } from "./useProcessingJob";
import {
  JobErrorDetails,
  JobStatusBadge,
  ProcessingJobFeedback,
} from "./JobFeedback";
import React, { useCallback, useEffect, useState } from "react";
import {
  BudgetCacheSizeField,
  CacheBudgetNote,
  budgetCache,
  notifyCacheBudgetChanged,
  useCacheBudget,
} from "src/components/Settings/CacheBudgetSettings";
import { useIntl } from "react-intl";
import {
  Alert,
  Button,
  Col,
  Form,
  Modal,
  Row,
  Spinner,
  Tab,
  Table,
  Tabs,
} from "react-bootstrap";
import { Link } from "react-router-dom";
import {
  conversionEndpoint as endpoint,
  conversionResponse as response,
  ConversionConfig,
  ConversionFormat as Format,
  ConversionPlan,
  SavingsThresholds,
  ConversionEstimate,
  ConversionDiskReservation,
  isJXLOutput,
} from "./mediaConversion";
import { ConversionEstimateView } from "./ConversionEstimate";
import {
  conversionSettingsLink,
  useConversionEnabled,
} from "./conversionSwitch";
import { SavingsThresholdFields, validSavings } from "./SavingsThresholdFields";

interface Target {
  kind: "image" | "scene";
  id: number;
}
interface TargetRestoreStatus {
  target: Target;
  converted: boolean;
  restorable: boolean;
}
const targetKey = (target: Target) => `${target.kind}:${target.id}`;
interface Options {
  format: string;
  hardware: string;
  quality: number;
  effort: number;
  decodingSpeed: number;
  lossless: boolean;
  allowLarger: boolean;
  dropAudio: boolean;
  allowAlphaLoss: boolean;
}
interface FileSnapshot {
  id: number;
  basename: string;
  path: string;
  size: number;
  fingerprints: { Type: string; Fingerprint: string | number }[];
}
interface Conversion {
  id: string;
  status: string;
  createdAt: string;
  cached: boolean;
  error?: string;
  before: { image?: FileSnapshot; video?: FileSnapshot };
  after: { image?: FileSnapshot; video?: FileSnapshot };
  result: { encoder: string; seconds: number };
  backend: string;
}
interface Stats {
  converted: number;
  savedBytes: number;
  averageSavedBytes: number;
  savedPercent: number;
  cacheBytes: number;
  netSavedBytes: number;
  largerFiles: number;
  skipped: number;
  failed: number;
}
interface Job {
  jobID: number;
  batch: string;
  status: string;
  total: number;
  error?: string;
  backend?: string;
  notice?: string;
  action?: string;
  estimate?: ConversionEstimate;
  reservation?: ConversionDiskReservation;
  items: {
    target: Target;
    recordID?: string;
    status?: string;
    error?: string;
    reason?: string;
  }[];
}
interface State {
  config: ConversionConfig;
  stats: Stats;
  batchStats: Stats;
  latestStats: Stats;
  history: Conversion[];
  historyTotal: number;
  job?: Job;
  jobUnavailable?: boolean;
}
const GiB = 1024 ** 3;

function decodingSpeedLevels(format: Format) {
  if (format.decodingSpeedLevels) return format.decodingSpeedLevels;
  if (format.controls.includes("fasterDecoding")) return 4;
  return format.controls.includes("decodingSpeed") &&
    (format.id.startsWith("av1-") || format.id === "avif")
    ? 1
    : 0;
}

function supportsControl(format: Format, control: string) {
  return (
    format.controls.includes(control) ||
    (control === "decodingSpeed" && format.controls.includes("fasterDecoding"))
  );
}

function decodingSpeedLabel(format: Format, speed: number) {
  const levels = decodingSpeedLevels(format);
  if (levels === 1)
    return `, AV1 low-complexity decode ${speed > 0 ? "on" : "off"}`;
  return levels > 1 ? `, decode speed ${speed}/${levels}` : "";
}

function bytes(n: number) {
  const unit = Math.abs(n) >= GiB ? GiB : 1024 ** 2;
  return `${(n / unit).toLocaleString(undefined, { maximumFractionDigits: 2 })} ${unit === GiB ? "GiB" : "MiB"}`;
}
function StatsView({ value }: { value: Stats }) {
  return (
    <Row className="mb-3">
      <Col xs={12} sm={6} lg={3} className="mb-2">
        <strong>{bytes(value.savedBytes)}</strong>
        <div>
          Applied conversion savings ({value.savedPercent.toFixed(1)}%,
          weighted)
        </div>
      </Col>
      <Col xs={12} sm={6} lg={3} className="mb-2">
        <strong>{bytes(value.averageSavedBytes)}</strong>
        <div>Average per file</div>
      </Col>
      <Col xs={12} sm={6} lg={3} className="mb-2">
        <strong>{bytes(value.cacheBytes)}</strong>
        <div>Version cache</div>
      </Col>
      <Col xs={12} sm={6} lg={3} className="mb-2">
        <strong>{bytes(value.netSavedBytes)}</strong>
        <div>Net media storage savings</div>
      </Col>
    </Row>
  );
}

export const MediaConversionDialog: React.FC<{
  kind: "image" | "scene";
  selectedIds: string[];
  targets?: Target[];
  onHide: () => void;
}> = ({ kind, selectedIds, targets: mixedTargets, onHide }) => {
  const targets =
    mixedTargets ?? selectedIds.map((id) => ({ kind, id: Number(id) }));
  const hasVideos = targets.some((target) => target.kind === "scene");
  // While conversion is off, the dialog only reverts converted media.
  const conversionOn = useConversionEnabled();
  const selectedCount = targets.length;
  const intl = useIntl();
  const [useEncodingDefaults, setUseEncodingDefaults] = useState(true);
  const [autoEffort, setAutoEffort] = useState(false);
  const [useDecodingSpeedDefaults, setUseDecodingSpeedDefaults] =
    useState(true);
  const [resolvedBackend, setResolvedBackend] = useState("");
  const [workerNotice, setWorkerNotice] = useState("");
  const [capabilityAttempt, setCapabilityAttempt] = useState(0);
  const [plans, setPlans] = useState<ConversionPlan[]>([]);
  const [loadingPreview, setLoadingPreview] = useState(true);
  const [previewError, setPreviewError] = useState("");
  const [formats, setFormats] = useState<Format[]>([]);
  const [loadingCapabilities, setLoadingCapabilities] = useState(false);
  const [capabilityError, setCapabilityError] = useState("");
  const [state, setState] = useState<State>();
  const [restoreLookup, setRestoreLookup] = useState<{
    key: string;
    targets: TargetRestoreStatus[];
  }>();
  const [restoreLookupError, setRestoreLookupError] = useState("");
  const [historyOffset, setHistoryOffset] = useState(0);
  const [tab, setTab] = useState("convert");
  const [showAdvancedTools, setShowAdvancedTools] = useState(false);
  const [includeConverted, setIncludeConverted] = useState(false);
  const [savings, setSavings] = useState<SavingsThresholds>();
  const {
    job: liveJob,
    remember: rememberJob,
    unavailable: jobUnavailable,
    notice: jobNotice,
  } = useProcessingJob(endpoint);
  const jobID = liveJob?.jobID ?? 0;
  const jobBatch = liveJob?.batch ?? "";
  const [cacheGiB, setCacheGiB] = useState<number>();
  const restoreBudget = budgetCache(useCacheBudget(), "conversion_restore");
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [options, setOptions] = useState<Options>({
    format: "auto",
    hardware: "auto",
    quality: kind === "scene" ? 80 : 90,
    effort: 7,
    decodingSpeed: kind === "scene" ? 0 : 2,
    lossless: false,
    allowLarger: false,
    dropAudio: false,
    allowAlphaLoss: false,
  });
  const running =
    state?.job?.status === "queued" || state?.job?.status === "running";
  const busy = submitting || running;
  const hasLoadedState = Boolean(state);
  const jobStatusKey = `${state?.job?.batch ?? ""}:${state?.job?.status ?? ""}`;
  const defaultOutputIDs = [
    ...new Set(plans.filter((p) => !p.error).map((p) => p.output)),
  ];
  const defaultOutputLabel = defaultOutputIDs
    .map((id) => formats.find((f) => f.id === id)?.label ?? id.toUpperCase())
    .join(" / ");
  const outputIDs =
    options.format === "auto" ? defaultOutputIDs : [options.format];
  const chosenFormats = formats.filter((f) => outputIDs.includes(f.id));
  const supports = (control: string) =>
    chosenFormats.some(
      (f) =>
        supportsControl(f, control) ||
        (control === "quality" && f.controls.includes("distance"))
    );
  const decodingSpeedFor = (format: Format) => {
    if (!supportsControl(format, "decodingSpeed")) return 0;
    if (!useDecodingSpeedDefaults) return options.decodingSpeed;
    const relevant = plans.filter((plan) => plan.output === format.id);
    const plan = relevant[0] ?? plans[0];
    const speed = plan?.decodingSpeed ?? plan?.fasterDecoding ?? 0;
    return decodingSpeedLevels(format) === 1 ? (speed > 0 ? 1 : 0) : speed;
  };
  const encodersFor = (f: Format) => {
    if (
      decodingSpeedFor(f) > 0 &&
      decodingSpeedLevels(f) === 1 &&
      f.controls.includes("decodingSpeed")
    ) {
      return f.cpu.filter((encoder) => encoder === "libaom-av1");
    }
    return options.hardware === "gpu"
      ? f.gpu
      : options.hardware === "auto" && f.gpu.length
        ? f.gpu
        : f.cpu;
  };
  const gpuDecodeSpeedConflict =
    options.hardware === "gpu" &&
    chosenFormats.some(
      (f) => decodingSpeedFor(f) > 0 && decodingSpeedLevels(f) === 1
    );
  const canEncode =
    outputIDs.length > 0 &&
    chosenFormats.length === outputIDs.length &&
    chosenFormats.every((f) => f.available && encodersFor(f).length > 0) &&
    !gpuDecodeSpeedConflict;
  const targetsJSON = JSON.stringify(targets);
  // Converting again is a one-off choice for the current selection.
  // biome-ignore lint/correctness/useExhaustiveDependencies: reset when the selection changes.
  useEffect(() => setIncludeConverted(false), [targetsJSON]);
  const restoreLookupKey = `${targetsJSON}:${jobStatusKey}`;
  const defaultsJSON = JSON.stringify([
    state?.config.formatDefaults,
    state?.config.encodingDefaults,
  ]);
  const backend = state?.config.backend;

  const refresh = useCallback(
    async (signal?: AbortSignal) => {
      const result = await fetch(
        `${endpoint}?jobID=${jobID}&batch=${jobBatch}&offset=${historyOffset}`,
        { signal }
      ).then(response<State>);
      if (signal?.aborted) return;
      if (
        result.jobUnavailable ||
        (result.job && (!liveJob || !sameProcessingJob(liveJob, result.job)))
      ) {
        result.job = undefined;
        if (liveJob) jobUnavailable();
      }
      setState(result);
      setSavings((existing) => existing ?? result.config.savings);
      setCacheGiB(
        (existing) => existing ?? result.config.cacheLimitBytes / GiB
      );
    },
    [jobID, jobBatch, liveJob, jobUnavailable, historyOffset]
  );

  useEffect(() => {
    const controller = new AbortController();
    const poll = () =>
      void refresh(controller.signal).catch((e: Error) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    poll();
    const timer = window.setInterval(poll, 2500);
    return () => {
      controller.abort();
      window.clearInterval(timer);
    };
  }, [refresh]);

  // Check the currently active file version, not merely this dialog's last
  // action. A completed job (including a restore) refreshes the primary button.
  useEffect(() => {
    if (!hasLoadedState || running) return;
    const controller = new AbortController();
    setRestoreLookup(undefined);
    setRestoreLookupError("");
    void fetch(endpoint, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        action: "restore-status",
        targets: JSON.parse(targetsJSON),
      }),
      signal: controller.signal,
    })
      .then(response<{ targets: TargetRestoreStatus[] }>)
      .then((result) => {
        if (!controller.signal.aborted) {
          setRestoreLookup({ key: restoreLookupKey, targets: result.targets });
        }
      })
      .catch((e: Error) => {
        if (!controller.signal.aborted) setRestoreLookupError(e.message);
      });
    return () => controller.abort();
  }, [targetsJSON, restoreLookupKey, hasLoadedState, running]);

  useEffect(() => {
    if (!backend || !conversionOn) return;
    const controller = new AbortController();
    setFormats([]);
    setResolvedBackend("");
    setWorkerNotice("");
    setLoadingCapabilities(true);
    setCapabilityError("");
    void fetch(`${endpoint}?capabilities=1&refresh=${capabilityAttempt}`, {
      signal: controller.signal,
    })
      .then(
        response<{
          formats: Format[];
          backend: string;
          notice: string;
        }>
      )
      .then((v) => {
        if (!controller.signal.aborted) {
          setFormats(v.formats);
          setResolvedBackend(v.backend);
          setWorkerNotice(v.notice);
        }
      })
      .catch((e: Error) => {
        if (!controller.signal.aborted) setCapabilityError(e.message);
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoadingCapabilities(false);
      });
    return () => controller.abort();
  }, [backend, capabilityAttempt, conversionOn]);

  useEffect(() => {
    if (!backend || !defaultsJSON || !conversionOn) return;
    const controller = new AbortController();
    setLoadingPreview(true);
    setPreviewError("");
    void fetch(endpoint, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        action: "preview",
        targets: JSON.parse(targetsJSON),
      }),
      signal: controller.signal,
    })
      .then(response<{ plans: ConversionPlan[] }>)
      .then((v) => {
        if (!controller.signal.aborted) {
          setPlans(v.plans);
          const first = v.plans.find((p) => !p.error);
          if (first)
            setOptions((old) => ({
              ...old,
              quality: first.quality,
              effort: first.effort,
              decodingSpeed: first.decodingSpeed ?? first.fasterDecoding ?? 0,
              allowLarger: first.allowLarger ?? false,
              lossless: first.lossless ?? false,
              dropAudio: first.dropAudio ?? false,
              allowAlphaLoss: first.allowAlphaLoss ?? false,
            }));
        }
      })
      .catch((e: Error) => {
        if (!controller.signal.aborted) setPreviewError(e.message);
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoadingPreview(false);
      });
    return () => controller.abort();
  }, [targetsJSON, defaultsJSON, backend, conversionOn]);

  async function action(payload: object) {
    setSubmitting(true);
    setError("");
    try {
      const result = await fetch(endpoint, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      }).then(response<{ jobID?: number; batch?: string }>);
      if (result.jobID) {
        const identity = rememberJob(result);
        setHistoryOffset(0);
        setState((old) =>
          old
            ? {
                ...old,
                job: identity
                  ? {
                      ...identity,
                      status: "queued",
                      total: 0,
                      items: [],
                    }
                  : undefined,
              }
            : old
        );
      } else await refresh();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSubmitting(false);
    }
  }

  const planText = (plan: ConversionPlan) => {
    const output = formats.find((f) => f.id === plan.output);
    const decodeSpeed = output
      ? decodingSpeedLabel(
          output,
          useDecodingSpeedDefaults
            ? (plan.decodingSpeed ?? plan.fasterDecoding ?? 0)
            : options.decodingSpeed
        )
      : "";
    if (plan.error)
      return `${plan.count} ${plan.count === 1 ? "file" : "files"}: ${plan.error}`;
    const safety = useEncodingDefaults
      ? [
          plan.allowLarger ? "keep larger" : "",
          plan.lossless ? "lossless" : "",
          plan.dropAudio ? "audio loss allowed" : "",
          plan.allowAlphaLoss ? "alpha loss allowed" : "",
        ]
          .filter(Boolean)
          .map((v) => ` · ${v}`)
          .join("")
      : "";
    const effortAuto = useEncodingDefaults
      ? !!plan.autoEffort
      : autoEffort && isJXLOutput(plan.output);
    const effort = effortAuto
      ? intl.formatMessage({ id: "media_conversion.effort_auto_summary" })
      : `effort ${useEncodingDefaults ? plan.effort : options.effort}`;
    return `${plan.count} ${plan.count === 1 ? "file" : "files"}: ${plan.input.toUpperCase()} → ${output?.label ?? plan.output} · quality ${useEncodingDefaults ? plan.quality : options.quality}, ${effort}${decodeSpeed}${safety}${!loadingCapabilities && !output?.available ? " — unavailable on this worker" : ""}`;
  };

  const reviewRequest = {
    options,
    savings,
    useQuality: true,
    useEncodingDefaults,
    autoEffort: !useEncodingDefaults && autoEffort,
    useDecodingSpeedDefaults,
    targets,
  };
  const statuses =
    restoreLookup?.key === restoreLookupKey ? restoreLookup.targets : undefined;
  const converted = new Set(
    statuses
      ?.filter((item) => item.converted)
      .map((item) => targetKey(item.target))
  );
  const restorable = new Set(
    statuses
      ?.filter((item) => item.restorable)
      .map((item) => targetKey(item.target))
  );
  const statusReady =
    !!statuses &&
    targets.every((target) =>
      statuses.some((item) => targetKey(item.target) === targetKey(target))
    );
  const allConverted =
    statusReady &&
    selectedCount > 0 &&
    targets.every((target) => converted.has(targetKey(target)));
  const allRestorable =
    allConverted &&
    targets.every((target) => restorable.has(targetKey(target)));
  const anyConverted =
    statusReady && targets.some((target) => converted.has(targetKey(target)));
  // Converting again is explicit; by default converted files are skipped.
  const reconvert = anyConverted && includeConverted;
  const restoreAction = allConverted && !reconvert;
  const remainingTargets = reconvert
    ? targets
    : targets.filter((target) => !converted.has(targetKey(target)));
  const canConvert =
    !busy &&
    !!savings &&
    validSavings(savings) &&
    canEncode &&
    selectedCount > 0 &&
    !loadingCapabilities &&
    (options.format !== "auto" || (!loadingPreview && !previewError)) &&
    Number.isFinite(options.quality) &&
    options.quality >= 0 &&
    options.quality <= 100 &&
    Number.isInteger(options.effort) &&
    options.effort >= 1 &&
    options.effort <= 9;

  return (
    <Modal show onHide={onHide} size="xl" scrollable>
      <Modal.Header closeButton>
        <Modal.Title>Media converter</Modal.Title>
      </Modal.Header>
      <Modal.Body>
        {!conversionOn && (
          <Alert variant="info" id="converter-turned-off">
            Conversion is turned off, so you can only revert media that was
            converted before.{" "}
            <Link to={conversionSettingsLink} onClick={onHide}>
              Turn it on in Processing settings
            </Link>
          </Alert>
        )}
        {jobNotice && <Alert variant="info">{jobNotice}</Alert>}
        {error && (
          <Alert variant="danger">
            <JobErrorDetails error={error} />
          </Alert>
        )}
        {state?.job && (
          <ProcessingJobFeedback
            job={state.job}
            cancelling={submitting}
            onCancel={() => void action({ action: "cancel", jobID, jobBatch })}
            onNavigate={onHide}
          />
        )}
        <div className="d-flex justify-content-end mb-2">
          <Button
            size="sm"
            variant="link"
            aria-expanded={showAdvancedTools}
            onClick={() => {
              setShowAdvancedTools((value) => !value);
              setTab("convert");
            }}
          >
            {showAdvancedTools ? "Hide advanced tools" : "Advanced tools"}
          </Button>
        </div>
        <Tabs
          id="media-converter-tabs"
          activeKey={tab}
          onSelect={(key) => setTab(key ?? "convert")}
          className={showAdvancedTools ? "mb-3" : "d-none"}
        >
          <Tab eventKey="convert" title="Convert">
            <p className="text-muted">
              {restoreAction
                ? "Restore the selected media to its original version."
                : !conversionOn
                  ? "Select converted media to revert it to its original version."
                  : `Choose a format and convert ${remainingTargets.length} selected ${mixedTargets ? "media entries" : kind === "scene" ? "videos" : "images"}.`}
            </p>
            <details className="settings-details mb-3">
              <summary>What happens to my files?</summary>
              <Alert variant="info" className="mt-2">
                Conversion preserves the library entries and metadata. The
                original version is kept in the restore cache when space and
                retention settings allow. Revert works only while that version
                is available. Keep separate backups.
              </Alert>
            </details>
            {conversionOn && (
              <Row>
                <Form.Group as={Col} xs={12} controlId="converter-format">
                  <Form.Label>Output format</Form.Label>
                  <Form.Control
                    className="input-control"
                    as="select"
                    value={options.format}
                    disabled={busy || loadingCapabilities}
                    onChange={(e) => {
                      const format = e.target.value;
                      const selected = formats.find((f) => f.id === format);
                      const levels = selected
                        ? decodingSpeedLevels(selected)
                        : 0;
                      setOptions({
                        ...options,
                        format,
                        decodingSpeed:
                          format === "auto"
                            ? options.decodingSpeed
                            : levels > 0
                              ? Math.min(options.decodingSpeed, levels)
                              : 0,
                      });
                    }}
                  >
                    <option value="auto">
                      Saved defaults
                      {loadingPreview
                        ? " — reading input formats…"
                        : ` — ${defaultOutputLabel || "unavailable"}`}
                    </option>
                    {formats
                      .filter((f) => !hasVideos || f.family === "video")
                      .map((f) => (
                        <option
                          key={f.id}
                          value={f.id}
                          disabled={!f.available || !encodersFor(f).length}
                        >
                          {f.label}
                          {!f.available || !encodersFor(f).length
                            ? " — unavailable with this processor"
                            : ""}
                        </option>
                      ))}
                  </Form.Control>
                  <Form.Text>
                    <Link
                      to="/settings?tab=processing#media-converter"
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      Edit format defaults in Processing settings
                    </Link>
                  </Form.Text>
                </Form.Group>
              </Row>
            )}
            <div className="mb-3">
              <Button
                id="converter-primary-action"
                variant="primary"
                disabled={
                  busy ||
                  !statusReady ||
                  (restoreAction
                    ? !allRestorable
                    : !conversionOn || !canConvert)
                }
                onClick={() => {
                  setIncludeConverted(false);
                  void action(
                    restoreAction
                      ? { action: "restore-targets", targets }
                      : {
                          ...reviewRequest,
                          action: "start",
                          targets: remainingTargets,
                        }
                  );
                }}
              >
                {!statusReady
                  ? "Checking conversion state…"
                  : restoreAction
                    ? "Revert"
                    : !conversionOn
                      ? "Conversion is turned off"
                      : reconvert
                        ? intl.formatMessage({
                            id: "media_conversion.convert_again",
                            defaultMessage: "Revert and convert",
                          })
                        : remainingTargets.length < selectedCount
                          ? "Convert remaining"
                          : "Convert"}
              </Button>
              {restoreAction && conversionOn && (
                <Button
                  id="converter-revert-convert"
                  variant="secondary"
                  className="ml-2"
                  disabled={busy || !canConvert}
                  onClick={() => {
                    setIncludeConverted(false);
                    void action({
                      ...reviewRequest,
                      action: "start",
                      targets,
                    });
                  }}
                >
                  {intl.formatMessage({
                    id: "media_conversion.convert_again",
                    defaultMessage: "Revert and convert",
                  })}
                </Button>
              )}
              {conversionOn && anyConverted && !allConverted && (
                <Form.Check
                  id="converter-include-converted"
                  className="mt-2"
                  checked={includeConverted}
                  disabled={busy}
                  onChange={(e) => setIncludeConverted(e.target.checked)}
                  label={intl.formatMessage({
                    id: "media_conversion.include_converted",
                    defaultMessage:
                      "Also revert and convert files that were converted before",
                  })}
                />
              )}
              {conversionOn && anyConverted && (reconvert || allConverted) && (
                <small className="d-block text-muted mt-1">
                  {intl.formatMessage({
                    id: "media_conversion.include_converted_help",
                    defaultMessage:
                      "Each file is reverted to its original first while the original is still in the restore cache, then converted. If the original is gone, the current converted file is encoded again and kept only if the new file is smaller.",
                  })}
                </small>
              )}
              {statusReady &&
                !allConverted &&
                !reconvert &&
                remainingTargets.length < selectedCount && (
                  <small className="d-block text-muted mt-2">
                    Already converted files will be skipped. Select converted
                    files separately to revert them.
                  </small>
                )}
              {restoreAction && !allRestorable && (
                <small className="d-block text-warning mt-2">
                  Original version is no longer available in the restore cache.
                </small>
              )}
              {restoreLookupError && (
                <Alert variant="warning" className="mt-2">
                  Could not check the current conversion state:{" "}
                  {restoreLookupError}
                </Alert>
              )}
            </div>
            {conversionOn && (
              <>
                {gpuDecodeSpeedConflict && (
                  <Alert variant="warning">
                    AV1 low-complexity decode uses the CPU libaom encoder.
                    Choose Auto or CPU to convert with this setting.
                  </Alert>
                )}
                {loadingCapabilities && (
                  <p>
                    <Spinner animation="border" size="sm" /> Probing codec and
                    hardware support…
                  </p>
                )}
                {capabilityError && (
                  <Alert variant="warning">{capabilityError}</Alert>
                )}
                {workerNotice && <Alert variant="info">{workerNotice}</Alert>}
                {options.format === "auto" && (
                  <div className="mb-3">
                    {loadingPreview ? (
                      <span>Reading input formats…</span>
                    ) : null}
                    {previewError && (
                      <Alert variant="warning">{previewError}</Alert>
                    )}
                    {!loadingPreview && plans.length > 0 && (
                      <details className="settings-details">
                        <summary>Resolved format details</summary>
                        <div className="mt-2">
                          {plans.map((plan, index) => (
                            <div
                              key={`${plan.input}-${plan.output}-${index}`}
                              className={`mb-1${plan.error ? " text-warning" : ""}`}
                            >
                              {planText(plan)}
                            </div>
                          ))}
                        </div>
                      </details>
                    )}
                  </div>
                )}
                <details className="settings-details mb-3">
                  <summary>
                    Encoding and worker options
                    {options.hardware !== "auto" &&
                      ` · ${options.hardware === "cpu" ? "CPU only" : "GPU only"}`}
                    {(!useEncodingDefaults || !useDecodingSpeedDefaults) &&
                      " · custom overrides"}
                  </summary>
                  <Row>
                    <Form.Group
                      as={Col}
                      xs={12}
                      md={4}
                      controlId="converter-hardware"
                    >
                      <Form.Label>Processor</Form.Label>
                      <Form.Control
                        className="input-control"
                        as="select"
                        value={options.hardware}
                        disabled={busy}
                        onChange={(e) =>
                          setOptions({ ...options, hardware: e.target.value })
                        }
                      >
                        <option value="auto">Prefer GPU, otherwise CPU</option>
                        <option value="cpu">CPU</option>
                        <option
                          value="gpu"
                          disabled={
                            !chosenFormats.length ||
                            chosenFormats.some((f) => !f.gpu.length) ||
                            chosenFormats.some(
                              (f) =>
                                decodingSpeedFor(f) > 0 &&
                                decodingSpeedLevels(f) === 1
                            )
                          }
                        >
                          GPU
                        </option>
                      </Form.Control>
                      <Form.Text className="text-muted">
                        {chosenFormats
                          .map(
                            (f) =>
                              `${f.label}: ${encodersFor(f)[0] ?? "unavailable"}`
                          )
                          .join(" · ")}
                        {chosenFormats.some((f) => decodingSpeedFor(f) > 0) &&
                          options.hardware === "auto" &&
                          chosenFormats.some(
                            (f) => decodingSpeedLevels(f) === 1
                          ) &&
                          " · AV1 decode-speed mode uses the CPU libaom encoder"}
                      </Form.Text>
                    </Form.Group>
                  </Row>
                  <p className="text-muted">
                    Worker:{" "}
                    {resolvedBackend === "remote"
                      ? "remote tagging worker"
                      : resolvedBackend === "local"
                        ? "this StashBooru server"
                        : "checking availability…"}
                  </p>
                  <Button
                    size="sm"
                    variant="secondary"
                    className="mb-3"
                    disabled={busy || loadingCapabilities}
                    onClick={() => setCapabilityAttempt((v) => v + 1)}
                  >
                    Recheck worker
                  </Button>
                  <Form.Check
                    id="converter-saved-encoding"
                    label="Use saved quality, effort and safety defaults for each input format"
                    checked={useEncodingDefaults}
                    disabled={busy}
                    onChange={(e) => setUseEncodingDefaults(e.target.checked)}
                  />
                  <Form.Check
                    id="converter-saved-decoding-speed"
                    label="Use saved decode-speed defaults for each input format"
                    checked={useDecodingSpeedDefaults}
                    disabled={busy}
                    onChange={(e) =>
                      setUseDecodingSpeedDefaults(e.target.checked)
                    }
                  />
                  <Form.Text className="text-muted d-block mb-2">
                    Uncheck saved defaults to set one-off values without
                    changing the per-format defaults.
                  </Form.Text>
                  {!useEncodingDefaults && (
                    <Row>
                      {(["quality", "effort"] as const)
                        .filter((key) => supports(key))
                        .map((key) => (
                          <Form.Group
                            as={Col}
                            key={key}
                            controlId={`converter-${key}`}
                          >
                            <Form.Label>
                              {key === "quality"
                                ? "Quality (higher = better)"
                                : "Effort (higher = slower)"}
                            </Form.Label>
                            <Form.Control
                              className="text-input"
                              type="number"
                              min={key === "effort" ? 1 : 0}
                              max={key === "effort" ? 9 : 100}
                              step={1}
                              value={options[key]}
                              disabled={busy}
                              onChange={(e) =>
                                setOptions({
                                  ...options,
                                  [key]: Number(e.target.value),
                                })
                              }
                            />
                          </Form.Group>
                        ))}
                      {supports("effort") &&
                        chosenFormats.some((f) => isJXLOutput(f.id)) && (
                          <Form.Group
                            as={Col}
                            controlId="converter-auto-effort"
                          >
                            <Form.Check
                              type="checkbox"
                              label={intl.formatMessage({
                                id: "media_conversion.auto_effort",
                              })}
                              checked={autoEffort}
                              disabled={busy}
                              onChange={(e) => setAutoEffort(e.target.checked)}
                            />
                            <Form.Text className="text-muted">
                              {intl.formatMessage({
                                id: "media_conversion.auto_effort_help",
                              })}
                            </Form.Text>
                          </Form.Group>
                        )}
                    </Row>
                  )}
                  {!useDecodingSpeedDefaults &&
                    supports("decodingSpeed") &&
                    (() => {
                      const levels = Math.max(
                        ...chosenFormats.map(decodingSpeedLevels)
                      );
                      return levels === 1 ? (
                        <Row>
                          <Form.Group
                            as={Col}
                            controlId="converter-decoding-speed"
                          >
                            <Form.Check
                              type="checkbox"
                              label="AV1 low-complexity decode (CPU)"
                              checked={options.decodingSpeed > 0}
                              disabled={busy || options.hardware === "gpu"}
                              onChange={(e) =>
                                setOptions({
                                  ...options,
                                  decodingSpeed: e.target.checked ? 1 : 0,
                                })
                              }
                            />
                          </Form.Group>
                        </Row>
                      ) : (
                        <Row>
                          <Form.Group
                            as={Col}
                            controlId="converter-decoding-speed"
                          >
                            <Form.Label>
                              Decode speed tier (0–{levels})
                            </Form.Label>
                            <Form.Control
                              className="text-input"
                              type="number"
                              min={0}
                              max={levels}
                              step={1}
                              value={options.decodingSpeed}
                              disabled={busy}
                              onChange={(e) =>
                                setOptions({
                                  ...options,
                                  decodingSpeed: Number(e.target.value),
                                })
                              }
                            />
                          </Form.Group>
                        </Row>
                      );
                    })()}
                  {supports("quality") && (
                    <p className="text-muted">
                      Quality ranges from 0 to 100. JPEG XL quality 100 is
                      lossless. Equal values across codecs do not imply equal
                      quality. Higher effort trades encoding time for
                      compression.
                    </p>
                  )}
                  {supports("decodingSpeed") && (
                    <p className="text-muted">
                      Decode-speed controls depend on the selected codec. JPEG
                      XL supports tiers 0–4. AV1 can enable low-complexity
                      decoding on a compatible libaom CPU encoder. This changes
                      how the output is encoded; browser playback speed still
                      depends on the browser decoder and hardware.
                    </p>
                  )}
                  <Form.Check
                    id="converter-larger"
                    label="Saved keep-larger preference (compression savings policy takes precedence)"
                    checked={options.allowLarger}
                    disabled
                    onChange={(e) =>
                      setOptions({ ...options, allowLarger: e.target.checked })
                    }
                  />
                  {supports("lossless") && (
                    <Form.Check
                      id="converter-lossless"
                      label="Lossless WebP"
                      checked={options.lossless}
                      disabled={busy || useEncodingDefaults}
                      onChange={(e) =>
                        setOptions({ ...options, lossless: e.target.checked })
                      }
                    />
                  )}
                  <Form.Check
                    id="converter-audio"
                    label="Allow discarding audio"
                    checked={options.dropAudio}
                    disabled={busy || useEncodingDefaults}
                    onChange={(e) =>
                      setOptions({ ...options, dropAudio: e.target.checked })
                    }
                  />
                  <Form.Check
                    id="converter-alpha"
                    label="Allow losing transparency for formats without alpha"
                    checked={options.allowAlphaLoss}
                    disabled={busy || useEncodingDefaults}
                    onChange={(e) =>
                      setOptions({
                        ...options,
                        allowAlphaLoss: e.target.checked,
                      })
                    }
                  />
                </details>
              </>
            )}
            {showAdvancedTools && conversionOn && (
              <>
                <h5>Savings minimums for this batch</h5>
                {savings && (
                  <SavingsThresholdFields
                    value={savings}
                    onChange={setSavings}
                    disabled={busy}
                    prefix="converter-job"
                  />
                )}
                <p>
                  <strong>Estimate savings</strong> measures a sample and
                  deletes its outputs; it is optional and cannot be applied.
                </p>
                <div className="d-flex flex-wrap">
                  <Button
                    variant="secondary"
                    className="my-3"
                    disabled={
                      busy ||
                      !canEncode ||
                      !selectedCount ||
                      loadingCapabilities ||
                      (options.format === "auto" &&
                        (loadingPreview || !!previewError)) ||
                      !savings ||
                      !validSavings(savings) ||
                      !Number.isFinite(options.quality) ||
                      options.quality < 0 ||
                      options.quality > 100 ||
                      !Number.isInteger(options.effort) ||
                      options.effort < 1 ||
                      options.effort > 9
                    }
                    onClick={() =>
                      void action({ ...reviewRequest, action: "estimate" })
                    }
                  >
                    Estimate savings
                  </Button>
                </div>
                {state?.job?.action === "estimate" && (
                  <ConversionEstimateView
                    estimate={state.job.estimate}
                    reservation={state.job.reservation}
                  />
                )}
              </>
            )}
            {state?.job && (
              <div>
                <p className="mt-2">
                  Applied in this batch: {state.batchStats.converted}; skipped{" "}
                  {state.job.items.filter((i) => i.status === "skipped").length}
                  ; failed {state.job.items.filter((i) => i.error).length}.{" "}
                  {bytes(state.batchStats.savedBytes)} saved,{" "}
                  {state.batchStats.largerFiles} larger outputs.
                </p>
                {state.job.items.some((item) => item.reason) && (
                  <ul className="small text-muted mb-2">
                    {state.job.items
                      .filter((item) => item.reason)
                      .map((item) => (
                        <li key={targetKey(item.target)}>
                          {intl.formatMessage(
                            {
                              id: "media_conversion.skipped_reason",
                              defaultMessage: "{target} skipped: {reason}",
                            },
                            {
                              target: `${intl.formatMessage({
                                id:
                                  item.target.kind === "scene"
                                    ? "scene"
                                    : "image",
                                defaultMessage:
                                  item.target.kind === "scene"
                                    ? "Video"
                                    : "Image",
                              })} ${item.target.id}`,
                              reason: item.reason,
                            }
                          )}
                        </li>
                      ))}
                  </ul>
                )}
              </div>
            )}
            {state && state.latestStats.converted > 0 && !running && (
              <p className="text-muted">
                Latest conversion batch: {state.latestStats.converted} converted
                · {bytes(state.latestStats.savedBytes)} saved (
                {state.latestStats.savedPercent.toFixed(1)}%) ·{" "}
                {bytes(state.latestStats.averageSavedBytes)} average per file.
              </p>
            )}
          </Tab>
          <Tab eventKey="statistics" title="History">
            {state && (
              <>
                <h5>All conversions</h5>
                <StatsView value={state.stats} />
                {state.batchStats.converted > 0 && (
                  <>
                    <h5>Latest selected batch</h5>
                    <StatsView value={state.batchStats} />
                  </>
                )}
                <p className="text-muted">
                  Net savings include retained restore-cache copies and may be
                  negative until cache eviction. Repeated conversions are
                  combined per file. Generated previews, temporary files and
                  filesystem compression are excluded.
                </p>
              </>
            )}
            <h5>Version cache and restoration</h5>
            <p>
              Originals are cached after conversion. When you restore an
              original, the converted bytes are cached too so Unrestore can
              switch back without re-encoding. Cached versions are evicted when
              the cache exceeds its limit. Zero disables retention.
            </p>
            {restoreBudget ? (
              <BudgetCacheSizeField
                cache={restoreBudget}
                controlId="converter-cache"
                label="Restore cache limit (GiB)"
                saveLabel="Save limit and trim cache"
                disabled={busy}
              />
            ) : (
              <Row className="align-items-end">
                <Form.Group as={Col} xs={6} controlId="converter-cache">
                  <Form.Label>Restore cache limit (GiB)</Form.Label>
                  <Form.Control
                    className="text-input"
                    type="number"
                    min={0}
                    step={0.25}
                    value={cacheGiB ?? ""}
                    disabled={busy}
                    onChange={(e) => setCacheGiB(Number(e.target.value))}
                  />
                  <CacheBudgetNote />
                </Form.Group>
                <Col className="mb-3">
                  <Button
                    variant="secondary"
                    disabled={
                      busy ||
                      cacheGiB === undefined ||
                      !Number.isFinite(cacheGiB) ||
                      cacheGiB < 0
                    }
                    onClick={() =>
                      void action({
                        action: "configure",
                        cacheLimitBytes: Math.round((cacheGiB ?? 20) * GiB),
                      }).then(notifyCacheBudgetChanged)
                    }
                  >
                    Save limit and trim cache
                  </Button>
                </Col>
              </Row>
            )}
            <h5>Conversion history</h5>
            <div className="mb-2">
              <Button
                size="sm"
                variant="secondary"
                disabled={historyOffset === 0}
                onClick={() =>
                  setHistoryOffset(Math.max(0, historyOffset - 200))
                }
              >
                Newer
              </Button>{" "}
              <Button
                size="sm"
                variant="secondary"
                disabled={!state || historyOffset + 200 >= state.historyTotal}
                onClick={() => setHistoryOffset(historyOffset + 200)}
              >
                Older
              </Button>{" "}
              {state?.historyTotal ?? 0} records
            </div>
            <Button
              size="sm"
              variant="secondary"
              className="mb-2"
              disabled={busy}
              onClick={() => void action({ action: "recover" })}
            >
              Recover interrupted operations
            </Button>
            <Table responsive size="sm">
              <thead>
                <tr>
                  <th>File / source fingerprints</th>
                  <th>Result</th>
                  <th>Space saved</th>
                  <th>Restore / Unrestore</th>
                </tr>
              </thead>
              <tbody>
                {state?.history.map((r) => {
                  const before = r.before.image ?? r.before.video;
                  const after = r.after.image ?? r.after.video;
                  return (
                    <tr key={r.id}>
                      <td>
                        <div className="text-break">
                          {before?.id ? (
                            <a href={`/image/file/${before.id}/open`}>
                              {before.basename}
                            </a>
                          ) : (
                            before?.basename
                          )}
                        </div>
                        <small>{new Date(r.createdAt).toLocaleString()}</small>
                        <details>
                          <summary>Fingerprints</summary>
                          {before?.fingerprints.map((f) => (
                            <div className="text-break" key={f.Type}>
                              <small>
                                {f.Type}: {String(f.Fingerprint)}
                              </small>
                            </div>
                          ))}
                        </details>
                      </td>
                      <td>
                        {r.status}
                        <small className="d-block">
                          {r.backend} · {r.result.encoder}{" "}
                          {r.result.seconds
                            ? `· ${r.result.seconds.toFixed(1)}s`
                            : ""}
                        </small>
                        {r.error && (
                          <small className="text-warning">{r.error}</small>
                        )}
                      </td>
                      <td>
                        {before && after ? (
                          <>
                            {bytes(before.size - after.size)}
                            <small className="d-block">
                              {bytes(before.size)} → {bytes(after.size)}
                            </small>
                          </>
                        ) : (
                          "—"
                        )}
                      </td>
                      <td>
                        {r.status === "complete" && r.cached ? (
                          <Button
                            size="sm"
                            variant="secondary"
                            disabled={busy}
                            onClick={() =>
                              void action({ action: "restore", recordID: r.id })
                            }
                          >
                            Restore
                          </Button>
                        ) : r.status === "complete" ? (
                          "Original evicted"
                        ) : r.status === "restored" ? (
                          <Button
                            size="sm"
                            variant="secondary"
                            disabled={busy}
                            title="Reapply the cached converted version"
                            onClick={() =>
                              void action({ action: "restore", recordID: r.id })
                            }
                          >
                            Unrestore
                          </Button>
                        ) : r.status === "prepared" ||
                          r.status === "committed" ||
                          r.status === "restoring" ? (
                          "Recovery pending"
                        ) : (
                          "Source retained"
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </Table>
          </Tab>
        </Tabs>
      </Modal.Body>
      <Modal.Footer>
        <span className="mr-auto text-muted">
          {state?.job && (
            <>
              Job #{state.job.jobID}:{" "}
              <JobStatusBadge
                status={state.job.status}
                hasErrors={
                  !!state.job.error ||
                  state.job.items.some((item) => item.error)
                }
              />{" "}
            </>
          )}
          Jobs continue when this window is closed.
        </span>
        <Button variant="secondary" onClick={onHide}>
          Close
        </Button>
      </Modal.Footer>
    </Modal>
  );
};
