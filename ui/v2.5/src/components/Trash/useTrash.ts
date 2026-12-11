import { useCallback, useEffect, useState } from "react";

export interface TrashSettingsValue {
  enabled: boolean;
  retentionDays: number;
  maxSizeGiB: number;
}

export interface TrashItem {
  id: string;
  kind: string;
  mediaId: number;
  title: string;
  deletedAt: string;
  state: string;
  size: number;
  paths: string[];
  fileKept: boolean;
  preview: boolean;
  fullSize: boolean;
  restoring: boolean;
  error?: string;
}

export interface TrashOutcome {
  imageId?: number;
  sceneId?: number;
  skipped?: string[];
  error?: string;
}

export interface TrashStatus {
  settings: TrashSettingsValue;
  /** The size limit in force, in bytes; -1 is none. */
  limitBytes?: number;
  folder: string;
  usage: number;
  items: TrashItem[];
  restored?: Record<string, TrashOutcome>;
}

const endpoint = "image/trash";

export async function readTrash(response: Response): Promise<TrashStatus> {
  if (!response.ok) {
    throw new Error((await response.text()) || response.statusText);
  }
  const value = (await response.json()) as TrashStatus;
  if (!value || !Array.isArray(value.items) || !value.settings) {
    throw new Error("unexpected trash response");
  }
  return value;
}

export function postTrash(body: object): Promise<TrashStatus> {
  return fetch(endpoint, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  }).then(readTrash);
}

/** An absolute URL for an item's preview, or its file at full size. */
export function trashImageURL(id: string, full = false): string {
  return new URL(
    `image/trash/thumbnail?id=${encodeURIComponent(id)}${full ? "&full=1" : ""}`,
    document.baseURI
  ).href;
}

export function trashItemTitle(item: TrashItem): string {
  return item.title || item.paths[0]?.split(/[\\/]/).pop() || "";
}

export interface TrashSettingsInForce extends TrashSettingsValue {
  limitBytes: number;
}

/** Reads the trash settings only, for the delete dialogs. */
export function useTrashSettings(): TrashSettingsInForce | undefined {
  const [settings, setSettings] = useState<TrashSettingsInForce>();
  useEffect(() => {
    const controller = new AbortController();
    fetch(`${endpoint}?settings=1`, { signal: controller.signal })
      .then(readTrash)
      .then((value) =>
        setSettings({ ...value.settings, limitBytes: value.limitBytes ?? -1 })
      )
      .catch(() => {});
    return () => controller.abort();
  }, []);
  return settings;
}

/**
 * The files of items too large for the trash: they are deleted without a
 * copy. Sizes add up per item, as the server checks them.
 */
export function trashTooLarge(
  trash: TrashSettingsInForce | undefined,
  items: { path: string; size?: number }[][]
): string[] {
  if (!trash?.enabled || trash.limitBytes < 0) return [];
  return items
    .filter(
      (files) =>
        files.reduce((total, file) => total + (file.size ?? 0), 0) >
        trash.limitBytes
    )
    .flatMap((files) => files.map((file) => file.path));
}

/** The trash listing, refreshed while restores run. */
export function useTrash() {
  const [status, setStatus] = useState<TrashStatus>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const refresh = useCallback(async (signal?: AbortSignal) => {
    const value = await readTrash(await fetch(endpoint, { signal }));
    if (signal?.aborted) return;
    setStatus(value);
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    refresh(controller.signal).catch((cause: unknown) => {
      if (!controller.signal.aborted) setError(String(cause));
    });
    return () => controller.abort();
  }, [refresh]);

  const restoring = status?.items.some((item) => item.restoring) ?? false;
  useEffect(() => {
    if (!restoring) return;
    const timer = window.setInterval(() => {
      refresh().catch((cause: unknown) => setError(String(cause)));
    }, 2000);
    return () => window.clearInterval(timer);
  }, [restoring, refresh]);

  /** Posts each request in turn; the last response becomes the status. */
  const act = useCallback(async (...bodies: object[]) => {
    setBusy(true);
    setError("");
    try {
      for (const body of bodies) {
        setStatus(await postTrash(body));
      }
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      setBusy(false);
    }
  }, []);

  return { status, error, busy, act, refresh };
}
