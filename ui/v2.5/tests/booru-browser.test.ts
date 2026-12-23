import assert from "node:assert/strict";
import { test } from "node:test";
import {
  browserSearchURL,
  hiddenRun,
  mediaListWindow,
  mergeBooruRounds,
  applyTagTypes,
  untypedTags,
  readBooruResponse,
  readBrowserSearch,
  remoteURL,
  motionPreviewURL,
} from "../src/components/BooruBrowser/browser.ts";

test("Browser filters round-trip with native expressions and independent paging", () => {
  const value = {
    sources: ["gelbooru"],
    query: "cat -blue_hair",
    pages: { gelbooru: 3 },
    sort: "popular" as const,
    rating: "safe" as const,
    media: "videos" as const,
    pageSize: 40,
  };
  assert.deepEqual(readBrowserSearch(browserSearchURL(value)), value);
  assert.ok(readBrowserSearch("?sort=unsupported").error);
  assert.ok(readBrowserSearch("?rating=unsupported").error);
});

test("Page size rejects unsafe provider requests and survives refresh", () => {
  for (const limit of ["0", "251", "-1", "1.5", "1e2", "NaN", ""])
    assert.ok(readBrowserSearch(`?limit=${limit}`).error);
  assert.equal(
    readBrowserSearch("?source=danbooru&limit=250&p.danbooru=2").pageSize,
    250
  );
});

test("Animated previews require an opaque key, a supported format and bounded size", () => {
  const post = {
    id: "1",
    sourceID: "danbooru",
    postURL: "https://example.org/1",
    tags: [],
    mediaKey: "a".repeat(48),
    downloadAvailable: true,
    format: "webm",
    bytes: 24 * 1048576,
  };
  assert.match(motionPreviewURL(post) ?? "", /kind=motion/);
  assert.ok(motionPreviewURL({ ...post, format: "gif" }));
  assert.equal(motionPreviewURL({ ...post, bytes: post.bytes + 1 }), undefined);
  assert.equal(motionPreviewURL({ ...post, format: "mkv" }), undefined);
  assert.equal(motionPreviewURL({ ...post, mediaKey: "forged" }), undefined);
  assert.equal(
    motionPreviewURL({ ...post, downloadAvailable: false }),
    undefined
  );
});

test("Search chips preserve quoted expressions, exclusions and comma tags", async () => {
  const { queryTerms, removeQueryTerm } = await import(
    "../src/components/BooruBrowser/completion.ts"
  );
  const query = 'cat source:"two words" -blue_hair';
  const terms = queryTerms(query);
  assert.deepEqual(
    terms.map((t) => t.name),
    ["cat", 'source:"two words"', "-blue_hair"]
  );
  assert.equal(removeQueryTerm(query, terms[1]), "cat  -blue_hair");
  const comma = "artist:a, blue hair, safe";
  assert.equal(
    removeQueryTerm(comma, queryTerms(comma, true)[1], true),
    "artist:a,  safe"
  );
});

test("Loaded-page media filters leave unknown formats distinct", async () => {
  const { postMediaKind } = await import(
    "../src/components/BooruBrowser/browser.ts"
  );
  const post = {
    id: "1",
    sourceID: "danbooru",
    postURL: "https://example.org/1",
    tags: [],
  };
  assert.equal(postMediaKind({ ...post, format: "webm" }), "videos");
  assert.equal(postMediaKind({ ...post, format: "jxl" }), "images");
  assert.equal(postMediaKind(post), "unknown");
});

test("Legacy multi-source URLs select the first source and discard other preview identities", () => {
  const state = readBrowserSearch(
    "?source=gelbooru&source=custom&q=cat&p.gelbooru=2&inspect=custom:42"
  );
  assert.deepEqual(state.sources, ["gelbooru"]);
  assert.deepEqual(state.pages, { gelbooru: 2 });
  assert.equal(state.inspect, undefined);
  assert.equal(readBrowserSearch("?rating=sensitive").rating, "sensitive");
});

test("Booru URL validation rejects invalid/broad states without changing query semantics", () => {
  assert.equal(readBrowserSearch("").query, "");
  assert.deepEqual(readBrowserSearch("").sources, ["danbooru"]);
  for (const search of [
    "?source=../local",
    "?p.danbooru=-1",
    "?p.danbooru=751",
    "?p.danbooru=1.5",
    "?q=%00",
    `?q=${"猫".repeat(342)}`,
    "?" + Array.from({ length: 9 }, (_, i) => `source=s${i}`).join("&"),
  ]) {
    assert.ok(readBrowserSearch(search).error, search);
  }
  const deduplicated = readBrowserSearch(
    "?source=gelbooru&source=gelbooru&q=cat&inspect=other:123"
  );
  assert.deepEqual(deduplicated.sources, ["gelbooru"]);
  assert.equal(deduplicated.inspect, undefined);
});

test("Remote links cannot run scripts or include account credentials", () => {
  for (const value of [
    undefined,
    "javascript:alert(1)",
    "data:image/svg+xml,x",
    "/local",
    "http://board.example.org/x",
    "https://owner:secret@board.example.org/x",
  ]) {
    assert.equal(remoteURL(value), undefined);
  }
  assert.equal(
    remoteURL("https://board.example.org/posts/1"),
    "https://board.example.org/posts/1"
  );
});

test("Search failures show JSON messages and retry hints, never provider HTML", async () => {
  await assert.rejects(
    readBooruResponse(
      new Response(JSON.stringify({ error: "Rate limited", retryAfter: 60 }), {
        status: 429,
      })
    ),
    /Rate limited.*60 seconds/
  );
  await assert.rejects(
    readBooruResponse(
      new Response("<html>private-provider-page</html>", { status: 502 })
    ),
    (error: Error) =>
      !error.message.includes("private-provider-page") &&
      error.message.includes("HTTP 502")
  );
  assert.deepEqual(await readBooruResponse(new Response('{"posts":[]}')), {
    posts: [],
  });
});

test("Ignored-post filters round-trip without changing the provider query or pages", () => {
  const active = readBrowserSearch(
    "?source=danbooru&q=literal+-tag&p.danbooru=3&ignored=1"
  );
  assert.equal(active.showIgnored, true);
  assert.equal(readBrowserSearch(browserSearchURL(active)).showIgnored, true);
  const hidden = readBrowserSearch(
    browserSearchURL({ ...active, showIgnored: undefined })
  );
  assert.equal(hidden.showIgnored, undefined);
  assert.equal(hidden.query, active.query);
  assert.equal(hidden.pages.danbooru, 3);
  assert.match(
    readBrowserSearch("?ignored=oops").error ?? "",
    /Invalid ignored-post filter/
  );
});

test("Autocomplete replaces only the caret token and preserves exclusions and Philomena commas", async () => {
  const { completionToken, applyCompletion } = await import(
    "../src/components/BooruBrowser/completion.ts"
  );
  for (const [query, caret, comma, name, expected] of [
    ["cat -blu dog", 8, false, "blue_hair", "cat -blue_hair dog"],
    ["~blu fox", 4, false, "blue_eyes", "~blue_eyes fox"],
    [
      "artist_a, blue h, rating:safe",
      16,
      true,
      "blue hair",
      "artist_a, blue hair, rating:safe",
    ],
  ] as const) {
    assert.equal(
      applyCompletion(query, completionToken(query, caret, comma), name),
      expected
    );
  }
  // Completing inside a metatag would replace all of it.
  assert.equal(completionToken("cat rating:safe", 8).metatag, true);
  assert.equal(completionToken("cat rating:safe", 3).metatag, false);
  assert.equal(completionToken("blue h, rating:safe", 12, true).metatag, false);
});

test("Query rewrites ignore stale storage and catch up after a failed write", async () => {
  const { readQueryRewrite, saveQueryRewrite } = await import(
    "../src/components/BooruBrowser/browser.ts"
  );
  let stored: string | null = JSON.stringify({
    "site\nearlier": "from_before_reload",
  });
  let full = false;
  const previous = Object.getOwnPropertyDescriptor(
    globalThis,
    "sessionStorage"
  );
  Object.defineProperty(globalThis, "sessionStorage", {
    configurable: true,
    value: {
      getItem: () => stored,
      setItem: (_: string, value: string) => {
        if (full) throw new Error("full");
        stored = value;
      },
    },
  });
  try {
    saveQueryRewrite("site", "old query", "old_query");
    full = true;
    saveQueryRewrite("site", "old query", undefined);
    assert.equal(
      readQueryRewrite("site", "earlier")?.to,
      "from_before_reload",
      "a failed write hid an unrelated stored rewrite"
    );
    // Later searches; storage still has the cleared entry.
    for (let i = 0; i < 60; i++)
      saveQueryRewrite("site", `q ${i}`, i > 50 ? `q_${i}` : undefined);
    assert.equal(readQueryRewrite("site", "old query"), undefined);
    full = false;
    saveQueryRewrite("site", "new query", "new_query");
    assert.ok(stored);
    const saved = JSON.parse(stored) as Record<string, string>;
    assert.equal(saved["site\nq 59"], "q_59");
    assert.equal(readQueryRewrite("site", "old query"), undefined);
    assert.equal(saved["site\nnew query"], "new_query");
  } finally {
    if (previous) Object.defineProperty(globalThis, "sessionStorage", previous);
    else Reflect.deleteProperty(globalThis, "sessionStorage");
  }
});

test("Browser memory keeps a submitted page and unfinished draft separately", async () => {
  const { readBrowserMemory, saveBrowserMemory } = await import(
    "../src/components/BooruBrowser/browser.ts"
  );
  let stored: string | null = null;
  const previous = Object.getOwnPropertyDescriptor(globalThis, "localStorage");
  Object.defineProperty(globalThis, "localStorage", {
    configurable: true,
    value: {
      getItem: () => stored,
      setItem: (_key: string, value: string) => {
        stored = value;
      },
    },
  });
  try {
    const state = {
      search: "?source=gelbooru&q=landscape&p.gelbooru=3",
      query: "unfinished -blue",
      sources: ["gelbooru", "danbooru"],
      settings: false,
      tagSource: "gelbooru",
      scroll: 612,
    };
    saveBrowserMemory(state);
    assert.deepEqual(readBrowserMemory(), state);
    stored =
      '{"search":"?source=../bad","query":"a","sources":[],"settings":false,"tagSource":"","scroll":0}';
    assert.equal(readBrowserMemory(), undefined);
  } finally {
    if (previous) Object.defineProperty(globalThis, "localStorage", previous);
    else Reflect.deleteProperty(globalThis, "localStorage");
  }
});

test("Favorites and opaque gallery identities survive URLs without stale result signatures", async () => {
  const value = {
    sources: ["pawchive"],
    query: "",
    pages: { pawchive: 2 },
    favorites: true,
    inspect: { source: "pawchive", id: "a" + "b".repeat(32) },
  };
  assert.deepEqual(readBrowserSearch(browserSearchURL(value)), value);
  const { browserResultSignature } = await import(
    "../src/components/BooruBrowser/browser.ts"
  );
  assert.notEqual(
    browserResultSignature("", 1, undefined, undefined, undefined, 24, true),
    browserResultSignature("", 1)
  );
});

test("Preview tag actions preserve native query syntax and rating identities", async () => {
  const { normalizedRating, supportsSensitiveRating } = await import(
    "../src/components/BooruBrowser/presentation.ts"
  );
  const { appendSearchTag } = await import(
    "../src/components/BooruBrowser/completion.ts"
  );
  assert.equal(appendSearchTag("cat", "blue_hair", false), "cat blue_hair");
  assert.equal(
    appendSearchTag("cat blue_hair", "blue_hair", false),
    "cat blue_hair"
  );
  assert.equal(appendSearchTag("*", "artist_a", false), "artist_a");
  assert.equal(
    appendSearchTag("safe, blue hair", "green eyes", true),
    "safe, blue hair, green eyes"
  );
  assert.equal(
    normalizedRating("s", {
      engine: "danbooru",
      url: "https://danbooru.donmai.us",
    }),
    "sensitive"
  );
  assert.equal(
    normalizedRating("s", { engine: "e621", url: "https://e621.net" }),
    "safe"
  );
  assert.equal(
    normalizedRating("sensitive", {
      engine: "gelbooru",
      url: "https://gelbooru.com",
    }),
    "sensitive"
  );
  assert.equal(
    normalizedRating("s", { engine: "gelbooru", url: "https://gelbooru.com" }),
    "sensitive"
  );
  assert.equal(
    normalizedRating("s", { engine: "gelbooru", url: "https://rule34.xxx" }),
    "safe"
  );
  assert.equal(
    supportsSensitiveRating({
      engine: "gelbooru",
      url: "https://rule34.xxx",
    } as Parameters<typeof supportsSensitiveRating>[0]),
    false
  );
});

test("Pawchive linked files remain visible even when the hosted post has no original", async () => {
  const { inspectionMedia, sharedLinkCount } = await import(
    "../src/components/BooruBrowser/browser.ts"
  );
  const link = {
    id: "p" + "a".repeat(32),
    sourceID: "shared-links",
    postURL: "https://pawchive.pw/patreon/user/42/post/31",
    tags: [],
    downloadAvailable: true,
    title: "MEGA linked file",
  };
  const root = {
    id: "a" + "b".repeat(32),
    sourceID: "pawchive",
    postURL: link.postURL,
    tags: [],
    attachments: [link],
    linkedFolderCount: 1,
  };
  assert.deepEqual(inspectionMedia(root), [link]);
  assert.equal(sharedLinkCount(root), 2);
  assert.deepEqual(inspectionMedia({ ...root, format: "jpg" }), [
    { ...root, format: "jpg" },
    link,
  ]);
});

test("Pawchive shared folders appear as linked assets, not invisible counters", async () => {
  const { inspectionMedia, sharedLinkCount } = await import(
    "../src/components/BooruBrowser/browser.ts"
  );
  const folder = {
    id: "p" + "e".repeat(32),
    sourceID: "shared-links",
    postURL: "https://pawchive.pw/patreon/user/3295915/post/174460964",
    tags: [],
    mediaKey: "a".repeat(48),
    format: "folder",
    downloadAvailable: false,
    title: "MEGA linked folder",
  };
  const parent = {
    id: "a" + "f".repeat(32),
    sourceID: "pawchive",
    postURL: folder.postURL,
    tags: [],
    attachments: [folder],
    linkedFolderCount: 0,
  };
  assert.equal(sharedLinkCount(parent), 1);
  assert.deepEqual(inspectionMedia(parent), [folder]);
});

test("Long media lists show first, previous, open, next and last", () => {
  const rows = (count: number, open: number) =>
    mediaListWindow(count, open)
      .map((shown, index) => (shown ? index : -1))
      .filter((index) => index >= 0);
  assert.deepEqual(rows(12, 0), [0, 1, 11]);
  assert.deepEqual(rows(12, 6), [0, 5, 6, 7, 11]);
  assert.deepEqual(rows(12, 11), [0, 10, 11]);
  assert.deepEqual(rows(12, 10), [0, 9, 10, 11]);
  // A single hidden row is shown rather than hidden behind "…".
  assert.deepEqual(rows(4, 0), [0, 1, 2, 3]);
  assert.deepEqual(rows(12, 3), [0, 1, 2, 3, 4, 11]);
  assert.deepEqual(rows(2, 1), [0, 1]);
  assert.equal(hiddenRun(mediaListWindow(12, 0), 2), 9);
  assert.equal(hiddenRun(mediaListWindow(12, 6), 1), 4);
});

test("Rounds of an unfinished page add up without repeating a post", () => {
  const round = (ids: string[], extra = {}) => ({
    sourceID: "danbooru",
    posts: ids.map((id) => ({ id })) as never,
    page: 5,
    limit: 250,
    hasMore: true,
    fetchedAt: "2026-12-23T00:00:00Z",
    ...extra,
  });
  const first = round(["1", "2"], {
    blacklistedCount: 3,
    rewrittenQuery: "blue_hair",
    scan: { page: 33, eligible: 1002, asked: 32 },
  });
  assert.equal(mergeBooruRounds(undefined, first), first);
  const merged = mergeBooruRounds(
    first,
    round(["2", "3"], { blacklistedCount: 1, hasMore: false })
  );
  assert.deepEqual(
    merged.posts.map((post) => post.id),
    ["1", "2", "3"]
  );
  assert.equal(merged.blacklistedCount, 4);
  assert.equal(merged.rewrittenQuery, "blue_hair");
  assert.equal(merged.scan, undefined);
  assert.equal(merged.hasMore, false);
});

test("Tag types found later fill in only untyped tags", () => {
  const post = (id: string, ...tags: [string, string][]) =>
    ({
      id,
      tags: tags.map(([name, category]) => ({ name, category })),
    }) as Parameters<typeof untypedTags>[0][number];
  const posts = [
    post("1", ["a", "unknown"], ["b", "general"]),
    post("2", ["a", "unknown"], ["c", "unknown"]),
    post("3", ["b", "general"]),
  ];
  assert.deepEqual(untypedTags(posts), [
    { id: "1", tags: ["a"] },
    { id: "2", tags: ["c"] },
  ]);
  assert.deepEqual(untypedTags(posts, new Set(["a"])), [
    { id: "2", tags: ["c"] },
  ]);
  assert.equal(untypedTags(posts, new Set(), 1).length, 1);
  const typed = applyTagTypes(posts, {
    a: { category: "artist", canonicalName: "A" },
    b: { category: "meta" },
  });
  assert.deepEqual(typed[0].tags, [
    { name: "a", category: "artist", canonicalName: "A" },
    { name: "b", category: "general" },
  ]);
  assert.equal(typed[1].tags[1].category, "unknown");
  assert.equal(typed[2], posts[2]);
});
