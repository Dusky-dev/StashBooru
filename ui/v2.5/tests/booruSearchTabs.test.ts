import assert from "node:assert/strict";
import { test } from "node:test";
import {
  addSearchTab,
  closeSearchTab,
  MAX_SEARCH_TABS,
  parseSearchTabs,
  patchSearchTab,
  type SearchTab,
  searchIdentity,
  searchTabLabel,
  searchTabParam,
  withSearchTab,
} from "../src/components/BooruBrowser/searchTabs.ts";

const tab = (id: string, used = 0, search = ""): SearchTab => ({
  id,
  search: withSearchTab(search, id),
  query: "",
  tagSource: "",
  scroll: 0,
  used,
});

test("Search URLs carry the tab id first and compare without it", () => {
  assert.equal(
    withSearchTab("?source=gelbooru&q=a+b", "abc"),
    "?tab=abc&source=gelbooru&q=a+b"
  );
  assert.equal(withSearchTab("?tab=abc&source=gelbooru"), "?source=gelbooru");
  assert.equal(searchTabParam("?tab=abc&q=x"), "abc");
  assert.equal(searchTabParam("?tab=../x"), undefined);
  // Page, open post and tab don't make a different search.
  assert.equal(
    searchIdentity(
      "?tab=a&source=danbooru&q=cat&p.danbooru=3&inspect=danbooru:1"
    ),
    searchIdentity("?q=cat")
  );
  assert.notEqual(
    searchIdentity("?source=danbooru&q=cat"),
    searchIdentity("?source=danbooru&q=cat&sort=popular")
  );
});

test("Stored tabs are validated and keep their tab id in the URL", () => {
  assert.equal(parseSearchTabs("not json"), undefined);
  assert.equal(parseSearchTabs(JSON.stringify({ tabs: [] })), undefined);
  const parsed = parseSearchTabs(
    JSON.stringify({
      tabs: [
        { ...tab("a"), search: "?source=gelbooru&q=x" },
        tab("a"),
        {
          id: "BAD!",
          search: "",
          query: "",
          tagSource: "",
          scroll: 0,
          used: 0,
        },
        tab("b"),
      ],
      active: "missing",
    })
  );
  assert.deepEqual(
    parsed?.tabs.map((item) => [item.id, item.search]),
    [
      ["a", "?tab=a&source=gelbooru&q=x"],
      ["b", "?tab=b"],
    ]
  );
  assert.equal(parsed?.active, "a");
});

test("Adding past the cap drops the least recently used other tab", () => {
  let store = { tabs: [tab("t0", 100)], active: "t0" };
  for (let i = 1; i < MAX_SEARCH_TABS; i++)
    store = addSearchTab(store, tab(`t${i}`, i), false);
  assert.equal(store.tabs.length, MAX_SEARCH_TABS);
  assert.equal(store.active, "t0");
  // A background tab never evicts the active one, even when it's oldest.
  store = {
    ...store,
    tabs: store.tabs.map((t) => ({ ...t, used: t.id === "t0" ? 0 : t.used })),
  };
  store = addSearchTab(store, tab("new", 999), false);
  assert.equal(store.tabs.length, MAX_SEARCH_TABS);
  assert.ok(store.tabs.some((t) => t.id === "t0"));
  assert.ok(!store.tabs.some((t) => t.id === "t1"));
  assert.equal(store.active, "t0");
});

test("A background tab keeps the tab this window shows", () => {
  let store = { tabs: [tab("t0", 0), tab("t1", 50)], active: "t1" };
  for (let i = 2; i < MAX_SEARCH_TABS; i++)
    store = addSearchTab(store, tab(`t${i}`, 100 + i), false);
  // Another window made t1 active; this window shows t0, the oldest.
  store = addSearchTab(store, tab("bg", 999), false, "t0");
  assert.ok(store.tabs.some((t) => t.id === "t0"));
  assert.ok(!store.tabs.some((t) => t.id === "t1"));
});

test("Patching an unknown tab recreates it only with a fallback", () => {
  const store = { tabs: [tab("a")], active: "a" };
  assert.equal(patchSearchTab(store, "x", { scroll: 5 }), store);
  const restored = patchSearchTab(store, "x", { scroll: 5 }, tab("x"));
  assert.equal(restored.tabs.find((t) => t.id === "x")?.scroll, 5);
  assert.equal(restored.active, "a");
  assert.equal(
    patchSearchTab(store, "a", { query: "draft" }).tabs[0].query,
    "draft"
  );
});

test("Closing tabs picks a neighbour and never leaves none", () => {
  const store = { tabs: [tab("a"), tab("b"), tab("c")], active: "b" };
  const blank = () => tab("z");
  assert.equal(closeSearchTab(store, "b", "b", blank).next, "c");
  assert.equal(closeSearchTab(store, "c", "c", blank).next, "b");
  // Closing another tab keeps the current one.
  const other = closeSearchTab(store, "a", "b", blank);
  assert.equal(other.next, "b");
  assert.deepEqual(
    other.store.tabs.map((t) => t.id),
    ["b", "c"]
  );
  const last = closeSearchTab(
    { tabs: [tab("a")], active: "a" },
    "a",
    "a",
    blank
  );
  assert.deepEqual(
    last.store.tabs.map((t) => t.id),
    ["z"]
  );
  assert.equal(last.next, "z");
});

test("Tab labels name the search, source and page", () => {
  const name = (id: string) => ({ danbooru: "Danbooru" })[id] ?? id;
  assert.deepEqual(
    searchTabLabel(
      { search: "?tab=a&source=danbooru&q=blue_hair&p.danbooru=3" },
      name
    ),
    { label: "blue hair · p3", title: "blue hair · Danbooru · p3" }
  );
  assert.equal(searchTabLabel({ search: "?tab=a" }, name).label, "New search");
  assert.equal(
    searchTabLabel({ search: "?tab=a&source=danbooru&q=" }, name).label,
    "Newest posts"
  );
  assert.equal(
    searchTabLabel({ search: "?tab=a&favorites=1&q=" }, name).label,
    "Favorites"
  );
  assert.ok(
    searchTabLabel({ search: `?q=${"x".repeat(60)}` }, name).label.endsWith("…")
  );
});
