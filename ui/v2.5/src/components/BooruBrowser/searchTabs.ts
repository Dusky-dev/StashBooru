// Persistent Booru browser search tabs. Each tab keeps its own submitted
// search (the URL query string, tagged with ?tab=<id>), unsubmitted draft and
// scroll offset. Display preferences stay global in booru-browser-state-v1.
//
// The tab list is shared by every window through localStorage; each window
// remembers its own active tab in sessionStorage, and every write re-reads and
// merges per tab so two windows don't overwrite each other's tabs.

export interface SearchTab {
  id: string;
  search: string;
  query: string;
  tagSource: string;
  scroll: number;
  used: number;
}

export interface SearchTabStore {
  tabs: SearchTab[];
  active: string;
}

export const MAX_SEARCH_TABS = 20;
export const searchTabsKey = "booru-browser-tabs-v1";
const activeKey = "booru-browser-active-tab";
const validTabID = /^[a-z0-9]{1,12}$/;

export function isSearchTabID(value: unknown): value is string {
  return typeof value === "string" && validTabID.test(value);
}

export function newSearchTabID(taken: Iterable<string> = []): string {
  const used = new Set(taken);
  for (;;) {
    const id = Math.random().toString(36).slice(2, 10) || "tab";
    if (validTabID.test(id) && !used.has(id)) return id;
  }
}

/** The tab id carried by a search URL, if any. */
export function searchTabParam(search: string): string | undefined {
  const value = new URLSearchParams(search).get("tab") ?? undefined;
  return isSearchTabID(value) ? value : undefined;
}

/** Sets or removes the tab id in a search URL, keeping it first. */
export function withSearchTab(search: string, tab?: string): string {
  const params = new URLSearchParams(search);
  params.delete("tab");
  const rest = params.toString();
  if (!tab) return rest ? `?${rest}` : "";
  return `?tab=${tab}${rest ? `&${rest}` : ""}`;
}

/**
 * Compares two searches as the same listing: same source, query and filters.
 * Page, open post and tab id don't matter.
 */
export function searchIdentity(search: string): string {
  const params = new URLSearchParams(search);
  for (const name of [...params.keys()])
    if (name === "tab" || name === "inspect" || name.startsWith("p."))
      params.delete(name);
  if (!params.has("source")) params.set("source", "danbooru");
  params.sort();
  return params.toString();
}

function validTab(value: unknown): value is SearchTab {
  const tab = value as SearchTab;
  return (
    !!tab &&
    typeof tab === "object" &&
    isSearchTabID(tab.id) &&
    typeof tab.search === "string" &&
    tab.search.length <= 4096 &&
    typeof tab.query === "string" &&
    tab.query.length <= 1024 &&
    typeof tab.tagSource === "string" &&
    tab.tagSource.length <= 64 &&
    Number.isFinite(tab.scroll) &&
    Number.isFinite(tab.used)
  );
}

export function parseSearchTabs(
  raw: string | null
): SearchTabStore | undefined {
  if (!raw || raw.length > 131072) return undefined;
  try {
    const value = JSON.parse(raw) as SearchTabStore;
    if (!value || !Array.isArray(value.tabs)) return undefined;
    const seen = new Set<string>();
    const tabs = value.tabs
      .filter((tab) => {
        if (!validTab(tab) || seen.has(tab.id)) return false;
        seen.add(tab.id);
        return true;
      })
      .slice(0, MAX_SEARCH_TABS)
      .map((tab) => ({ ...tab, search: withSearchTab(tab.search, tab.id) }));
    if (tabs.length === 0) return undefined;
    const active = tabs.some((tab) => tab.id === value.active)
      ? value.active
      : tabs[0].id;
    return { tabs, active };
  } catch {
    return undefined;
  }
}

export function readSearchTabs(): SearchTabStore | undefined {
  try {
    return parseSearchTabs(localStorage.getItem(searchTabsKey));
  } catch {
    return undefined;
  }
}

function writeSearchTabs(store: SearchTabStore) {
  try {
    localStorage.setItem(searchTabsKey, JSON.stringify(store));
  } catch {
    /* Tabs still work for this visit when storage is unavailable. */
  }
}

export function readWindowTab(): string | undefined {
  try {
    const value = sessionStorage.getItem(activeKey);
    return isSearchTabID(value) ? value : undefined;
  } catch {
    return undefined;
  }
}

export function saveWindowTab(id: string) {
  try {
    sessionStorage.setItem(activeKey, id);
  } catch {
    /* Ignore unavailable session storage. */
  }
}

/**
 * Applies a change to the freshest stored tabs (another window may have
 * written since this one read them) and saves the result. `fallback` is used
 * when nothing valid is stored yet.
 */
export function updateSearchTabs(
  fallback: SearchTabStore,
  change: (store: SearchTabStore) => SearchTabStore
): SearchTabStore {
  const next = change(readSearchTabs() ?? fallback);
  writeSearchTabs(next);
  return next;
}

/** Adds a tab, evicting the least recently used inactive tab at the cap. */
export function addSearchTab(
  store: SearchTabStore,
  tab: SearchTab,
  activate = true,
  /** The tab this window shows; never evicted for a background tab. */
  shown: string = store.active
): SearchTabStore {
  let tabs = store.tabs.filter((item) => item.id !== tab.id);
  while (tabs.length >= MAX_SEARCH_TABS) {
    const keep = activate ? undefined : shown;
    const oldest = tabs
      .filter((item) => item.id !== keep)
      .reduce((a, b) => (b.used < a.used ? b : a));
    tabs = tabs.filter((item) => item.id !== oldest.id);
  }
  return {
    tabs: [...tabs, tab],
    active: activate ? tab.id : store.active,
  };
}

export function patchSearchTab(
  store: SearchTabStore,
  id: string,
  patch: Partial<Omit<SearchTab, "id">>,
  fallback?: SearchTab
): SearchTabStore {
  if (!store.tabs.some((tab) => tab.id === id))
    return fallback
      ? addSearchTab(store, { ...fallback, ...patch, id }, false)
      : store;
  return {
    ...store,
    tabs: store.tabs.map((tab) => (tab.id === id ? { ...tab, ...patch } : tab)),
  };
}

/** Removes a tab; returns the store and the tab to show next. */
export function closeSearchTab(
  store: SearchTabStore,
  id: string,
  current: string,
  blank: () => SearchTab
): { store: SearchTabStore; next: string } {
  const index = store.tabs.findIndex((tab) => tab.id === id);
  const tabs = store.tabs.filter((tab) => tab.id !== id);
  if (tabs.length === 0) {
    const tab = blank();
    return { store: { tabs: [tab], active: tab.id }, next: tab.id };
  }
  const next =
    id !== current && tabs.some((tab) => tab.id === current)
      ? current
      : tabs[Math.min(Math.max(index, 0), tabs.length - 1)].id;
  return {
    store: {
      tabs,
      active: store.active === id ? next : store.active,
    },
    next,
  };
}

/** A short label: the search (or "Newest posts"), its source and page. */
export interface SearchTabWords {
  favorites: string;
  newest: string;
  blank: string;
}

export function searchTabLabel(
  tab: Pick<SearchTab, "search">,
  sourceName: (id: string) => string,
  words: SearchTabWords = {
    favorites: "Favorites",
    newest: "Newest posts",
    blank: "New search",
  }
): { label: string; title: string } {
  const params = new URLSearchParams(tab.search);
  const source = params.get("source") ?? "danbooru";
  const name = sourceName(source);
  const query = (params.get("q") ?? "").trim();
  const favorites = params.get("favorites") === "1";
  const page = Number(params.get(`p.${source}`) ?? "1");
  const what = favorites
    ? words.favorites
    : query
      ? query.replace(/_/g, " ")
      : params.has("q")
        ? words.newest
        : words.blank;
  const short = what.length > 28 ? `${what.slice(0, 27)}…` : what;
  const pageText = page > 1 ? ` · p${page}` : "";
  return {
    label: `${short}${pageText}`,
    title: `${what} · ${name}${pageText}`,
  };
}
