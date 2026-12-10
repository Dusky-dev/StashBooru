/**
 * An opt-in bulk job is only valid for an explicit, image-only multi-selection.
 * Keep typed Image/Video IDs separate (particularly on the All page).
 */
export interface BulkReviewItem {
  kind: string;
  id: string;
}

export interface BulkTaggingConfig {
  bulkTaggingEnabled: boolean;
  filenameEnabled: boolean;
  threshold: number;
  eva02Threshold: number;
  limit: number;
  /** null or absent: the default sites; []: MD5 lookup is off. */
  booruLookupSources?: string[] | null;
}

export interface BulkTaggingJobResponse {
  jobID: number;
}

export interface BulkTaggingCategories {
  applyCharacters: boolean;
  applyArtist: boolean;
  applyCopyright: boolean;
  applyTags: boolean;
}

export interface BulkTaggingSources {
  useFilename: boolean;
  useBooru: boolean;
  usePixai: boolean;
  useCamie: boolean;
  useEva02: boolean;
}

/** PixAI has no saved threshold; bulk uses Image Tagging's default. */
export const bulkPixaiThreshold = 0.35;

type SourceConfig = Pick<
  BulkTaggingConfig,
  "bulkTaggingEnabled" | "filenameEnabled" | "booruLookupSources"
> & {
  /** Experimental PixAI switch (UI setting); off unless true. */
  pixaiEnabled?: boolean;
};

// Local filename metadata and MD5 lookup need only the job confirmation;
// PixAI, Camie and EVA02 stay behind the bulk model-tagging opt-in; PixAI
// also needs its Experimental switch.
export function availableBulkTaggingSources(
  config: SourceConfig
): BulkTaggingSources {
  const lookupSites = config.booruLookupSources;
  return {
    useFilename: config.filenameEnabled,
    useBooru: lookupSites == null || lookupSites.length > 0,
    usePixai: config.bulkTaggingEnabled && config.pixaiEnabled === true,
    useCamie: config.bulkTaggingEnabled,
    useEva02: config.bulkTaggingEnabled,
  };
}

/**
 * Only local filename metadata starts checked. MD5 lookup asks other sites
 * and the models are slow, so each is an explicit choice.
 */
export function initialBulkTaggingSources(
  config: SourceConfig
): BulkTaggingSources {
  return {
    useFilename: config.filenameEnabled,
    useBooru: false,
    usePixai: false,
    useCamie: false,
    useEva02: false,
  };
}

/** Which inference models answer as installed on their worker. */
export interface InstalledBulkTaggers {
  pixai: boolean;
  camie: boolean;
  eva02: boolean;
}

/**
 * Generate's Image tagging switch runs every source the saved tagging
 * settings turn on. A model runs only when bulk model tagging is on and its
 * worker reports it installed, so a missing model never fails the job.
 */
export function defaultBulkTaggingSources(
  config: SourceConfig,
  installed: InstalledBulkTaggers
): BulkTaggingSources {
  const available = availableBulkTaggingSources(config);
  return {
    useFilename: available.useFilename,
    useBooru: available.useBooru,
    usePixai: available.usePixai && installed.pixai,
    useCamie: available.useCamie && installed.camie,
    useEva02: available.useEva02 && installed.eva02,
  };
}

/** Generate tags any explicit Image selection, including a single Image. */
export function generateTaggingImageIDs(
  ids: readonly string[]
): number[] | undefined {
  if (!ids.length || ids.some((id) => !/^[1-9]\d*$/.test(id))) {
    return undefined;
  }
  const parsed = ids.map(Number);
  return parsed.every(Number.isSafeInteger) ? parsed : undefined;
}

/** Keep only the sources the settings allow, so a stale choice is never sent. */
export function allowedBulkTaggingSources(
  sources: BulkTaggingSources,
  config: SourceConfig
): BulkTaggingSources {
  const available = availableBulkTaggingSources(config);
  return {
    useFilename: sources.useFilename && available.useFilename,
    useBooru: sources.useBooru && available.useBooru,
    usePixai: sources.usePixai && available.usePixai,
    useCamie: sources.useCamie && available.useCamie,
    useEva02: sources.useEva02 && available.useEva02,
  };
}

export type TaggingActionKind = "image" | "video" | "mixed";

/** Name the tagging action after the media it will tag. */
export function taggingActionKind(
  items: readonly BulkReviewItem[],
  imageKind: string
): TaggingActionKind {
  const images = items.filter((item) => item.kind === imageKind).length;
  if (images === items.length) return "image";
  if (images === 0) return "video";
  return "mixed";
}

export const defaultBulkTaggingCategories: BulkTaggingCategories = {
  applyCharacters: true,
  applyArtist: true,
  applyCopyright: true,
  applyTags: true,
};

export function bulkSelectedImageIDs(
  selection: readonly BulkReviewItem[],
  imageKind: string
): number[] | undefined {
  if (
    selection.length < 2 ||
    selection.some((item) => item.kind !== imageKind)
  ) {
    return undefined;
  }

  const ids = selection.map((item) => {
    if (!/^[1-9]\d*$/.test(item.id)) return NaN;
    return Number(item.id);
  });
  if (ids.some((id) => !Number.isSafeInteger(id))) return undefined;
  return ids;
}

export function bulkTaggingRequest(
  imageIDs: number[],
  config: BulkTaggingConfig & { pixaiEnabled?: boolean },
  categories: BulkTaggingCategories,
  sources: BulkTaggingSources,
  addPostLinks = true
) {
  const allowed = allowedBulkTaggingSources(sources, config);
  return {
    imageIDs,
    all: false,
    confirmed: true,
    threshold: config.threshold,
    eva02Threshold: config.eva02Threshold,
    pixaiThreshold: bulkPixaiThreshold,
    limit: config.limit,
    ...allowed,
    addPostLinks: allowed.useBooru && addPostLinks,
    ...categories,
    // Keep existing Artist links; never replace them as a bulk default.
    replaceArtist: false,
  };
}
