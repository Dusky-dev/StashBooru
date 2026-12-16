import React, { useCallback, useEffect, useRef, useState } from "react";
import { Alert, Badge, Button, Card, Form } from "react-bootstrap";
import { Link, useHistory } from "react-router-dom";
import { useIntl } from "react-intl";
import { BooruLookupSites } from "./BooruLookupSites";
import {
  defaultDuplicateDetection,
  type DuplicateDetectionSettings,
} from "src/components/Tagging/taggingReviewPolicy";

import { faQuestionCircle } from "@fortawesome/free-solid-svg-icons";
import { useToast } from "src/hooks/Toast";
import { Icon } from "../Shared/Icon";
import { ManualLink } from "../Help/context";
import { FieldHelp, ProcessingSwitch } from "./ProcessingSwitch";
import { Setting } from "./Inputs";

export type ModelSize = "full" | "half";

interface VisualSimilarityStatus {
  installed: boolean;
  modelSize?: ModelSize | "";
  loaded: boolean;
  workerOK: boolean;
  workerError?: string;
  backend: "local" | "remote";
  remoteURL?: string;
  modelPath?: string;
  model: string;
  revision: string;
  dimensions: number;
  indexedImages: number;
  totalImages: number;
}

interface CamieStatus {
  installed: boolean;
  loaded: boolean;
  workerOK: boolean;
  workerError?: string;
  backend: "local" | "remote";
  remoteURL?: string;
  modelExists: boolean;
  metadataExists: boolean;
  modelPath?: string;
  modelSize?: ModelSize | "";
  metadataPath?: string;
  model: string;
  tagCount: number;
}

export interface PixaiStatus {
  installed: boolean;
  loaded: boolean;
  workerOK: boolean;
  workerError?: string;
  backend: "local" | "remote";
  model: string;
  modelPath?: string;
  runtimeExists: boolean;
  modelExists: boolean;
}

interface CamieConfig {
  threshold: number;
  eva02Threshold: number;
  limit: number;
  filenameEnabled: boolean;
  filenameLayout: string;
  bulkTaggingEnabled: boolean;
  booruLookupSources?: string[] | null;
  duplicateDetection?: DuplicateDetectionSettings;
}

interface VisualSimilarityJobResponse {
  jobID: number;
}

export async function readResponse<T>(response: Response): Promise<T> {
  if (!response.ok) {
    throw new Error((await response.text()) || response.statusText);
  }
  return response.json() as Promise<T>;
}

/** Starts a model install/delete job and opens the Task Queue. */
export function useModelJob() {
  const Toast = useToast();
  const history = useHistory();
  const mounted = useRef(true);
  const [submitting, setSubmitting] = useState(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const startJob = useCallback(
    async (endpoint: string) => {
      setSubmitting(true);
      try {
        const response = await fetch(`image/visual-similarity/${endpoint}`, {
          method: "POST",
        });
        await readResponse<VisualSimilarityJobResponse>(response);
        if (mounted.current) history.push("/settings?tab=tasks");
      } catch (error) {
        if (mounted.current) Toast.error(error);
      } finally {
        if (mounted.current) setSubmitting(false);
      }
    },
    [Toast, history]
  );
  return { submitting, startJob };
}

export function workerStatus(
  loading: boolean,
  value?: { backend: "local" | "remote"; workerOK: boolean; installed: boolean }
) {
  if (loading) return <Badge variant="secondary">Checking…</Badge>;
  if (!value) return <Badge variant="secondary">Status unavailable</Badge>;
  return (
    <div className="processing-status">
      <Badge variant={value.backend === "remote" ? "info" : "secondary"}>
        {value.backend === "remote" ? "Remote worker" : "This server"}
      </Badge>
      <Badge variant={value.workerOK ? "success" : "secondary"}>
        {value.workerOK ? "Worker ready" : "Worker unavailable"}
      </Badge>
      <Badge variant={value.installed ? "success" : "secondary"}>
        {value.installed ? "Model ready" : "Model files missing"}
      </Badge>
    </div>
  );
}

/** Measured on 4 CPU cores with 80 Safebooru images (Dec 2026). */
export const modelSizeFacts = {
  eva02: {
    full: "1.26 GB",
    half: "0.65 GB",
    help: "Half-size takes about half the disk space and memory. Tags and Find similar results are practically the same (embeddings match the full-size model, so saved ones stay valid), but each image takes a little longer: 1.62 s instead of 1.38 s on a 4-core CPU.",
  },
  camie: {
    full: "0.79 GB",
    half: "0.39 GB",
    help: "Half-size takes about half the disk space and memory and proposed 99.8% of the same tags in testing, but each image takes longer: 0.53 s instead of 0.41 s on a 4-core CPU.",
  },
} as const;

/**
 * Full-size (default) or half-size (fp16) model. Installing one size removes
 * the other once the new file is in place.
 */
export const ModelSizeChoice: React.FC<{
  id: string;
  model: keyof typeof modelSizeFacts;
  value: ModelSize;
  installed?: ModelSize | "";
  disabled: boolean;
  onChange: (value: ModelSize) => void;
}> = ({ id, model, value, installed, disabled, onChange }) => {
  const facts = modelSizeFacts[model];
  return (
    <Form.Group controlId={id} className="model-size-choice mt-2 mb-0">
      <Form.Label className="mb-1">Model size</Form.Label>
      <Form.Control
        as="select"
        className="input-control"
        value={value}
        disabled={disabled}
        onChange={(event) =>
          onChange(
            (event.currentTarget as HTMLSelectElement).value as ModelSize
          )
        }
      >
        <option value="full">Full-size ({facts.full}, default)</option>
        <option value="half">Half-size ({facts.half})</option>
      </Form.Control>
      <Form.Text className="text-muted">
        {facts.help}
        {installed
          ? ` Installed now: ${installed === "half" ? "half-size" : "full-size"}.`
          : ""}
      </Form.Text>
    </Form.Group>
  );
};

/** Keeps a size picker in step with the installed model until changed. */
function useModelSize(installed?: ModelSize | "") {
  const [size, setSize] = useState<ModelSize>("full");
  useEffect(() => {
    if (installed) setSize(installed);
  }, [installed]);
  return [size, setSize] as const;
}

export const VisualSimilaritySettings: React.FC = () => {
  const Toast = useToast();
  const intl = useIntl();
  const [status, setStatus] = useState<VisualSimilarityStatus>();
  const [statusError, setStatusError] = useState<string>();
  const [camieStatus, setCamieStatus] = useState<CamieStatus>();
  const [camieStatusError, setCamieStatusError] = useState<string>();
  const [camieConfig, setCamieConfig] = useState<CamieConfig>({
    threshold: 0.492,
    eva02Threshold: 0.35,
    limit: 50,
    filenameEnabled: true,
    filenameLayout: "[%artist%](%copyright%).%character%_%md5%.%ext%",
    bulkTaggingEnabled: false,
  });
  const [loading, setLoading] = useState(true);
  const [savingCamie, setSavingCamie] = useState(false);
  const [configLoaded, setConfigLoaded] = useState(false);
  const [configError, setConfigError] = useState("");
  const mounted = useRef(true);
  const refreshController = useRef<AbortController>();

  const refresh = useCallback(async (includeConfig = false) => {
    refreshController.current?.abort();
    const controller = new AbortController();
    refreshController.current = controller;
    setLoading(true);
    const get = <T,>(path: string) =>
      fetch(`image/visual-similarity/${path}`, {
        signal: controller.signal,
      }).then(readResponse<T>);
    const [embedding, camie, config] = await Promise.allSettled([
      get<VisualSimilarityStatus>("status"),
      get<CamieStatus>("camie/status"),
      includeConfig
        ? get<CamieConfig>("camie/config")
        : Promise.resolve(undefined),
    ]);
    if (controller.signal.aborted || !mounted.current) return;
    setStatus(embedding.status === "fulfilled" ? embedding.value : undefined);
    setStatusError(
      embedding.status === "rejected" ? String(embedding.reason) : undefined
    );
    setCamieStatus(camie.status === "fulfilled" ? camie.value : undefined);
    setCamieStatusError(
      camie.status === "rejected" ? String(camie.reason) : undefined
    );
    if (includeConfig) {
      if (config.status === "fulfilled" && config.value) {
        setCamieConfig(config.value);
        setConfigLoaded(true);
        setConfigError("");
      } else if (config.status === "rejected") {
        setConfigError(String(config.reason));
      }
    }
    setLoading(false);
  }, []);

  useEffect(() => {
    mounted.current = true;
    void refresh(true);
    return () => {
      mounted.current = false;
      refreshController.current?.abort();
    };
  }, [refresh]);

  const saveCamieConfig = useCallback(async () => {
    setSavingCamie(true);
    try {
      const response = await fetch("image/visual-similarity/camie/config", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(camieConfig),
      });
      const saved = await readResponse<CamieConfig>(response);
      if (!mounted.current) return;
      setCamieConfig(saved);
      Toast.success("Saved tagging defaults.");
    } catch (error) {
      if (mounted.current) Toast.error(error);
    } finally {
      if (mounted.current) setSavingCamie(false);
    }
  }, [Toast, camieConfig]);

  const { submitting, startJob } = useModelJob();
  const [eva02Size, setEva02Size] = useModelSize(status?.modelSize);
  const [camieSize, setCamieSize] = useModelSize(camieStatus?.modelSize);
  const eva02Switch =
    !!status?.installed && !!status.modelSize && status.modelSize !== eva02Size;

  const indexSummary = status
    ? `${status.indexedImages.toLocaleString()} / ${status.totalImages.toLocaleString()} images indexed`
    : "Index status unavailable";
  const isRemote = status?.backend === "remote";
  const validConfig =
    configLoaded &&
    [camieConfig.threshold, camieConfig.eva02Threshold].every(
      (v) => Number.isFinite(v) && v >= 0.001 && v <= 0.999
    ) &&
    Number.isInteger(camieConfig.limit) &&
    camieConfig.limit >= 1 &&
    camieConfig.limit <= 200;

  return (
    <div className="setting-section" id="visual-similarity">
      <Card>
        <Setting
          heading={
            <Link to="/image-duplicates">
              {intl.formatMessage({
                id: "config.processing.similarity.review_link",
              })}
            </Link>
          }
          subHeadingID="config.processing.similarity.review_help"
        />
        <Setting
          className="flex-column align-items-stretch"
          heading="Related-content index"
        >
          <div className="mt-3 w-100">
            <div className="small mb-2">{indexSummary}</div>
            {workerStatus(loading, status)}
            {(statusError || status?.workerError) && (
              <Alert variant="warning" className="mt-2">
                {statusError || status?.workerError}
              </Alert>
            )}
            {!isRemote && (
              <ModelSizeChoice
                id="eva02-model-size"
                model="eva02"
                value={eva02Size}
                installed={status?.installed ? status.modelSize : ""}
                disabled={loading || submitting}
                onChange={setEva02Size}
              />
            )}
            <div className="settings-actions mt-3">
              {!isRemote && !status?.installed && (
                <Button
                  id="eva02-model-download"
                  variant="secondary"
                  disabled={loading || submitting || !status?.workerOK}
                  onClick={() => void startJob(`download?size=${eva02Size}`)}
                >
                  Download EVA02 model ({modelSizeFacts.eva02[eva02Size]})
                </Button>
              )}
              {!isRemote && eva02Switch && (
                <Button
                  id="eva02-model-switch"
                  variant="secondary"
                  disabled={loading || submitting || !status?.workerOK}
                  onClick={() => void startJob(`download?size=${eva02Size}`)}
                >
                  Switch to {eva02Size === "half" ? "half-size" : "full-size"}{" "}
                  EVA02 model ({modelSizeFacts.eva02[eva02Size]})
                </Button>
              )}
              <Button
                disabled={
                  loading ||
                  submitting ||
                  !status?.installed ||
                  !status.workerOK
                }
                onClick={() => void startJob("index")}
              >
                Generate visual embeddings
              </Button>
              <Button
                variant="secondary"
                disabled={loading || submitting}
                onClick={() => void refresh(!configLoaded)}
              >
                Refresh status
              </Button>
            </div>

            <details className="settings-details mt-3">
              <summary>EVA02 model details</summary>
              <div className="pt-2">
                {status && (
                  <p className="text-break">
                    {status.model} · {status.revision} · {status.dimensions}{" "}
                    dimensions
                  </p>
                )}
                {status?.modelPath && (
                  <p className="text-break">
                    <code>{status.modelPath}</code>
                  </p>
                )}
                {isRemote ? (
                  <p className="mb-0">
                    Install or update the model on the remote worker. Start it
                    with <code>--download-model --model-size half</code> for the
                    half-size model ({modelSizeFacts.eva02.half} instead of{" "}
                    {modelSizeFacts.eva02.full}).
                  </p>
                ) : (
                  <>
                    <p>Model downloads start only when requested.</p>
                    {status?.installed && (
                      <div className="settings-actions">
                        <Button
                          variant="secondary"
                          disabled={loading || submitting || !status.workerOK}
                          onClick={() =>
                            void startJob(
                              `download?size=${status.modelSize || "full"}`
                            )
                          }
                        >
                          Re-download EVA02 model
                        </Button>
                        <Button
                          id="eva02-model-delete"
                          variant="outline-danger"
                          disabled={loading || submitting || !status.workerOK}
                          onClick={() => {
                            if (
                              window.confirm(
                                `Remove the EVA02 model files (about ${status.modelSize === "half" ? modelSizeFacts.eva02.half : modelSizeFacts.eva02.full})? Saved embeddings and Find similar results stay; indexing new Images or tagging with EVA02 needs the model again.`
                              )
                            )
                              void startJob("delete");
                          }}
                        >
                          Delete EVA02 model
                        </Button>
                      </div>
                    )}
                  </>
                )}
              </div>
            </details>
          </div>
        </Setting>
        <Setting
          className="flex-column align-items-stretch"
          heading="Tagging defaults"
          subHeading="Configure tagging thresholds and sources."
        >
          <Form
            className="mt-3 w-100"
            onSubmit={(event) => {
              event.preventDefault();
              if (validConfig && !savingCamie) void saveCamieConfig();
            }}
          >
            {configError && <Alert variant="danger">{configError}</Alert>}
            <fieldset disabled={loading || savingCamie || !configLoaded}>
              <Form.Group controlId="tagging-camie-threshold">
                <Form.Label>Camie / frame threshold</Form.Label>
                <Form.Control
                  className="text-input"
                  type="number"
                  min="0.001"
                  max="0.999"
                  step="any"
                  value={camieConfig.threshold}
                  required
                  onChange={(event) =>
                    setCamieConfig({
                      ...camieConfig,
                      threshold: Number(event.currentTarget.value),
                    })
                  }
                />
              </Form.Group>
              <Form.Group controlId="tagging-eva02-threshold">
                <Form.Label>EVA02 tagging threshold</Form.Label>
                <Form.Control
                  className="text-input"
                  type="number"
                  min="0.001"
                  max="0.999"
                  step="any"
                  value={camieConfig.eva02Threshold}
                  required
                  onChange={(event) =>
                    setCamieConfig({
                      ...camieConfig,
                      eva02Threshold: Number(event.currentTarget.value),
                    })
                  }
                />
              </Form.Group>
              <Form.Group controlId="tagging-category-limit">
                <Form.Label>Per-category limit</Form.Label>
                <Form.Control
                  className="text-input"
                  type="number"
                  min="1"
                  max="200"
                  step="1"
                  value={camieConfig.limit}
                  required
                  onChange={(event) =>
                    setCamieConfig({
                      ...camieConfig,
                      limit: Number(event.currentTarget.value),
                    })
                  }
                />
              </Form.Group>
              <ProcessingSwitch
                id="camie-filename-enabled"
                checked={camieConfig.filenameEnabled}
                onChange={(filenameEnabled) =>
                  setCamieConfig({ ...camieConfig, filenameEnabled })
                }
                label={intl.formatMessage({
                  id: "config.processing.similarity.filename_enabled",
                })}
              />
              <Form.Group controlId="camie-filename-layout">
                <Form.Label>Filename layout</Form.Label>
                <FieldHelp>
                  Supported tokens: <code>%artist%</code>,{" "}
                  <code>%copyright%</code>, <code>%character%</code>,{" "}
                  <code>%md5%</code>, <code>%ext%</code>. Matched filename
                  identities take priority over inferred identities. For more
                  flexible Video filename rules (title, date, rating,
                  Characters, Artists or Tags), use Video Tagging → Advanced
                  filename patterns on a Video.
                </FieldHelp>
                <Form.Control
                  className="text-input"
                  type="text"
                  disabled={!camieConfig.filenameEnabled}
                  value={camieConfig.filenameLayout}
                  onChange={(event) =>
                    setCamieConfig({
                      ...camieConfig,
                      filenameLayout: event.currentTarget.value,
                    })
                  }
                />
              </Form.Group>
              <BooruLookupSites
                value={camieConfig.booruLookupSources}
                onChange={(booruLookupSources) =>
                  setCamieConfig({ ...camieConfig, booruLookupSources })
                }
              />
              <ProcessingSwitch
                id="tagging-bulk-enabled"
                checked={camieConfig.bulkTaggingEnabled ?? false}
                onChange={(bulkTaggingEnabled) =>
                  setCamieConfig({ ...camieConfig, bulkTaggingEnabled })
                }
                label={intl.formatMessage({
                  id: "media_tagging.settings_bulk_models",
                })}
                help={intl.formatMessage({
                  id: "media_tagging.settings_bulk_models_help",
                })}
              />

              {(() => {
                const duplicates =
                  camieConfig.duplicateDetection ?? defaultDuplicateDetection;
                const setDuplicates = (
                  change: Partial<DuplicateDetectionSettings>
                ) =>
                  setCamieConfig({
                    ...camieConfig,
                    duplicateDetection: { ...duplicates, ...change },
                  });
                return (
                  <div className="mb-3" id="duplicate-detection-settings">
                    <ProcessingSwitch
                      id="tagging-duplicates-enabled"
                      checked={duplicates.enabled}
                      onChange={(enabled) => setDuplicates({ enabled })}
                      label={intl.formatMessage({
                        id: "media_tagging.duplicates_enabled",
                      })}
                    />
                    <div className="ml-4">
                      <Form.Check
                        type="checkbox"
                        id="tagging-duplicates-reversed"
                        checked={duplicates.reversedNames}
                        disabled={!duplicates.enabled}
                        onChange={(event) =>
                          setDuplicates({
                            reversedNames: event.currentTarget.checked,
                          })
                        }
                        label={intl.formatMessage({
                          id: "media_tagging.duplicates_reversed",
                        })}
                      />
                      <Form.Check
                        type="checkbox"
                        id="tagging-duplicates-one-person"
                        checked={duplicates.onePerson}
                        disabled={!duplicates.enabled}
                        onChange={(event) =>
                          setDuplicates({
                            onePerson: event.currentTarget.checked,
                          })
                        }
                        label={intl.formatMessage({
                          id: "media_tagging.duplicates_one_person",
                        })}
                      />
                    </div>
                  </div>
                );
              })()}

              <p className="small">
                <Link to="/settings?tab=library#association-inheritance-settings">
                  {intl.formatMessage({
                    id: "config.association_inheritance.shared_defaults",
                  })}
                </Link>
              </p>
              <div className="settings-actions">
                <Button type="submit" disabled={!validConfig || savingCamie}>
                  {savingCamie ? "Saving…" : "Save tagging defaults"}
                </Button>
              </div>
            </fieldset>
          </Form>
        </Setting>
        <TaggerModelRow
          id="camie-model"
          name="Camie Tagger v2"
          status={camieStatus}
          statusBadges={workerStatus(loading, camieStatus)}
          error={camieStatusError || camieStatus?.workerError}
          busy={loading || submitting}
          installLabel={`Install Camie model (${modelSizeFacts.camie[camieSize]})`}
          deleteLabel="Delete Camie model"
          deleteConfirm="Remove Camie model files from the selected worker?"
          onInstall={() => void startJob(`camie/install?size=${camieSize}`)}
          onDelete={() => void startJob("camie/delete")}
          switchLabel={
            camieStatus?.installed &&
            camieStatus.modelSize &&
            camieStatus.modelSize !== camieSize
              ? `Switch to ${camieSize === "half" ? "half-size" : "full-size"} (${modelSizeFacts.camie[camieSize]})`
              : undefined
          }
          onSwitch={() => void startJob(`camie/install?size=${camieSize}`)}
          sizeChoice={
            <ModelSizeChoice
              id="camie-model-size"
              model="camie"
              value={camieSize}
              installed={camieStatus?.installed ? camieStatus.modelSize : ""}
              disabled={loading || submitting}
              onChange={setCamieSize}
            />
          }
        >
          {camieStatus?.modelPath && (
            <p>
              <strong>Model:</strong> <code>{camieStatus.modelPath}</code>
            </p>
          )}
          {camieStatus?.metadataPath && (
            <p>
              <strong>Metadata:</strong> <code>{camieStatus.metadataPath}</code>
            </p>
          )}
          <p className="mb-0">
            The installer fetches{" "}
            <code>
              {camieSize === "half"
                ? "camie-tagger-v2-fp16.onnx"
                : "camie-tagger-v2.onnx"}
            </code>{" "}
            and <code>camie-tagger-v2-metadata.json</code>
            {camieStatus?.backend === "remote"
              ? " on the remote worker"
              : " on this server"}
            ; no download occurs until requested.
            {camieStatus?.tagCount
              ? ` ${camieStatus.tagCount.toLocaleString()} model tags detected.`
              : ""}
          </p>
        </TaggerModelRow>
      </Card>
    </div>
  );
};

/**
 * One compact row per optional tagging model: name, status badges and the
 * single action that applies; paths and setup notes stay in closed details.
 * Its section's Refresh status button refreshes it.
 */
export const TaggerModelRow: React.FC<{
  id: string;
  name: string;
  status?: { installed: boolean; workerOK: boolean };
  statusBadges: React.ReactNode;
  error?: string;
  busy: boolean;
  installLabel: string;
  deleteLabel: string;
  deleteConfirm: string;
  onInstall: () => void;
  onDelete: () => void;
  /** Shown while the installed size differs from the picked one. */
  switchLabel?: string;
  onSwitch?: () => void;
  sizeChoice?: React.ReactNode;
  children: React.ReactNode;
}> = ({
  id,
  name,
  status,
  statusBadges,
  error,
  busy,
  installLabel,
  deleteLabel,
  deleteConfirm,
  onInstall,
  onDelete,
  switchLabel,
  onSwitch,
  sizeChoice,
  children,
}) => {
  const intl = useIntl();
  return (
    <div
      className="setting tagger-model-row flex-column align-items-stretch"
      id={id}
    >
      <div className="tagger-model-summary">
        <h3 className="tagger-model-name">
          {name}{" "}
          <small className="text-muted">
            {intl.formatMessage({ id: "config.processing.optional_model" })}
          </small>{" "}
          <ManualLink tab="Processing">
            <Icon icon={faQuestionCircle} />
            <span className="sr-only">
              {intl.formatMessage(
                { id: "config.processing.model_help" },
                { name }
              )}
            </span>
          </ManualLink>
        </h3>
        {statusBadges}
        {status?.installed && switchLabel && onSwitch && (
          <Button
            variant="secondary"
            size="sm"
            disabled={busy || !status.workerOK}
            onClick={onSwitch}
          >
            {switchLabel}
          </Button>
        )}
        {status?.installed ? (
          <Button
            variant="outline-danger"
            size="sm"
            disabled={busy}
            onClick={() => {
              if (window.confirm(deleteConfirm)) onDelete();
            }}
          >
            {deleteLabel}
          </Button>
        ) : (
          <Button
            variant="secondary"
            size="sm"
            disabled={busy || !status?.workerOK}
            onClick={onInstall}
          >
            {installLabel}
          </Button>
        )}
      </div>
      {sizeChoice}
      {error && (
        <Alert variant="warning" className="mt-2 mb-0">
          {error}
        </Alert>
      )}
      <details className="settings-details mt-2">
        <summary>
          {intl.formatMessage({ id: "config.processing.model_details" })}
        </summary>
        <div className="pt-2 text-break">
          <p className="text-muted">
            {intl.formatMessage({ id: "config.processing.model_target" })}
          </p>
          {children}
        </div>
      </details>
    </div>
  );
};
