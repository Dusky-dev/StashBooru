import { useEffect, useState } from "react";
import { Alert, Button } from "react-bootstrap";
import { useIntl } from "react-intl";
import { Link, useLocation } from "react-router-dom";
import { SettingsDisclosure } from "./SettingsDisclosure";
import { settingsSearch } from "./settingsNavigation";
import { ImageStorageEstimateTask } from "./Tasks/ImageStorageEstimateTask";
import { ImageStorageBackupPreflightTask } from "./Tasks/ImageStorageBackupPreflightTask";
import { ImageStorageCandidateTask } from "./Tasks/ImageStorageCandidateTask";
import { ImageStorageRecoveryTask } from "./Tasks/ImageStorageRecoveryTask";
import { ImageStorageMissingOriginalTask } from "./Tasks/ImageStorageMissingOriginalTask";
import { ImageStorageRestorePlanTask } from "./Tasks/ImageStorageRestorePlanTask";
import { ImageStorageShadowTask } from "./Tasks/ImageStorageShadowTask";
import { ImageStorageConsumerAuditTask } from "./Tasks/ImageStorageConsumerAuditTask";
import { VideoOverlapTask } from "./Tasks/VideoOverlapTask";
import { SettingsThumbnailCompression } from "./SettingsThumbnailCompression";
import { useSettings } from "./context";
import { BooleanSetting, SelectSetting, Setting } from "./Inputs";
import { SettingsPixai } from "./PixaiModelSettings";
import { MediaUpscalingSettings } from "./MediaUpscalingSettings";
import { MediaUpscalingDialog } from "../Shared/MediaUpscalingDialog";

// Following is not finished: off by default, and its automatic checks stop
// while off. Follows and the check schedule are kept.
function SettingsFollowing() {
  const intl = useIntl();
  const { ui, saveUI, loading } = useSettings();
  return (
    <SettingsDisclosure
      id="experimental-following"
      title={intl.formatMessage({ id: "following_action.experimental.title" })}
      description={intl.formatMessage({
        id: "following_action.experimental.description",
      })}
    >
      <BooleanSetting
        id="experimental-following-enabled"
        headingID="following_action.experimental.enable"
        subHeadingID="following_action.experimental.enable_help"
        checked={ui.followingEnabled ?? false}
        disabled={loading}
        onChange={(value) => saveUI({ followingEnabled: value })}
      />
    </SettingsDisclosure>
  );
}

// The Nitter engine in Booru source settings: off by default; the switch
// only shows or hides the engine option, saved Nitter sources keep working.
function SettingsNitter() {
  const intl = useIntl();
  const { ui, saveUI, loading } = useSettings();
  return (
    <SettingsDisclosure
      id="experimental-nitter"
      title={intl.formatMessage({
        id: "booru_browser.nitter_experimental.title",
      })}
      description={intl.formatMessage({
        id: "booru_browser.nitter_experimental.description",
      })}
    >
      <BooleanSetting
        id="experimental-nitter-enabled"
        headingID="booru_browser.nitter_experimental.enable"
        subHeadingID="booru_browser.nitter_experimental.enable_help"
        checked={ui.nitterSourceEnabled ?? false}
        disabled={loading}
        onChange={(value) => saveUI({ nitterSourceEnabled: value })}
      />
    </SettingsDisclosure>
  );
}

// The X login cookies engine in Booru source settings: off by default, with
// the account risk spelled out; saved sources keep working while off.
function SettingsXCookies() {
  const intl = useIntl();
  const { ui, saveUI, loading } = useSettings();
  return (
    <SettingsDisclosure
      id="experimental-xweb"
      title={intl.formatMessage({
        id: "booru_browser.xweb_experimental.title",
      })}
      description={intl.formatMessage({
        id: "booru_browser.xweb_experimental.description",
      })}
    >
      <BooleanSetting
        id="experimental-xweb-enabled"
        headingID="booru_browser.xweb_experimental.enable"
        subHeadingID="booru_browser.xweb_experimental.enable_help"
        checked={ui.xCookiesEnabled ?? false}
        disabled={loading}
        onChange={(value) => saveUI({ xCookiesEnabled: value })}
      />
    </SettingsDisclosure>
  );
}

// The Stacking tab on the Duplicates page: off by default; it only groups
// Images into stacks and never deletes or merges.
function SettingsStacking() {
  const intl = useIntl();
  const { ui, saveUI, loading } = useSettings();
  return (
    <SettingsDisclosure
      id="experimental-stacking"
      title={intl.formatMessage({ id: "stacking_review.experimental.title" })}
      description={intl.formatMessage({
        id: "stacking_review.experimental.description",
      })}
    >
      <BooleanSetting
        id="experimental-stacking-enabled"
        headingID="stacking_review.experimental.enable"
        subHeadingID="stacking_review.experimental.enable_help"
        checked={ui.stackingEnabled ?? false}
        disabled={loading}
        onChange={(value) => saveUI({ stackingEnabled: value })}
      />
    </SettingsDisclosure>
  );
}

// Mask restoration in Image operations: off by default; the switch only
// shows or hides the menu item.
function SettingsMaskRestoration() {
  const intl = useIntl();
  const { ui, saveUI, loading } = useSettings();
  return (
    <SettingsDisclosure
      id="experimental-mask-restoration"
      title={intl.formatMessage({
        id: "config.mask_restoration_experimental.title",
      })}
      description={intl.formatMessage({
        id: "config.mask_restoration_experimental.description",
      })}
    >
      <BooleanSetting
        id="experimental-mask-restoration-enabled"
        headingID="config.mask_restoration_experimental.enable"
        subHeadingID="config.mask_restoration_experimental.enable_help"
        checked={ui.maskRestorationEnabled ?? false}
        disabled={loading}
        onChange={(value) => saveUI({ maskRestorationEnabled: value })}
      />
    </SettingsDisclosure>
  );
}

// More like this in Image details: off by default; never indexes or
// downloads a model, it only reads existing embeddings.
function SettingsMoreLikeThis() {
  const intl = useIntl();
  const { ui, saveUI } = useSettings();
  const value = ui.moreLikeThis;
  const mode = value === "button" || value === "auto" ? value : "off";
  return (
    <SettingsDisclosure
      id="experimental-more-like-this"
      title={intl.formatMessage({
        id: "image_details.more_like_this.setting.title",
      })}
      description={intl.formatMessage({
        id: "image_details.more_like_this.setting.description",
      })}
    >
      <SelectSetting
        id="experimental-more-like-this-mode"
        headingID="image_details.more_like_this.setting.mode"
        subHeadingID="image_details.more_like_this.setting.mode_help"
        value={mode}
        onChange={(v) =>
          saveUI({ moreLikeThis: v as "off" | "button" | "auto" })
        }
      >
        {(["off", "button", "auto"] as const).map((option) => (
          <option key={option} value={option}>
            {intl.formatMessage({
              id: `image_details.more_like_this.setting.${option}`,
            })}
          </option>
        ))}
      </SelectSetting>
    </SettingsDisclosure>
  );
}

// Image upscaling (waifu2x, SeedVR2): moved here from Processing; old
// Processing links land on it. The switch hides every upscale action and the
// worker paths (their saved values are kept). Restoring originals of earlier
// replacement upscales stays here whatever the switch says.
function SettingsUpscaling() {
  const intl = useIntl();
  const { ui, saveUI, loading } = useSettings();
  const enabled = ui.upscalingEnabled === true;
  return (
    <SettingsDisclosure
      id="experimental-upscaling"
      remember
      compactHelp
      title={intl.formatMessage({ id: "config.processing.groups.upscaling" })}
      description={intl.formatMessage({
        id: "config.processing.groups.upscaling_help",
      })}
    >
      <span id="processing-group-upscaling" />
      <BooleanSetting
        id="experimental-upscaling-enabled"
        headingID="config.upscaling_experimental.enable"
        subHeadingID="config.upscaling_experimental.enable_help"
        checked={enabled}
        disabled={loading}
        onChange={(value) => saveUI({ upscalingEnabled: value })}
      />
      <UpscalingRestoreRow />
      {/* Old #media-upscaling links still land here while it is off. */}
      {enabled ? <MediaUpscalingSettings /> : <span id="media-upscaling" />}
    </SettingsDisclosure>
  );
}

// Shown only when replacement upscales left original backups behind.
function UpscalingRestoreRow() {
  const intl = useIntl();
  const [count, setCount] = useState(0);
  const [open, setOpen] = useState(false);
  // Re-counted each time the restore dialog closes.
  const [refresh, setRefresh] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    fetch("image/upscale-restore?offset=0", { signal: controller.signal })
      .then((response) => (response.ok ? response.json() : undefined))
      .then((value?: { historyTotal?: number }) => {
        if (!controller.signal.aborted) setCount(value?.historyTotal ?? 0);
      })
      .catch(() => undefined);
    void refresh;
    return () => controller.abort();
  }, [refresh]);
  if (count === 0 && !open) return null;
  return (
    <>
      <Setting
        id="experimental-upscaling-restore"
        heading={intl.formatMessage(
          { id: "config.upscaling_experimental.restore" },
          { count }
        )}
        subHeadingID="config.upscaling_experimental.restore_help"
      >
        <Button variant="secondary" onClick={() => setOpen(true)}>
          {intl.formatMessage({
            id: "config.upscaling_experimental.restore_action",
          })}
        </Button>
      </Setting>
      {open && (
        <MediaUpscalingDialog
          selectedIds={[]}
          restoreOnly
          onHide={() => {
            setOpen(false);
            setRefresh((value) => value + 1);
          }}
        />
      )}
    </>
  );
}

export function SettingsExperimentalPanel() {
  const location = useLocation();
  const tasksLink = (hash: string) => ({
    pathname: location.pathname,
    search: settingsSearch(location.search, "tasks"),
    hash,
  });

  return (
    <div id="experimental-settings" className="tasks-panel-tasks">
      <h1>Experimental</h1>
      <p className="text-muted">
        New and early-stage features live here until they are ready for normal
        Settings. Enable experimental features individually; opening this page
        does not start a job or activate any feature.
      </p>
      <SettingsFollowing />
      <SettingsMoreLikeThis />
      <SettingsNitter />
      <SettingsXCookies />
      <SettingsStacking />
      <SettingsPixai />
      <SettingsMaskRestoration />
      <SettingsUpscaling />
      <SettingsDisclosure
        id="experimental-video-overlap"
        title="Video overlap / containment"
        description="Explore possible Video duplicates, partial overlaps and clips within compilations. Indexing and matches require review before taking action."
      >
        <span id="tasks-media" />
        <VideoOverlapTask />
      </SettingsDisclosure>
      <SettingsThumbnailCompression />
      <section id="experimental-image-storage">
        <h2>P12/P13 image storage experiments</h2>
        <Alert variant="warning">
          <strong>
            P12/P13 storage is not ready to replace original images.
          </strong>{" "}
          Estimates are hypothetical, candidate packs consume extra space, and
          recovery/shadow tests do not permit deleting originals. Preserve your
          original files and independent, verified backups.
        </Alert>
        <p>
          Before creating candidates, make and verify an{" "}
          <Link to={tasksLink("#media-backup-task")}>
            original-media backup
          </Link>
          . Follow running experiments in the{" "}
          <Link to={tasksLink("#job-queue")}>Task Queue</Link>.
        </p>
        <SettingsDisclosure
          id="experimental-storage-assess"
          title="Estimate and verify"
          description="Compare potential space savings and inspect backup, restore and media-readiness reports without changing originals."
        >
          <ImageStorageEstimateTask />
          <hr />
          <ImageStorageBackupPreflightTask />
          <hr />
          <ImageStorageRestorePlanTask />
          <hr />
          <ImageStorageConsumerAuditTask />
        </SettingsDisclosure>
        <SettingsDisclosure
          id="experimental-storage-candidates"
          title="Candidate packs and shadow reads"
          description="Create additional experimental P12/P13 candidates and test isolated native reads; original files remain authoritative."
        >
          <ImageStorageCandidateTask />
          <hr />
          <ImageStorageShadowTask />
        </SettingsDisclosure>
        <SettingsDisclosure
          id="experimental-storage-recovery"
          title="Recovery rehearsals"
          description="Reconstruct and verify separate copies, including a missing-original simulation; do not replace the live library."
        >
          <ImageStorageRecoveryTask />
          <hr />
          <ImageStorageMissingOriginalTask />
        </SettingsDisclosure>
      </section>
    </div>
  );
}
