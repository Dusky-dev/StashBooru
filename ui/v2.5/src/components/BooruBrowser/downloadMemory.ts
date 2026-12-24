import type { BooruPost } from "./browser";

/** A file of a post that was downloaded into Stash, from the server's records. */
export interface SavedDownload {
  /** The asset's ID when it was downloaded. */
  id: string;
  filename?: string;
  bytes?: number;
  /** RFC 3339; missing for downloads made before 1.71.3. */
  at?: string;
  kind: "image" | "scene";
  libraryID: string;
  status: "library" | "removed" | "unknown";
}

export const libraryPath = (saved: SavedDownload) =>
  `/${saved.kind === "image" ? "images" : "scenes"}/${saved.libraryID}`;

const archives = ["zip", "cbz", "7z", "rar", "cbr"];

/** Sent on window when a download finishes, so its marks are read again. */
export const downloadedEvent = "booru-downloaded";

function isAsset(saved: SavedDownload, asset: BooruPost) {
  return (
    saved.id === asset.id || (asset.previousIDs?.includes(saved.id) ?? false)
  );
}

/** The saved download of one file of a post. */
export function savedAsset(
  asset: BooruPost,
  downloads: SavedDownload[] | undefined
): SavedDownload | undefined {
  const found = downloads?.filter((saved) => isAsset(saved, asset)) ?? [];
  return found.find((saved) => saved.status === "library") ?? found[0];
}

/**
 * The saved download of one file inside an archive. Its ID was not stable
 * before 1.71.3, so it is recognised by name and size.
 */
export function savedArchiveFile(
  file: { name: string; bytes: number },
  downloads: SavedDownload[] | undefined
): SavedDownload | undefined {
  const name = file.name.split("/").pop();
  const found =
    downloads?.filter(
      (saved) => saved.filename === name && saved.bytes === file.bytes
    ) ?? [];
  return found.find((saved) => saved.status === "library") ?? found[0];
}

export interface DownloadSummary {
  /** Files of the post that were downloaded. */
  saved: number;
  /** Files the post has, or undefined when some cannot be counted. */
  total?: number;
  complete: boolean;
  /** One downloaded file still in the library, to link to. */
  library?: SavedDownload;
  at?: string;
}

/** How much of a post's media was downloaded; undefined when nothing was. */
export function downloadSummary(
  assets: BooruPost[],
  downloads: SavedDownload[] | undefined
): DownloadSummary | undefined {
  if (!downloads?.length) return undefined;
  // Archives, linked folders and preview-only files cannot be counted.
  const files = assets.filter(
    (asset) =>
      ![...archives, "folder"].includes(asset.format?.toLowerCase() ?? "") &&
      (asset.downloadAvailable || savedAsset(asset, downloads))
  );
  const open = files.length < assets.length;
  const saved = files.filter((asset) => savedAsset(asset, downloads));
  const extra = downloads.filter(
    (item) => !assets.some((asset) => isAsset(item, asset))
  ).length;
  // Files no longer listed on the post must not make up for missing ones.
  const count = saved.length + (open ? extra : 0);
  const library = downloads.find((item) => item.status === "library");
  const at = downloads
    .map((item) => item.at ?? "")
    .sort()
    .pop();
  if (count === 0) {
    // Everything saved from this post has since been replaced on the site.
    return {
      saved: downloads.length,
      complete: false,
      library,
      at: at || undefined,
    };
  }
  return {
    saved: count,
    total: open ? undefined : files.length,
    complete: !open && saved.length === files.length,
    library,
    at: at || undefined,
  };
}

/** An Image or Video in the library. */
export interface LocalMedia {
  kind: "image" | "scene";
  id: string;
}

/** What the library knows about a post; ReviewState has it. */
export interface PostLibrary {
  /** The post's ID. */
  id: string;
  downloadedAt?: string;
  downloads?: SavedDownload[];
  matches?: { kind: "image" | "scene"; id: string }[];
}

const localDownload = (saved?: SavedDownload): LocalMedia | undefined =>
  saved?.status === "library"
    ? { kind: saved.kind, id: saved.libraryID }
    : undefined;

/** The library's copy of one file of a post. */
export function localMedia(
  asset: BooruPost,
  library: PostLibrary | undefined
): LocalMedia | undefined {
  const saved = localDownload(savedAsset(asset, library?.downloads));
  if (saved || asset.id !== library?.id) return saved;
  // MD5 matches are for the post's own file.
  const match = library.matches?.[0];
  return match && { kind: match.kind, id: String(match.id) };
}

/** The library's copy of a file inside an archive. */
export const localArchiveFile = (
  file: { name: string; bytes: number },
  downloads: SavedDownload[] | undefined
) => localDownload(savedArchiveFile(file, downloads));

/**
 * Downloads in the library that are none of the post's own files: they came
 * from its archives, and can be shown when the site's file list cannot.
 */
export const localArchiveFiles = (
  assets: BooruPost[],
  downloads: SavedDownload[] | undefined
): SavedDownload[] =>
  downloads?.filter(
    (saved) =>
      saved.status === "library" &&
      !assets.some((asset) => isAsset(saved, asset))
  ) ?? [];

/** Any file of the post that is in the library, such as an archive's page. */
export function anyLocalMedia(
  library: PostLibrary | undefined
): LocalMedia | undefined {
  const match = library?.matches?.[0];
  return (
    localDownload(
      library?.downloads?.find((saved) => saved.status === "library")
    ) ??
    (match && { kind: match.kind, id: String(match.id) })
  );
}

// Without a file or cover the server would answer with a drawing; an error
// lets the site's own preview be shown instead.
export function localThumbnailURL(local?: LocalMedia): string | undefined {
  return (
    local &&
    (local.kind === "image"
      ? `image/${local.id}/thumbnail?placeholder=false`
      : `scene/${local.id}/screenshot?placeholder=false`)
  );
}

/**
 * For when nothing else worked: always a JPEG, since converted files and their
 * thumbnails can be JXL or AVIF, which not every browser shows.
 */
export const localLastResortURL = (local?: LocalMedia): string | undefined =>
  local?.kind === "image"
    ? `image/${local.id}/thumbnail?uploadPreview=jpeg`
    : localThumbnailURL(local);

const isClip = (format?: string) =>
  ["mp4", "webm", "mov"].includes(format?.toLowerCase() ?? "");

/** The full-size picture; a Video's cover. */
export function localPictureURL(
  local?: LocalMedia,
  format?: string
): string | undefined {
  return local?.kind === "image" && !isClip(format)
    ? `image/${local.id}/image`
    : localThumbnailURL(local);
}

/** A Video, or a clip kept as an Image. */
export const localVideoURL = (local?: LocalMedia): string | undefined =>
  local &&
  (local.kind === "scene"
    ? `scene/${local.id}/stream`
    : `image/${local.id}/image`);

export interface MotionSource {
  url: string;
  video: boolean;
}

/** Where an animation can be played from, the library's copy first. */
export function motionSources(
  asset: BooruPost,
  remote?: string,
  local?: LocalMedia
): MotionSource[] {
  const format = asset.format?.toLowerCase() ?? "";
  const animated = ["gif", "apng"].includes(format);
  const sources: MotionSource[] = [];
  const copy = localVideoURL(local);
  if (copy && (local?.kind === "scene" || animated || isClip(format)))
    // A GIF may have been converted to a video clip.
    for (const video of local?.kind === "image" && animated
      ? [false, true]
      : [true])
      sources.push({ url: copy, video });
  if (remote) sources.push({ url: remote, video: !animated });
  return sources;
}

/** Whether a post's card is greyed out, fully or as partly downloaded. */
export function downloadTint(
  media: BooruPost[],
  library: PostLibrary | undefined
): "complete" | "partial" | undefined {
  if (!library) return undefined;
  const summary = downloadSummary(media, library.downloads);
  if (summary?.complete || library.downloadedAt) return "complete";
  if (library.matches?.length)
    return media.length === 1 ? "complete" : "partial";
  return summary && "partial";
}
