import { useCallback, useEffect, useRef, useState } from "react";
import { Button } from "react-bootstrap";
import { useIntl } from "react-intl";
import { useSettings } from "./context";
import { BooleanSetting } from "./Inputs";
import { SettingsDisclosure } from "./SettingsDisclosure";
import {
  type PixaiStatus,
  readResponse,
  TaggerModelRow,
  useModelJob,
  workerStatus,
} from "./VisualSimilaritySettings";

/**
 * PixAI tagging switch, plus install or delete of the optional model.
 * Checking its status can start the local worker, so nothing is requested
 * until the section is opened. Installing also turns the switch on.
 */
export function SettingsPixai() {
  const intl = useIntl();
  const { submitting, startJob } = useModelJob();
  const { ui, saveUI, loading: settingsLoading } = useSettings();
  const [status, setStatus] = useState<PixaiStatus>();
  const [error, setError] = useState<string>();
  const [loading, setLoading] = useState(false);
  const [checked, setChecked] = useState(false);
  const controller = useRef<AbortController>();
  const anchor = useRef<HTMLDivElement>(null);

  const refresh = useCallback(async () => {
    controller.current?.abort();
    const current = new AbortController();
    controller.current = current;
    setChecked(true);
    setLoading(true);
    try {
      const value = await fetch("image/visual-similarity/pixai/status", {
        signal: current.signal,
      }).then(readResponse<PixaiStatus>);
      if (current.signal.aborted) return;
      setStatus(value);
      setError(undefined);
    } catch (reason) {
      if (current.signal.aborted) return;
      setStatus(undefined);
      setError(String(reason));
    }
    setLoading(false);
  }, []);

  // Check once, the first time the section is open.
  useEffect(() => {
    const details = anchor.current?.closest("details");
    if (!details || checked) return;
    if (details.open) {
      void refresh();
      return;
    }
    const onToggle = () => {
      if (details.open) void refresh();
    };
    details.addEventListener("toggle", onToggle);
    return () => details.removeEventListener("toggle", onToggle);
  }, [checked, refresh]);

  useEffect(() => () => controller.current?.abort(), []);

  return (
    <SettingsDisclosure
      id="experimental-pixai"
      title={intl.formatMessage({ id: "config.pixai_experimental.title" })}
      description={intl.formatMessage({
        id: "config.pixai_experimental.description",
      })}
    >
      <div ref={anchor}>
        <BooleanSetting
          id="experimental-pixai-enabled"
          headingID="config.pixai_experimental.enable"
          subHeadingID="config.pixai_experimental.enable_help"
          checked={ui.pixaiEnabled ?? false}
          disabled={settingsLoading}
          onChange={(value) => saveUI({ pixaiEnabled: value })}
        />
        <TaggerModelRow
          id="pixai-model"
          name="PixAI Tagger v1"
          status={status}
          statusBadges={workerStatus(loading || !checked, status)}
          error={error || status?.workerError}
          busy={loading || !checked || submitting}
          installLabel="Install PixAI Tagger v1 (~600 MB model)"
          deleteLabel="Delete PixAI model and runtime"
          deleteConfirm="Remove PixAI model and isolated inference runtime from the selected worker?"
          onInstall={() => {
            saveUI({ pixaiEnabled: true });
            void startJob("pixai/install");
          }}
          onDelete={() => void startJob("pixai/delete")}
        >
          <p>
            <strong>Model:</strong>{" "}
            <code>{status?.model || "alpindale/PixAI-v1.0-INT8"}</code>
          </p>
          {status?.modelPath && (
            <p>
              <code>{status.modelPath}</code>
            </p>
          )}
          <p className="mb-0">
            {`Model weights: ${status?.modelExists ? "installed" : "missing"}; inference runtime: ${status?.runtimeExists ? "installed" : "missing"}.`}
          </p>
        </TaggerModelRow>
        <div className="settings-actions">
          <Button
            variant="secondary"
            size="sm"
            disabled={loading}
            onClick={() => void refresh()}
          >
            {intl.formatMessage({ id: "config.pixai_experimental.refresh" })}
          </Button>
        </div>
      </div>
    </SettingsDisclosure>
  );
}
