import { useIntl } from "react-intl";
import { ExternalLink } from "../Shared/ExternalLink";
import { ManualLink } from "../Help/context";
import { InferenceWorkerSettings } from "./InferenceWorkerSettings";
import { VisualSimilaritySettings } from "./VisualSimilaritySettings";
import { MediaConversionSettings } from "./MediaConversionSettings";
import { SettingsDisclosure } from "./SettingsDisclosure";
import { useSettings } from "./context";
import { BooleanSetting } from "./Inputs";

// Upscaling moved to Experimental.
const groups = ["worker", "similarity", "conversion"] as const;

export function SettingsProcessingPanel() {
  const intl = useIntl();
  const content = {
    worker: <InferenceWorkerSettings />,
    similarity: <VisualSimilaritySettings />,
    conversion: <ConversionSection />,
  };
  return (
    <div id="processing-settings" className="processing-settings">
      <p className="text-muted">
        {intl.formatMessage({ id: "config.processing.intro" })}
      </p>
      <nav
        className="processing-settings-nav"
        aria-label={intl.formatMessage({ id: "config.processing.links_label" })}
      >
        <ManualLink tab="Processing">
          {intl.formatMessage({ id: "config.processing.help_link" })}
        </ManualLink>
        <ExternalLink
          href={`https://github.com/Dusky-dev/StashBooru/blob/stashbooru-v${import.meta.env.VITE_APP_STASHBOORU_VERSION}/docs/features.md`}
        >
          {intl.formatMessage({ id: "config.processing.feature_guide" })}
        </ExternalLink>
      </nav>
      {groups.map((group) => (
        <SettingsDisclosure
          key={group}
          id={`processing-group-${group}`}
          remember
          compactHelp
          title={intl.formatMessage({
            id: `config.processing.groups.${group}`,
          })}
          description={intl.formatMessage({
            id: `config.processing.groups.${group}_help`,
          })}
        >
          {content[group]}
        </SettingsDisclosure>
      ))}
    </div>
  );
}

// The conversion switch is a regular setting (not Experimental) and on unless
// saved as off. While off, the format rules are hidden but kept; old
// #media-converter links still land on this section.
function ConversionSection() {
  const intl = useIntl();
  const { ui, saveUI, loading } = useSettings();
  const enabled = ui.conversionEnabled !== false;
  return (
    <>
      <BooleanSetting
        id="conversion-enabled"
        headingID="config.conversion_switch.enable"
        subHeadingID="config.conversion_switch.enable_help"
        checked={enabled}
        disabled={loading}
        onChange={(value) => saveUI({ conversionEnabled: value })}
      />
      {enabled ? (
        <MediaConversionSettings />
      ) : (
        <p className="text-muted" id="media-converter">
          {intl.formatMessage({ id: "config.conversion_switch.off" })}
        </p>
      )}
    </>
  );
}
