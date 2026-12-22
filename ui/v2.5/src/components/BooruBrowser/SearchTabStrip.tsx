import { useCallback, useEffect, useRef, useState } from "react";
import { Button } from "react-bootstrap";
import { useIntl } from "react-intl";
import { useHistory, useLocation } from "react-router-dom";
import { faPlus, faXmark } from "@fortawesome/free-solid-svg-icons";
import { Icon } from "../Shared/Icon";
import { readBrowserMemory, type BooruSource } from "./browser";
import { SourceIcon } from "./SourceIcon";
import {
  addSearchTab,
  closeSearchTab,
  newSearchTabID,
  patchSearchTab,
  readSearchTabs,
  readWindowTab,
  saveWindowTab,
  type SearchTab,
  type SearchTabStore,
  searchIdentity,
  searchTabLabel,
  searchTabParam,
  searchTabsKey,
  updateSearchTabs,
  withSearchTab,
} from "./searchTabs";

export type SearchTabPatch = Partial<
  Pick<SearchTab, "query" | "tagSource" | "scroll">
>;

function blankTab(id: string, source?: string): SearchTab {
  return {
    id,
    search: withSearchTab(source ? `?source=${source}` : "", id),
    query: "",
    tagSource: "",
    scroll: 0,
    used: Date.now(),
  };
}

// First visit after the update: the single remembered search becomes tab 1.
// With nothing remembered, a link that opened the browser becomes tab 1.
function initialStore(search: string): SearchTabStore {
  const stored = readSearchTabs();
  if (stored) return stored;
  const urlTab = searchTabParam(search);
  // A URL that already names a tab (a bookmark or another device's link)
  // keeps that id, so the tab isn't stored twice.
  const id = urlTab ?? newSearchTabID();
  const memory = readBrowserMemory();
  if ((!memory || urlTab) && hasSearchParams(search))
    return {
      tabs: [
        {
          ...blankTab(id),
          search: withSearchTab(search, id),
          query: new URLSearchParams(search).get("q") ?? "",
        },
      ],
      active: id,
    };
  const tab: SearchTab = memory
    ? {
        id,
        search: withSearchTab(memory.search, id),
        query: memory.query,
        tagSource: memory.tagSource,
        scroll: memory.scroll,
        used: Date.now(),
      }
    : blankTab(id);
  return { tabs: [tab], active: id };
}

function hasSearchParams(search: string) {
  return withSearchTab(search) !== "";
}

/**
 * Keeps the URL's ?tab=<id> and the stored tabs in step. A /booru link with
 * no tab id comes from elsewhere in the app: it opens in a new tab (or the tab
 * already showing that search) instead of replacing the current search.
 */
export function useSearchTabs() {
  const location = useLocation();
  const history = useHistory();
  const [store, setStore] = useState(() => initialStore(location.search));
  const storeRef = useRef(store);
  const update = useCallback(
    (change: (value: SearchTabStore) => SearchTabStore) => {
      const next = updateSearchTabs(storeRef.current, change);
      storeRef.current = next;
      setStore(next);
      return next;
    },
    []
  );
  useEffect(() => {
    const refresh = (event: StorageEvent) => {
      if (event.key !== searchTabsKey) return;
      const next = readSearchTabs();
      if (!next) return;
      storeRef.current = next;
      setStore(next);
      // Another window showing the same tab changed its search: follow it,
      // so a later change here can't overwrite the newer search.
      const here = history.location;
      const shown = next.tabs.find(
        (tab) => tab.id === searchTabParam(here.search)
      );
      if (
        (here.pathname === "/booru" || here.pathname === "/booru/settings") &&
        shown &&
        shown.search !== here.search
      )
        history.replace({
          pathname: here.pathname,
          search: shown.search,
          state: here.state,
        });
    };
    window.addEventListener("storage", refresh);
    return () => window.removeEventListener("storage", refresh);
  }, [history]);

  const urlTab = searchTabParam(location.search);
  const known = !!urlTab && store.tabs.some((tab) => tab.id === urlTab);
  const seenLocation = useRef<string>();
  // biome-ignore lint/correctness/useExhaustiveDependencies: `known` reruns this when another window closes the tab shown here.
  useEffect(() => {
    const { pathname, search, state } = location;
    const now = Date.now();
    const locationID = `${location.key ?? ""}|${search}`;
    const sameLocation = seenLocation.current === locationID;
    seenLocation.current = locationID;
    if (
      urlTab &&
      sameLocation &&
      !storeRef.current.tabs.some((tab) => tab.id === urlTab)
    ) {
      // Another window closed the tab shown here: show one that's left.
      const value = storeRef.current;
      const next =
        value.tabs.find((tab) => tab.id === value.active) ?? value.tabs[0];
      if (next) history.replace({ pathname, search: next.search, state });
      return;
    }
    if (urlTab) {
      // Back/Forward to a closed tab's page brings that tab back.
      const fallback: SearchTab = {
        ...blankTab(urlTab),
        search,
        query: new URLSearchParams(search).get("q") ?? "",
      };
      update((value) => ({
        ...patchSearchTab(value, urlTab, { search, used: now }, fallback),
        active: urlTab,
      }));
      saveWindowTab(urlTab);
      return;
    }
    if (hasSearchParams(search)) {
      const identity = searchIdentity(search);
      let tabbed = "";
      // Look up the freshest store, in case another window just opened it.
      update((value) => {
        const existing = value.tabs.find(
          (tab) => searchIdentity(tab.search) === identity
        );
        const id =
          existing?.id ?? newSearchTabID(value.tabs.map((tab) => tab.id));
        tabbed = withSearchTab(search, id);
        return existing
          ? {
              ...patchSearchTab(value, id, { search: tabbed, used: now }),
              active: id,
            }
          : addSearchTab(value, {
              ...blankTab(id),
              search: tabbed,
              query: new URLSearchParams(search).get("q") ?? "",
            });
      });
      history.replace({ pathname, search: tabbed, state });
      return;
    }
    const value = storeRef.current;
    const id =
      [readWindowTab(), value.active].find((candidate) =>
        value.tabs.some((tab) => tab.id === candidate)
      ) ?? value.tabs[0].id;
    const tab = value.tabs.find((item) => item.id === id);
    if (tab) history.replace({ pathname, search: tab.search, state });
  }, [location, urlTab, known, update, history]);

  const patchTab = useCallback(
    (id: string, patch: SearchTabPatch) =>
      update((value) => patchSearchTab(value, id, patch)),
    [update]
  );
  const switchTab = useCallback(
    (id: string) => {
      const tab = storeRef.current.tabs.find((item) => item.id === id);
      if (!tab || id === searchTabParam(history.location.search)) return;
      history.push({ pathname: "/booru", search: tab.search });
    },
    [history]
  );
  const newTab = useCallback(
    (source?: string) => {
      const id = newSearchTabID(storeRef.current.tabs.map((tab) => tab.id));
      const tab = blankTab(id, source);
      update((value) => addSearchTab(value, tab));
      history.push({ pathname: "/booru", search: tab.search });
    },
    [update, history]
  );
  /** Opens a search in a background tab, unless a tab already shows it. */
  const openTab = useCallback(
    (search: string) => {
      const identity = searchIdentity(search);
      if (
        storeRef.current.tabs.some(
          (tab) => searchIdentity(tab.search) === identity
        )
      )
        return;
      const id = newSearchTabID(storeRef.current.tabs.map((tab) => tab.id));
      const shown = searchTabParam(history.location.search);
      update((value) =>
        // Recheck: another window may have opened it since our last refresh.
        value.tabs.some((tab) => searchIdentity(tab.search) === identity)
          ? value
          : addSearchTab(
              value,
              {
                ...blankTab(id),
                search: withSearchTab(search, id),
                query: new URLSearchParams(search).get("q") ?? "",
              },
              false,
              shown ?? value.active
            )
      );
    },
    [update, history]
  );
  const closeTab = useCallback(
    (id: string) => {
      const current = searchTabParam(history.location.search) ?? "";
      const currentTab = storeRef.current.tabs.find(
        (tab) => tab.id === current
      );
      const source =
        new URLSearchParams(currentTab?.search ?? "").get("source") ??
        undefined;
      let blank: SearchTab | undefined;
      let next = "";
      const value = update((stored) => {
        const result = closeSearchTab(stored, id, current, () => {
          blank = blankTab(newSearchTabID([id]), source);
          return blank;
        });
        next = result.next;
        return result.store;
      });
      if (next !== current) {
        const tab = blank ?? value.tabs.find((item) => item.id === next);
        if (tab) history.push({ pathname: "/booru", search: tab.search });
      }
    },
    [update, history]
  );

  const tab = known ? store.tabs.find((item) => item.id === urlTab) : undefined;
  return { store, tab, patchTab, switchTab, newTab, openTab, closeTab };
}

export function SearchTabStrip({
  tabs,
  active,
  sources,
  onSwitch,
  onNew,
  onClose,
}: {
  tabs: SearchTab[];
  active: string;
  sources: BooruSource[];
  onSwitch: (id: string) => void;
  onNew: () => void;
  onClose: (id: string) => void;
}) {
  const intl = useIntl();
  const text = (id: string, defaultMessage: string, values = {}) =>
    intl.formatMessage(
      { id: `booru_browser.search_tabs.${id}`, defaultMessage },
      values
    );
  const words = {
    favorites: text("favorites", "Favorites"),
    newest: text("newest", "Newest posts"),
    blank: text("blank", "New search"),
  };
  const sourceName = (id: string) =>
    sources.find((source) => source.id === id)?.name ?? id;
  return (
    <nav
      className="booru-search-tabs"
      aria-label={text("label", "Search tabs")}
    >
      <ul>
        {tabs.map((tab) => {
          const { label, title } = searchTabLabel(tab, sourceName, words);
          const source = sources.find(
            (item) =>
              item.id ===
              (new URLSearchParams(tab.search).get("source") ?? "danbooru")
          );
          const current = tab.id === active;
          return (
            <li
              key={tab.id}
              className={`booru-search-tab${current ? " active" : ""}`}
            >
              <button
                type="button"
                className="booru-search-tab-open"
                title={title}
                aria-current={current ? "page" : undefined}
                onClick={() => onSwitch(tab.id)}
                onAuxClick={(event) => {
                  if (event.button !== 1) return;
                  event.preventDefault();
                  onClose(tab.id);
                }}
                onMouseDown={(event) => {
                  // Stop middle-click autoscroll so it can close the tab.
                  if (event.button === 1) event.preventDefault();
                }}
              >
                {source && <SourceIcon source={source} />}
                <span className="booru-search-tab-label">{label}</span>
              </button>
              <button
                type="button"
                className="booru-search-tab-close"
                aria-label={text("close", "Close tab {title}", { title })}
                title={text("close_short", "Close tab")}
                onClick={() => onClose(tab.id)}
              >
                <Icon icon={faXmark} />
              </button>
            </li>
          );
        })}
      </ul>
      <Button
        variant="secondary"
        size="sm"
        className="booru-search-tab-new"
        aria-label={text("new", "New search tab")}
        title={text("new", "New search tab")}
        onClick={onNew}
      >
        <Icon icon={faPlus} />
      </Button>
    </nav>
  );
}
