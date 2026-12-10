import React, { useEffect, useMemo, useState } from "react";
import { useIntl } from "react-intl";
import { Link } from "react-router-dom";
import { BooleanSetting } from "src/components/Settings/Inputs";
import {
  availableBulkTaggingSources,
  type BulkTaggingConfig,
  type BulkTaggingJobResponse,
  type BulkTaggingSources,
  bulkTaggingRequest,
  defaultBulkTaggingCategories,
  defaultBulkTaggingSources,
  generateTaggingImageIDs,
  type PublicBooruSource,
  usableLookupSiteCount,
} from "./bulkTaggingPolicy";
import { usePixaiEnabled } from "./experimentalTagging";

interface ModelStatus {
  installed: boolean;
}

type TaggingState =
  | { kind: "checking" }
  | { kind: "error"; message: string }
  | { kind: "ready"; config: BulkTaggingConfig; sources: BulkTaggingSources };

async function getJSON<T>(path: string, signal: AbortSignal): Promise<T> {
  const response = await fetch(path, { signal });
  if (!response.ok) {
    throw new Error((await response.text()) || response.statusText);
  }
  return (await response.json()) as T;
}

// A model counts only when its worker answers and reports it installed,
// the same check the job makes before it starts.
async function installed(path: string, signal: AbortSignal) {
  try {
    const status = await getJSON<ModelStatus>(
      `image/visual-similarity/${path}`,
      signal
    );
    return status.installed;
  } catch {
    return false;
  }
}

/**
 * Image Tagging as a Generate option: one switch, off each time Generate
 * opens, that tags the selection in one job with the saved tagging settings.
 * MD5 sites and models are checked only when the settings use them.
 */
export function useGenerateImageTagging(imageIds: string[] | undefined) {
  const pixaiEnabled = usePixaiEnabled();
  const ids = useMemo(
    () => (imageIds ? generateTaggingImageIDs(imageIds) : undefined),
    [imageIds]
  );
  const [state, setState] = useState<TaggingState>({ kind: "checking" });
  const [checked, setChecked] = useState(false);

  useEffect(() => {
    if (!ids) return;
    const controller = new AbortController();
    const { signal } = controller;
    setState({ kind: "checking" });
    void (async () => {
      try {
        const config = await getJSON<BulkTaggingConfig>(
          "image/visual-similarity/camie/config",
          signal
        );
        const lookup = availableBulkTaggingSources(config).useBooru
          ? getJSON<PublicBooruSource[]>("booru-browser/sources", signal).then(
              (sources) =>
                usableLookupSiteCount(config.booruLookupSources, sources),
              () => 0
            )
          : Promise.resolve(0);
        const models = config.bulkTaggingEnabled
          ? Promise.all([
              pixaiEnabled
                ? installed("pixai/status", signal)
                : Promise.resolve(false),
              installed("camie/status", signal),
              installed("status", signal),
            ])
          : Promise.resolve([false, false, false]);
        const [lookupSites, [pixai, camie, eva02]] = await Promise.all([
          lookup,
          models,
        ]);
        if (signal.aborted) return;
        setState({
          kind: "ready",
          config,
          sources: defaultBulkTaggingSources(
            { ...config, pixaiEnabled },
            { pixai, camie, eva02 },
            lookupSites
          ),
        });
      } catch (error) {
        if (signal.aborted) return;
        setState({
          kind: "error",
          message: error instanceof Error ? error.message : String(error),
        });
      }
    })();
    return () => controller.abort();
  }, [ids, pixaiEnabled]);

  const available =
    state.kind === "ready" && Object.values(state.sources).some(Boolean);

  /** Start the tagging job; resolves to its job ID, or undefined if off. */
  async function start(): Promise<number | undefined> {
    if (!checked || !ids || state.kind !== "ready" || !available) return;
    const response = await fetch("image/visual-similarity/bulk-tag", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(
        bulkTaggingRequest(
          ids,
          { ...state.config, pixaiEnabled },
          defaultBulkTaggingCategories,
          state.sources
        )
      ),
    });
    if (!response.ok) {
      throw new Error((await response.text()) || response.statusText);
    }
    return ((await response.json()) as BulkTaggingJobResponse).jobID;
  }

  return {
    shown: ids !== undefined,
    count: ids?.length ?? 0,
    state,
    available,
    checked: checked && available,
    setChecked,
    start,
  };
}

export const GenerateImageTaggingSetting: React.FC<{
  tagging: ReturnType<typeof useGenerateImageTagging>;
}> = ({ tagging }) => {
  const intl = useIntl();
  const message = (id: string, values?: Record<string, React.ReactNode>) =>
    intl.formatMessage({ id: `media_tagging.${id}` }, values);
  if (!tagging.shown) return null;

  const { state } = tagging;
  const setupLink = (
    <Link
      target="_blank"
      rel="noreferrer"
      to="/settings?tab=processing#visual-similarity"
    >
      {message("setup_link")}
    </Link>
  );
  // Say why no model runs when bulk model tagging is off.
  const modelsOff =
    state.kind === "ready" && !state.config.bulkTaggingEnabled ? (
      <>{message("models_off")} </>
    ) : null;
  let subHeading: React.ReactNode;
  if (state.kind === "checking") {
    subHeading = message("checking");
  } else if (state.kind === "error") {
    subHeading = message("generate_error", { error: state.message });
  } else if (!tagging.available) {
    subHeading = (
      <>
        {message("generate_none")} {modelsOff}
        {setupLink}
      </>
    );
  } else {
    const names: [keyof BulkTaggingSources, string][] = [
      ["useFilename", "generate_source_filename"],
      ["useBooru", "generate_source_booru"],
      ["usePixai", "generate_source_pixai"],
      ["useCamie", "generate_source_camie"],
      ["useEva02", "generate_source_eva02"],
    ];
    const sources = names
      .filter(([key]) => state.sources[key])
      .map(([, id]) => message(id));
    subHeading = (
      <>
        {message("generate_uses", {
          count: tagging.count,
          sources: intl.formatList(sources),
        })}{" "}
        {modelsOff}
        {setupLink}
      </>
    );
  }

  return (
    <BooleanSetting
      id="image-tagging-task"
      headingID="media_tagging.title_image"
      subHeading={subHeading}
      checked={tagging.checked}
      disabled={!tagging.available}
      onChange={(value) => tagging.setChecked(value)}
    />
  );
};
