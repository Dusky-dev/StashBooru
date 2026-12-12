import { Alert } from "react-bootstrap";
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
import { BooleanSetting, SelectSetting } from "./Inputs";
import { SettingsPixai } from "./PixaiModelSettings";
import { MediaUpscalingSettings } from "./MediaUpscalingSettings";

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
// Processing links land on it.
function SettingsUpscaling() {
  const intl = useIntl();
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
      <MediaUpscalingSettings />
    </SettingsDisclosure>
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
