export interface BooruSource {
  instance: string;
  id: string;
  name: string;
  engine: string;
  url: string;
  queryHelp: string;
  authentication: string;
  credentialsConfigured: boolean;
  accountFavorites?: boolean;
  categorizedTags: boolean;
}

export interface BooruPost {
  id: string;
  sourceID: string;
  postURL: string;
  previewURL?: string;
  sampleURL?: string;
  directPreviewURL?: string;
  directSampleURL?: string;
  mediaKey?: string;
  downloadAvailable?: boolean;
  width?: number;
  height?: number;
  bytes?: number;
  md5?: string;
  rating?: string;
  format?: string;
  tags: {
    name: string;
    category: string;
    label?: string;
    identityID?: string;
    canonicalName?: string;
  }[];
  attachments?: BooruPost[];
  /** IDs this file had before its site changed how it names files. */
  previousIDs?: string[];
  remoteID?: string;
  title?: string;
  /** Upload time from the site: RFC 3339 UTC, or YYYY-MM-DD for a day. */
  postedAt?: string;
  /** Last change time, sent only when the site gives no upload time. */
  updatedAt?: string;
  favorite?: boolean;
  mediaNotice?: string;
  linkedFolderCount?: number;
  /** Pawchive/Kemono creator's favorite count, when the artist list is loaded. */
  creatorFavorites?: number;
  /** Archive post whose title or text says it is AI-generated. */
  aiDisclosed?: boolean;
}

// Hide a placeholder post when Pawchive has no hosted media but contains
// external linked attachments.
export function inspectionMedia(post: BooruPost): BooruPost[] {
  if (
    !post.downloadAvailable &&
    !post.previewURL &&
    !post.sampleURL &&
    !post.format &&
    (post.attachments?.length ?? 0) > 0
  ) {
    return post.attachments ?? [];
  }
  return [post, ...(post.attachments ?? [])];
}

export function sharedLinkCount(post: BooruPost): number {
  return (
    (post.attachments?.filter((asset) => asset.sourceID === "shared-links")
      .length ?? 0) + (post.linkedFolderCount ?? 0)
  );
}

export interface BooruResult {
  sourceID: string;
  categoryStatus?: "loading" | "ready" | "failed";
  /** Some tags have no type yet; the server can look them up. */
  typesPending?: boolean;
  blacklistedCount?: number;
  searchNotice?: string;
  /** Set when an empty search was retried in the site's tag format. */
  rewrittenQuery?: string;
  posts: BooruPost[];
  page: number;
  limit: number;
  hasMore: boolean;
  total?: number;
  fetchedAt: string;
  /** Set when the filters hid so much that more site pages are needed. */
  scan?: BooruScan;
}

/** Where the server continues filling an unfinished page. */
export interface BooruScan {
  page: number;
  eligible: number;
  /** Requests this round sent to the site; remembered pages are free. */
  asked: number;
}

/** How many site requests one search may use before asking to go on. */
export function booruScanBudget(engine: string): number {
  // X bills or limits each read.
  return ["twitter", "xweb", "nitter"].includes(engine) ? 8 : 64;
}

/** Adds the next round of an unfinished page to what was already found. */
export function mergeBooruRounds(
  prior: BooruResult | undefined,
  next: BooruResult
): BooruResult {
  if (!prior) return next;
  const known = new Set(prior.posts.map((post) => post.id));
  return {
    ...next,
    posts: [
      ...prior.posts,
      ...next.posts.filter((post) => !known.has(post.id)),
    ],
    blacklistedCount:
      (prior.blacklistedCount ?? 0) + (next.blacklistedCount ?? 0) || undefined,
    searchNotice: prior.searchNotice ?? next.searchNotice,
    rewrittenQuery: prior.rewrittenQuery,
    categoryStatus: next.categoryStatus ?? prior.categoryStatus,
    typesPending: prior.typesPending || next.typesPending,
  };
}

export interface BooruTagType {
  category: string;
  canonicalName?: string;
  identityID?: string;
}

/** Untyped tag names by post, each name once, for the type lookup. */
export function untypedTags(
  posts: BooruPost[],
  asked: ReadonlySet<string> = new Set(),
  limit = 1500
) {
  const seen = new Set<string>();
  const out: { id: string; tags: string[] }[] = [];
  for (const post of posts.slice(0, 250)) {
    const tags: string[] = [];
    for (const { name, category } of post.tags) {
      if (
        category !== "unknown" ||
        seen.has(name) ||
        asked.has(name) ||
        seen.size >= limit
      )
        continue;
      seen.add(name);
      tags.push(name);
    }
    if (tags.length) out.push({ id: post.id, tags });
  }
  return out;
}

/** Fills in types found after the posts were shown. */
export function applyTagTypes(
  posts: BooruPost[],
  types: Record<string, BooruTagType>
): BooruPost[] {
  const found = new Map(Object.entries(types));
  return posts.map((post) =>
    post.tags.some((tag) => tag.category === "unknown" && found.has(tag.name))
      ? {
          ...post,
          tags: post.tags.map((tag) =>
            tag.category === "unknown"
              ? { ...tag, ...found.get(tag.name) }
              : tag
          ),
        }
      : post
  );
}

export interface BrowserSearch {
  /** The search tab this URL belongs to (see searchTabs.ts). */
  tab?: string;
  sources: string[];
  query: string;
  pages: Record<string, number>;
  inspect?: { source: string; id: string };
  showIgnored?: boolean;
  pageSize?: number;
  favorites?: boolean;
  sort?:
    | "newest"
    | "popular"
    | "updated"
    | "oldest"
    | "score_asc"
    | "score_desc";
  rating?: "safe" | "sensitive" | "questionable" | "explicit";
  media?: "images" | "videos";
  hideAI?: boolean;
  showBlacklisted?: boolean;
  /** Pawchive/Kemono: hide posts by artists with fewer favorites. */
  minFavorites?: number;
  /** Pawchive/Kemono: show the artist list instead of posts. */
  view?: "artists";
  error?: string;
}

/** Choices for the Pawchive/Kemono slop filter (artist favorites). */
export const MIN_FAVORITES_CHOICES = [10, 50, 100, 250, 500, 1000, 2500];
export const MAX_MIN_FAVORITES = 1000000;

export function isArchiveEngine(engine?: string) {
  return engine === "pawchive" || engine === "kemono";
}

/**
 * The artist-favorites threshold that applies to a source's results: only
 * Pawchive/Kemono searches, never the account's own favorites.
 */
export function effectiveMinFavorites(
  engine: string | undefined,
  search: Pick<BrowserSearch, "minFavorites" | "favorites">
) {
  return isArchiveEngine(engine) && !search.favorites
    ? search.minFavorites
    : undefined;
}

export const MAX_BOORU_PAGE = 750;

const validSource = /^[a-z0-9][a-z0-9_-]{0,63}$/;

export function readBrowserSearch(search: string): BrowserSearch {
  const params = new URLSearchParams(search);
  const requestedSources = [...new Set(params.getAll("source"))];
  const sources = requestedSources.slice(0, 1);
  if (sources.length === 0) sources.push("danbooru");
  const query = params.get("q") ?? "";
  const result: BrowserSearch = { sources, query, pages: {} };
  const tab = params.get("tab");
  // Same rule as isSearchTabID in searchTabs.ts.
  if (tab && /^[a-z0-9]{1,12}$/.test(tab)) result.tab = tab;
  if (
    requestedSources.length > 8 ||
    requestedSources.some((source) => !validSource.test(source)) ||
    new TextEncoder().encode(query).length > 1024 ||
    ["\r", "\n", "\0"].some((control) => query.includes(control))
  ) {
    result.error =
      "Invalid search URL. Choose one source and a search of at most 1024 bytes.";
  }
  for (const source of sources) {
    const raw = params.get(`p.${source}`) ?? "1";
    const page = Number(raw);
    if (
      !/^\d+$/.test(raw) ||
      !Number.isInteger(page) ||
      page < 1 ||
      page > MAX_BOORU_PAGE
    ) {
      result.error = `Invalid page in search URL. Pages must be from 1 to ${MAX_BOORU_PAGE}.`;
    }
    result.pages[source] = page;
  }
  if (params.get("ignored") === "1") result.showIgnored = true;
  else if (params.has("ignored") && params.get("ignored") !== "0")
    result.error = "Invalid ignored-post filter.";
  for (const [key, choices] of Object.entries({
    sort: ["newest", "popular", "updated", "oldest", "score_asc", "score_desc"],
    rating: ["safe", "sensitive", "questionable", "explicit"],
    media: ["images", "videos"],
  })) {
    const value = params.get(key);
    if (value && !choices.includes(value))
      result.error = "Invalid browser filter.";
    else if (value) Object.assign(result, { [key]: value });
  }
  if (params.has("limit")) {
    const limit = params.get("limit") ?? "";
    if (!/^\d+$/.test(limit) || Number(limit) < 1 || Number(limit) > 250)
      result.error = "Page size must be from 1 to 250.";
    else result.pageSize = Number(limit);
  }
  if (params.get("ai") === "hide") result.hideAI = true;
  else if (params.has("ai")) result.error = "Invalid AI-generated filter.";
  if (params.get("blacklist") === "show") result.showBlacklisted = true;
  else if (params.has("blacklist")) result.error = "Invalid blacklist filter.";
  if (params.get("favorites") === "1") result.favorites = true;
  if (params.has("minfav")) {
    const raw = params.get("minfav") ?? "";
    const value = Number(raw);
    if (!/^[1-9]\d*$/.test(raw) || value > MAX_MIN_FAVORITES)
      result.error = "Invalid artist favorites filter.";
    else result.minFavorites = value;
  }
  if (params.get("view") === "artists") result.view = "artists";
  else if (params.has("view")) result.error = "Invalid browser view.";
  const inspect = params.get("inspect")?.split(":");
  if (
    inspect?.length === 2 &&
    sources.includes(inspect[0]) &&
    /^(?:[1-9][0-9]{0,19}|[ap][a-f0-9]{32})$/.test(inspect[1])
  ) {
    result.inspect = { source: inspect[0], id: inspect[1] };
  }
  return result;
}

export function browserSearchURL(value: BrowserSearch): string {
  const params = new URLSearchParams();
  if (value.tab) params.set("tab", value.tab);
  for (const source of value.sources) {
    params.append("source", source);
    if ((value.pages[source] ?? 1) > 1) {
      params.set(`p.${source}`, String(value.pages[source]));
    }
  }
  if (value.favorites) params.set("favorites", "1");
  if (value.pageSize) params.set("limit", String(value.pageSize));
  if (value.showIgnored) params.set("ignored", "1");
  if (value.hideAI) params.set("ai", "hide");
  if (value.showBlacklisted) params.set("blacklist", "show");
  if (value.minFavorites) params.set("minfav", String(value.minFavorites));
  if (value.view) params.set("view", value.view);
  for (const key of ["sort", "rating", "media"] as const)
    if (value[key]) params.set(key, value[key]);
  params.set("q", value.query);
  if (value.inspect) {
    params.set("inspect", `${value.inspect.source}:${value.inspect.id}`);
  }
  return `?${params}`;
}

// Defence in depth for browser-rendered links. The server also validates source
// and CDN hosts; never let malformed API responses create active script URLs.
export function remoteURL(value?: string): string | undefined {
  if (!value) return undefined;
  try {
    const parsed = new URL(value);
    if (parsed.protocol !== "https:" || parsed.username || parsed.password) {
      return undefined;
    }
    return parsed.href;
  } catch {
    return undefined;
  }
}

export async function readBooruResponse<T>(response: Response): Promise<T> {
  if (!response.ok) {
    let error = `Search failed (HTTP ${response.status}).`;
    try {
      const body = (await response.json()) as {
        error?: string;
        retryAfter?: number;
      };
      if (typeof body.error === "string") error = body.error;
      if (body.retryAfter && body.retryAfter > 0) {
        error += ` Retry after ${body.retryAfter} seconds.`;
      }
    } catch {
      // Never display HTML or reflected provider URLs from a failed response.
    }
    throw new Error(error);
  }
  return response.json() as Promise<T>;
}

// Keys are issued only for server-owned provider snapshots. Never proxy a URL supplied by the browser.
export function booruMediaURL(
  post: BooruPost,
  kind: "preview" | "sample"
): string | undefined {
  if (!post.mediaKey || !/^[a-f0-9]{48}$/.test(post.mediaKey)) return undefined;
  if (!(kind === "preview" ? post.previewURL : post.sampleURL))
    return undefined;
  return `booru-browser/media?${new URLSearchParams({ key: post.mediaKey, kind })}`;
}

// Animated originals are fetched only after an explicit Play action, bounded by
// the server's preview route. Unsupported codecs remain remote/download-only.
export function motionPreviewURL(post: BooruPost): string | undefined {
  if (
    !post.mediaKey ||
    !/^[a-f0-9]{48}$/.test(post.mediaKey) ||
    !post.downloadAvailable ||
    (post.bytes ?? 0) > 24 * 1048576 ||
    !["mp4", "webm", "gif", "apng"].includes(post.format?.toLowerCase() ?? "")
  )
    return undefined;
  return `booru-browser/media?${new URLSearchParams({ key: post.mediaKey, kind: "motion" })}`;
}

export interface BrowserMemory {
  search: string;
  query: string;
  sources: string[];
  settings: boolean;
  tagSource: string;
  scroll: number;
  thumbnails?: boolean;
  hidePawchiveWithoutPreview?: boolean;
  autocomplete?: "live" | "database";
  displayMode?: "grid" | "wall";
  zoom?: number;
  sourceOrder?: string[];
  searchOnTagClick?: boolean;
}
const key = "booru-browser-state-v1";
export function readBrowserMemory(): BrowserMemory | undefined {
  try {
    const raw = localStorage.getItem(key);
    if (!raw || raw.length > 16384) return undefined;
    const value = JSON.parse(raw) as BrowserMemory;
    if (
      typeof value.search !== "string" ||
      readBrowserSearch(value.search).error ||
      typeof value.query !== "string" ||
      value.query.length > 1024 ||
      !Array.isArray(value.sources) ||
      value.sources.length > 8 ||
      value.sources.some(
        (s) => typeof s !== "string" || !/^[a-z0-9][a-z0-9_-]{0,63}$/.test(s)
      ) ||
      typeof value.settings !== "boolean" ||
      typeof value.tagSource !== "string" ||
      (value.thumbnails !== undefined &&
        typeof value.thumbnails !== "boolean") ||
      (value.hidePawchiveWithoutPreview !== undefined &&
        typeof value.hidePawchiveWithoutPreview !== "boolean") ||
      (value.autocomplete !== undefined &&
        !["live", "database"].includes(value.autocomplete)) ||
      (value.displayMode !== undefined &&
        !["grid", "wall"].includes(value.displayMode)) ||
      (value.zoom !== undefined &&
        (!Number.isInteger(value.zoom) || value.zoom < 0 || value.zoom > 3)) ||
      (value.searchOnTagClick !== undefined &&
        typeof value.searchOnTagClick !== "boolean") ||
      (value.sourceOrder !== undefined &&
        (!Array.isArray(value.sourceOrder) ||
          value.sourceOrder.length > 128 ||
          value.sourceOrder.some(
            (id) => typeof id !== "string" || !validSource.test(id)
          ) ||
          new Set(value.sourceOrder).size !== value.sourceOrder.length)) ||
      !Number.isFinite(value.scroll)
    )
      return undefined;
    return value;
  } catch {
    return undefined;
  }
}
export function saveBrowserMemory(value: BrowserMemory) {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {
    /* Browsing still works when storage is unavailable. */
  }
}

export interface QueryRewrite {
  from: string;
  to: string;
}

const rewriteKey = "booru-query-rewrites";
const maxRewrites = 50;

// Loaded from sessionStorage once, then the only copy that is read: a failed
// storage write (full or unavailable) can't bring back an old outcome.
let rewriteMemory: Map<string, string> | undefined;

function queryRewrites() {
  rewriteMemory ??= new Map(Object.entries(readQueryRewrites()));
  return rewriteMemory;
}

function readQueryRewrites(): Record<string, string> {
  try {
    const raw = sessionStorage.getItem(rewriteKey);
    if (!raw || raw.length > 131072) return {};
    const value = JSON.parse(raw) as unknown;
    if (!value || typeof value !== "object" || Array.isArray(value)) return {};
    return Object.fromEntries(
      Object.entries(value).filter(
        ([k, v]) =>
          typeof v === "string" && v.length <= 1024 && k.length <= 1200
      )
    ) as Record<string, string>;
  } catch {
    return {};
  }
}

/** The query an empty search on this source was retried with, if any. */
export function readQueryRewrite(
  instance: string,
  query: string
): QueryRewrite | undefined {
  const id = `${instance}\n${query}`;
  const to = queryRewrites().get(id);
  return to ? { from: query, to } : undefined;
}

/** Records the page-1 outcome of query: its rewrite, or none. */
export function saveQueryRewrite(
  instance: string,
  query: string,
  to: string | undefined
) {
  const id = `${instance}\n${query}`;
  const rewrites = queryRewrites();
  const known = rewrites.delete(id);
  if (!to && !known) return;
  if (to) rewrites.set(id, to);
  for (const old of [...rewrites.keys()].slice(
    0,
    Math.max(0, rewrites.size - maxRewrites)
  ))
    rewrites.delete(old);
  try {
    sessionStorage.setItem(
      rewriteKey,
      JSON.stringify(Object.fromEntries(rewrites))
    );
  } catch {
    /* The in-memory copy still serves later pages in this tab. */
  }
}

export function postMediaKind(
  post: BooruPost
): "images" | "videos" | "unknown" {
  const ext = post.format?.toLowerCase();
  if (ext && ["mp4", "webm", "mkv", "mov", "avi", "m4v"].includes(ext))
    return "videos";
  if (
    ext &&
    [
      "jpg",
      "jpeg",
      "png",
      "gif",
      "apng",
      "webp",
      "avif",
      "jxl",
      "bmp",
      "tiff",
    ].includes(ext)
  )
    return "images";
  return "unknown";
}

// Match only explicit provider tags. AI-assisted and AI-generated backgrounds
// are distinct tags and do not assert that the whole post is AI-generated.
export function isAIGeneratedPost(post: BooruPost): boolean {
  if (post.aiDisclosed) return true;
  return post.tags.some(
    (tag) => tag.name.toLowerCase().replace(/[-\s]/g, "_") === "ai_generated"
  );
}

export function browserResultSignature(
  query: string,
  page: number,
  sort?: string,
  rating?: string,
  media?: string,
  pageSize?: number,
  favorites?: boolean,
  hideAI?: boolean,
  showBlacklisted?: boolean,
  minFavorites?: number
) {
  return JSON.stringify([
    query,
    page,
    sort ?? "",
    rating ?? "",
    media ?? "",
    pageSize ?? 24,
    !!favorites,
    !!hideAI,
    !!showBlacklisted,
    minFavorites ?? 0,
  ]);
}

// Review key for a post's own file when it is one media among several. The
// post ID itself means the whole post, so the file needs its own key in the
// format the review store accepts ("p" + 32 hex). Not a security boundary:
// four FNV-1a passes give a stable, collision-unlikely key without
// crypto.subtle, which plain-HTTP pages lack.
export function postFileReviewID(postID: string): string {
  const input = `post-file:${postID}`;
  let out = "p";
  for (const seed of [0x811c9dc5, 0x01000193, 0x9e3779b9, 0x85ebca6b]) {
    let hash = seed >>> 0;
    for (let i = 0; i < input.length; i++) {
      hash ^= input.charCodeAt(i);
      hash = Math.imul(hash, 0x01000193) >>> 0;
    }
    out += hash.toString(16).padStart(8, "0");
  }
  return out;
}

/** Review keys for each media of an inspected post, in display order. */
export function mediaReviewIDs(post: BooruPost, assets: BooruPost[]): string[] {
  // A numeric ID could name another post on the provider, so only the
  // hashed attachment IDs are used as they are.
  return assets.map((asset) =>
    asset.id === post.id
      ? postFileReviewID(post.id)
      : /^\d+$/.test(asset.id)
        ? postFileReviewID(`${post.id}/${asset.id}`)
        : asset.id
  );
}

/**
 * Which media rows the list shows: the first, the one before the open file,
 * the open file, the next and the last. A run of two or more other rows
 * becomes one "…" that shows them all; a single row is shown instead.
 */
export function mediaListWindow(count: number, open: number): boolean[] {
  const keep = new Set(
    [0, open - 1, open, open + 1, count - 1].filter(
      (index) => index >= 0 && index < count
    )
  );
  return Array.from(
    { length: count },
    (_, index) =>
      keep.has(index) || (keep.has(index - 1) && keep.has(index + 1))
  );
}

/** How many rows a "…" starting at this index stands for. */
export function hiddenRun(shown: boolean[], start: number) {
  let end = start;
  while (end < shown.length && !shown[end]) end++;
  return end - start;
}
