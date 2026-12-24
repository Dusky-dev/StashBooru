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
