import React, { useCallback, useEffect, useRef, useState } from "react";
import { Alert, Button, Form } from "react-bootstrap";
import { useIntl } from "react-intl";

import { useToast } from "src/hooks/Toast";
import { Setting } from "./Inputs";
import { ProcessingSwitch } from "./ProcessingSwitch";
import { SettingSection } from "./SettingSection";
import { ExternalLink } from "src/components/Shared/ExternalLink";

interface InferenceWorkerConfig {
  url: string;
  tokenConfigured: boolean;
  enabled: boolean;
  fallbackLocal: boolean;
}

async function readResponse<T>(response: Response): Promise<T> {
  if (!response.ok) {
    throw new Error((await response.text()) || response.statusText);
  }
  return response.json() as Promise<T>;
}

const m = (id: string) => `config.processing.worker.${id}`;

export const InferenceWorkerSettings: React.FC = () => {
  const intl = useIntl();
  const t = (id: string) => intl.formatMessage({ id: m(id) });
  const Toast = useToast();
  const [remoteURL, setRemoteURL] = useState("");
  const [remoteToken, setRemoteToken] = useState("");
  const [tokenConfigured, setTokenConfigured] = useState(false);
  const [remoteEnabled, setRemoteEnabled] = useState(false);
  const [fallbackLocal, setFallbackLocal] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string>();
  const mounted = useRef(true);
  const refreshController = useRef<AbortController>();

  const refresh = useCallback(async () => {
    refreshController.current?.abort();
    const controller = new AbortController();
    refreshController.current = controller;
    setLoading(true);
    try {
      const response = await fetch("image/visual-similarity/remote-config", {
        signal: controller.signal,
      });
      const config = await readResponse<InferenceWorkerConfig>(response);
      if (controller.signal.aborted || !mounted.current) return;
      setRemoteURL(config.url);
      setTokenConfigured(config.tokenConfigured);
      setRemoteEnabled(config.enabled ?? !!config.url);
      setFallbackLocal(config.fallbackLocal ?? false);
      setError(undefined);
    } catch (e) {
      if (!controller.signal.aborted && mounted.current)
        setError(e instanceof Error ? e.message : String(e));
    } finally {
      if (!controller.signal.aborted && mounted.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    mounted.current = true;
    void refresh();
    return () => {
      mounted.current = false;
      refreshController.current?.abort();
    };
  }, [refresh]);

  const save = useCallback(
    async (clearToken = false) => {
      setSaving(true);
      try {
        const payload: {
          url: string;
          token?: string;
          clearToken?: boolean;
          enabled: boolean;
          fallbackLocal: boolean;
        } = {
          url: remoteURL.trim(),
          enabled: remoteEnabled,
          fallbackLocal,
        };
        if (clearToken) {
          payload.clearToken = true;
        } else if (remoteToken.trim()) {
          payload.token = remoteToken.trim();
        }

        const response = await fetch("image/visual-similarity/remote-config", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload),
        });
        const config = await readResponse<InferenceWorkerConfig>(response);
        if (!mounted.current) return;
        setRemoteURL(config.url);
        setTokenConfigured(config.tokenConfigured);
        setRemoteEnabled(config.enabled ?? !!config.url);
        setFallbackLocal(config.fallbackLocal ?? false);
        setRemoteToken("");
        setError(undefined);
        Toast.success(intl.formatMessage({ id: m("saved") }));
      } catch (e) {
        if (mounted.current) {
          setError(e instanceof Error ? e.message : String(e));
          Toast.error(e);
        }
      } finally {
        if (mounted.current) setSaving(false);
      }
    },
    [Toast, intl, remoteToken, remoteURL, remoteEnabled, fallbackLocal]
  );

  const busy = loading || saving;
  return (
    <SettingSection id="inference-worker">
      <Setting
        heading={t("get_worker")}
        subHeading={
          <>
            <ExternalLink href="https://github.com/Dusky-dev/StashBooru/releases/download/latest_develop/stash-remote-worker.zip">
              {t("download_zip")}
            </ExternalLink>
            {" · "}
            <ExternalLink href="https://github.com/Dusky-dev/StashBooru/releases">
              {t("stable_releases")}
            </ExternalLink>
            {" · "}
            <ExternalLink href="https://github.com/Dusky-dev/StashBooru/blob/develop/scripts/visual_embedding_server.md">
              {t("setup_guide")}
            </ExternalLink>
          </>
        }
      />
      {error && (
        <div className="setting">
          <Alert variant="danger" className="w-100 mb-0">
            {error}
          </Alert>
        </div>
      )}
      <ProcessingSwitch
        id="inference-worker-enabled"
        label={t("enabled")}
        help={t("enabled_desc")}
        checked={remoteEnabled}
        disabled={busy}
        onChange={setRemoteEnabled}
      />
      <ProcessingSwitch
        id="inference-worker-fallback-local"
        label={t("fallback_local")}
        help={t("fallback_local_desc")}
        checked={fallbackLocal}
        disabled={busy}
        onChange={setFallbackLocal}
      />
      <div className="setting flex-column align-items-stretch">
        <Form.Group controlId="inference-worker-url">
          <Form.Label>{t("url")}</Form.Label>
          <Form.Control
            className="text-input"
            type="url"
            value={remoteURL}
            disabled={busy}
            placeholder="http://gpu-pc:8000"
            onChange={(event) => setRemoteURL(event.currentTarget.value)}
          />
        </Form.Group>
        <Form.Group controlId="inference-worker-token">
          <Form.Label>{t("token")}</Form.Label>
          <Form.Control
            className="text-input"
            type="password"
            autoComplete="new-password"
            value={remoteToken}
            disabled={busy}
            placeholder={t(
              tokenConfigured ? "token_saved_placeholder" : "token_placeholder"
            )}
            onChange={(event) => setRemoteToken(event.currentTarget.value)}
          />
          <Form.Text className="text-muted">{t("token_help")}</Form.Text>
        </Form.Group>
        <div className="settings-actions">
          <span className="text-muted small mr-auto">{t("apply_hint")}</span>
          {tokenConfigured ? (
            <Button
              variant="secondary"
              disabled={busy}
              onClick={() => void save(true)}
            >
              {t("clear_token")}
            </Button>
          ) : null}
          <Button
            variant="secondary"
            disabled={busy}
            onClick={() => void refresh()}
          >
            {t("reload")}
          </Button>
          <Button
            variant="primary"
            disabled={busy}
            onClick={() => void save(false)}
          >
            {t(saving ? "saving" : "save")}
          </Button>
        </div>
      </div>
    </SettingSection>
  );
};
