import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { createServer } from "vite";
import { dragReorder } from "./helpers/dragReorder.mjs";

const engines = await import(process.env.PLAYWRIGHT_MODULE ?? "playwright");
const server = await createServer({
  root: path.resolve(import.meta.dirname, "../.."),
  server: { host: "127.0.0.1", port: 0 },
  plugins: [
    {
      name: "booru-fixture-route",
      configureServer(app) {
        app.middlewares.use((req, _res, next) => {
          if (
            req.url.startsWith("/booru?") ||
            req.url === "/booru" ||
            req.url.startsWith("/booru/settings")
          ) {
            req.url =
              "/tests/browser/fixtures/booru-browser.html" +
              (req.url.includes("?")
                ? req.url.slice(req.url.indexOf("?"))
                : "");
          }
          next();
        });
      },
    },
  ],
});
await server.listen();
const baseURL = `http://127.0.0.1:${server.httpServer.address().port}`;
const browser = await engines.chromium.launch({
  headless: true,
  executablePath: process.env.CHROMIUM_EXECUTABLE,
  args: ["--no-sandbox", "--disable-dev-shm-usage", "--disable-gpu"],
});
const animatedGIF = Buffer.from(
  "R0lGODlhCAAIAIEAAP8AAAAAAAAAAAAAACH/C05FVFNDQVBFMi4wAwEAAAAh+QQAFAAAACwAAAAACAAIAAAIDwABCBxIsKDBgwgTKkwYEAAh+QQBFAABACwAAAAACAAIAIEAAP8AAAAAAAAAAAAIDwABCBxIsKDBgwgTKkwYEAA7",
  "base64"
);
const previewVideo = Buffer.from(
  "GkXfo59ChoEBQveBAULygQRC84EIQoKEd2VibUKHgQJChYECGFOAZwEAAAAAAAJjEU2bdLpNu4tTq4QVSalmU6yBoU27i1OrhBZUrmtTrIHYTbuMU6uEElTDZ1OsggEeTbuMU6uEHFO7a1OsggJN7AEAAAAAAABZAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAVSalmsirXsYMPQkBNgI1MYXZmNjAuMTYuMTAwV0GNTGF2ZjYwLjE2LjEwMESJiECPQAAAAAAAFlSua8GuAQAAAAAAADjXgQFzxYjrxSoRqelINZyBACK1nIN1bmSIgQCGhVZfVlA4g4EBI+ODhAvrwgDgibCBQLqBQJqBAhJUw2f8c3OgY8CAZ8iaRaOHRU5DT0RFUkSHjUxhdmY2MC4xNi4xMDBzc9ZjwItjxYjrxSoRqelINWfIoUWjh0VOQ09ERVJEh5RMYXZjNjAuMzEuMTAyIGxpYnZweGfIoUWjiERVUkFUSU9ORIeTMDA6MDA6MDEuMDAwMDAwMDAwAB9DtnVAqOeBAKPDgQAAgJADAJ0BKkAAQAAARwiFhYiFhIgCAgJ1qgP4AgboQVwx0hMAVVgA/v9NEv/8WFfxYV/FhX/xYV/8/M7txfzmAKOWgQDIANEBAAEQEAAYABhYL/QACI6AAKOWgQGQANEBAAEQEAAYABhYL/QACI6AAKOWgQJYANEBAAEQEAAYABhYL/QACI6AAKOWgQMgANEBAAEQEAAYABhYL/QACI6AABxTu2uRu4+zgQC3iveBAfGCAZ/wgQM=",
  "base64"
);
async function expectEventually(check, label, timeout = 5000) {
  const deadline = Date.now() + timeout;
  while (!check()) {
    if (Date.now() > deadline) throw new Error(`Timed out: ${label}`);
    await new Promise((resolve) => setTimeout(resolve, 25));
  }
}
const sources = ["danbooru", "gelbooru", "philomena", "pawchive", "kemono"].map(
  (id) => ({
    id,
    instance: `fixture-${id}`,
    name: id[0].toUpperCase() + id.slice(1),
    engine: id,
    url: `https://${id}.example.org`,
    queryHelp:
      id === "philomena"
        ? "Native Philomena syntax: commas or AND."
        : "Space-separated tags, native provider syntax.",
    authentication: "Optional API credentials on the server.",
    credentialsConfigured: ["danbooru", "gelbooru"].includes(id),
    accountFavorites: ["danbooru", "gelbooru"].includes(id),
    categorizedTags: id === "danbooru",
  })
);

function result(source, query, page) {
  const id = query === "fast" ? 900 : query === "slow" ? 800 : page * 100 + 1;
  const response = {
    sourceID: source,
    page,
    limit: 24,
    fetchedAt: "2026-10-17T16:00:00Z",
    hasMore: page === 1,
    posts: [
      {
        id: String(id),
        sourceID: source,
        postURL: `https://${source}.example.org/posts/${id}`,
        mediaKey: (query === "broken"
          ? "b"
          : query === "proxy-fail"
            ? "d"
            : "a"
        ).repeat(48),
        directPreviewURL:
          query === "proxy-fail"
            ? "https://cdn.example.org/preview.svg"
            : undefined,
        downloadAvailable: true,
        previewURL: `https://cdn.example.org/${query === "broken" ? "missing.jpg" : "preview.svg"}`,
        sampleURL: `https://cdn.example.org/${query === "broken" ? "missing.jpg" : "preview.svg"}`,
        width: 640,
        height: 480,
        bytes: 4096,
        format: "png",
        rating: "safe",
        md5: "0123456789abcdef0123456789abcdef",
        tags: [
          { name: "artist_a", category: "artist" },
          { name: "series_a", category: "copyright" },
          { name: "<img src=x onerror=alert(1)>", category: "unknown" },
          { name: "long_tag_".repeat(30), category: "meta" },
        ],
      },
    ],
  };
  if (source === "pawchive" && query === "preview-filter-fixture") {
    const first = response.posts[0];
    const broken = {
      ...first,
      id: "703",
      mediaKey: "b".repeat(48),
    };
    response.posts = [
      { ...first, id: "701" },
      {
        ...first,
        id: "702",
        format: "swf",
        mediaKey: "e".repeat(48),
        previewURL: undefined,
        sampleURL: undefined,
      },
      broken,
      {
        ...broken,
        id: "704",
        attachments: [{ ...first, id: "705" }],
      },
    ];
  }
  if (query === "dated")
    response.posts = [
      source === "pawchive"
        ? {
            ...response.posts[0],
            title: "Chapter 12 <b>bold</b>",
            postedAt: "2024-01-05T12:34:56Z",
          }
        : { ...response.posts[0], updatedAt: "2024-01-05T12:34:56Z" },
    ];
  // Full blank listings must be tall enough to exercise saved scroll position.
  if (query === "")
    response.posts = Array.from({ length: 24 }, (_, index) => ({
      ...response.posts[0],
      id: String(id + index),
    }));
  if (query === "blacklist-toggle")
    response.posts = [
      {
        ...response.posts[0],
        tags: [
          ...response.posts[0].tags,
          { name: "hidden_tag", category: "general" },
        ],
      },
      { ...response.posts[0], id: String(id + 1) },
    ];
  if (query === "gallery")
    response.posts = Array.from({ length: 12 }, (_, index) => ({
      ...response.posts[0],
      id: String(id + index),
      mediaKey: String(id + index).padStart(48, "a"),
      format: index % 3 === 0 ? "webm" : index === 1 ? "gif" : "png",
      width: index % 2 ? 480 : 640,
      height: index % 2 ? 640 : 480,
      tags: [
        ...response.posts[0].tags.slice(0, 2),
        { name: "character_a", category: "character" },
        { name: "character_b", category: "character" },
        ...(index === 0
          ? [
              { name: "ai_generated", category: "meta" },
              { name: "untyped_tag", category: "unknown" },
            ]
          : index === 5
            ? [{ name: "ai-generated", category: "meta" }]
            : index === 11
              ? [{ name: "AI Generated", category: "meta" }]
              : index === 1
                ? [{ name: "ai_assisted", category: "meta" }]
                : []),
      ],
    }));
  if (query === "zip-archive")
    Object.assign(response.posts[0], {
      format: "zip",
      previewURL: undefined,
      sampleURL: undefined,
      md5: undefined,
      bytes: 4096,
    });
  if (query === "many-attachments")
    response.posts[0].attachments = Array.from({ length: 11 }, (_, index) => ({
      ...response.posts[0],
      id: `p${(index + 1).toString(16).padStart(32, "a")}`,
      mediaKey: (index + 1).toString(16).padStart(48, "b"),
      format: index === 2 ? "webm" : "png",
      md5: undefined,
      attachments: undefined,
    }));
  if (query === "details")
    Object.assign(response.posts[0], {
      id: "107",
      mediaKey: "7".repeat(48),
      width: 4083,
      height: 4672,
      bytes: 889 * 1024,
      format: "jxl",
      rating: "s",
      tags: [
        { name: "artist_a", category: "artist" },
        { name: "artist_b", category: "artist" },
        { name: "series_a", category: "copyright" },
        { name: "character_a", category: "character" },
        { name: "character_b", category: "character" },
      ],
    });
  if (query === "attachments") {
    response.posts[0].attachments = [
      {
        ...response.posts[0],
        id: "p" + "e".repeat(32),
        mediaKey: "e".repeat(48),
        format: "png",
        md5: undefined,
        attachments: undefined,
      },
    ];
    response.posts.push({
      ...response.posts[0],
      id: "102",
      mediaKey: "f".repeat(48),
      attachments: [
        {
          ...response.posts[0].attachments[0],
          id: "p" + "9".repeat(32),
          mediaKey: "9".repeat(48),
        },
      ],
    });
  }
  return response;
}

try {
  for (const viewport of [
    { width: 1440, height: 1000 },
    { width: 390, height: 844 },
  ]) {
    const page = await browser.newPage({ viewport });
    page.setDefaultNavigationTimeout(60000);
    const errors = [];
    page.on("console", (message) => {
      if (
        /Encountered two children|Maximum update depth|Rendered .* hooks/.test(
          message.text()
        )
      )
        errors.push(message.text());
    });
    const sourceOption = (name) =>
      page
        .locator(".booru-source-selector")
        .getByRole("menuitemradio", { name, exact: true, includeHidden: true });
    async function chooseSource(name) {
      await page.getByRole("button", { name: "Source", exact: true }).click();
      await sourceOption(name).click();
    }
    async function selectVisible() {
      const button = dan.getByRole("button", {
        name: "Select visible",
        exact: true,
      });
      if (!(await button.count()))
        await dan.locator(".card-check").first().check();
      await button.click();
    }
    async function setChecked(input, checked) {
      if ((await input.isChecked()) === checked) return;
      const inputID = await input.getAttribute("id");
      if (inputID?.startsWith("booru-source-") && !(await input.isVisible()))
        await page.getByRole("button", { name: /^Sources \(/ }).click();
      if (
        ["booru-thumbnails", "booru-show-ignored"].includes(inputID) &&
        !(await input.isVisible())
      )
        await page
          .getByRole("button", { name: "Display options", exact: true })
          .click();
      const label = input.locator("xpath=following-sibling::label");
      if (await label.count()) await label.click();
      else await input.setChecked(checked);
      assert.equal(await input.isChecked(), checked);
      if (
        inputID?.startsWith("booru-source-") ||
        ["booru-thumbnails", "booru-show-ignored"].includes(inputID)
      )
        await page.locator(".booru-heading h2").click();
    }
    async function pickFilter(label, value) {
      const choices = {
        "Sort by": {
          "": "Provider default",
          newest: "Recent",
          oldest: "Oldest",
          score_asc: "Score: low to high",
          score_desc: "Score: high to low",
          popular: "Popular",
          updated: "Updated",
        },
        Rating: {
          "": "All ratings",
          safe: "Safe / General",
          sensitive: "Sensitive",
          questionable: "Questionable",
          explicit: "Explicit",
        },
        "Media type": {
          "": "All media",
          images: "Images",
          videos: "Videos",
        },
        Autocomplete: {
          live: "Live, with CSV fallback",
          database: "Installed CSV only",
        },
      };
      await page.getByRole("button", { name: label, exact: true }).click();
      await page
        .getByRole("menuitemradio", {
          name: choices[label][value],
          exact: true,
        })
        .click();
    }
    page.on("pageerror", (error) => errors.push(error.message));
    page.on("console", (entry) => {
      if (
        entry.type() === "error" &&
        /unmounted component|Maximum update depth|unhandled/i.test(entry.text())
      )
        errors.push(entry.text());
    });
    const bookmarks = { favorites: [], searches: [] };
    let scanFailed = false;
    const requests = [];
    const creatorListRequests = [];
    const autocompleteRequests = [];
    const tagTypeRequests = [];
    const reviewWrites = [];
    const lateCompletions = [];
    let denied = true;
    let sourcesDenied = false;
    let blacklistFailure = false;
    const delayed = [];
    let holdBlankReload = false;
    let heldBlankReload;
    let savedSources = sources.map((source) => ({
      ...source,
      mediaHosts: [],
      blacklistTags: [],
      login: "",
      userID: source.id === "gelbooru" ? "42" : "",
      disabled: false,
      preset: true,
      apiKeyConfigured: source.credentialsConfigured,
    }));
    let revision = 1;
    let conflict = false;
    let defaultJXL = false;
    let defaultDirectory = "/library";
    let filenameTemplate = "";
    let tagDatabase = { count: 0, revision: "" };
    let downloadState;
    // Finished downloads the server still knows about.
    const rememberedDownloads = {};
    let archiveExpired = false;
    let motionKind = "webm";
    const motionRequests = [];
    let holdNextPreferences = false;
    let heldPreferences;
    let onHeldEditorPreferences;
    const downloadRequests = [];
    let failNextDownload = false;
    let holdNextDownload = false;
    let delayNextDownload = false;
    let slowReviewWrites = false;
    const writes = [];
    const review = new Map();
    let reviewConflict = false;
    const reviewState = (source, instance, id) =>
      review.get(`${source}:${instance}:${id}`) ?? {
        id,
        version: 0,
        ignoredAt: "",
        downloadedAt: "",
        updatedAt: "",
      };
    const settingsView = () => ({
      revision: String(revision),
      sources: savedSources,
    });
    const publicSources = () =>
      savedSources
        .filter((source) => !source.disabled)
        .map((source) => ({
          ...source,
          credentialsConfigured: source.apiKeyConfigured,
        }));
    // Following: only the shared "mark seen once shown" setting is used here.
    let markSeenOnView = false;
    const seenBatches = [];
    await page.route("**/following/**", async (route) => {
      const request = route.request();
      const endpoint = new URL(request.url()).pathname.split("/").pop();
      if (endpoint === "schedule") {
        const body = request.method() === "POST" ? request.postDataJSON() : {};
        if (body.action === "set-mark-seen")
          markSeenOnView = body.markSeenOnView;
        return route.fulfill({
          json: { intervalHours: 0, unseen: 0, running: false, markSeenOnView },
        });
      }
      if (endpoint === "seen-batch") {
        seenBatches.push(request.postDataJSON());
        return route.fulfill({ json: { changed: 0 } });
      }
      return route.fulfill({ json: [] });
    });
    const identityWrites = [];
    await page.route("**/identities/**", async (route) => {
      const endpoint = new URL(route.request().url()).pathname.split("/").pop();
      // No linked names in this fixture.
      if (endpoint === "also") return route.fulfill({ json: { items: [] } });
      if (endpoint === "candidates")
        return route.fulfill({
          json: {
            items: [
              { id: 7, name: "Artist A", disambiguation: "", rejected: false },
            ],
            truncated: false,
          },
        });
      const data = route.request().postDataJSON();
      identityWrites.push(data);
      return route.fulfill({
        json: {
          id: "1",
          kind: "artist",
          instance: "fixture-danbooru",
          sourceID: "danbooru",
          sourceName: "Danbooru",
          target: "artist_a",
          label: "artist_a",
          form: "tag",
          version: 1,
          entityID: 0,
          entityName: "",
          context: "",
        },
      });
    });
    // The library's copy of a downloaded post.
    await page.route("**/image/77/**", (route) =>
      route.fulfill({ contentType: "image/gif", body: animatedGIF })
    );
    await page.route("**/booru-browser/**", async (route) => {
      const url = new URL(route.request().url());
      if (url.pathname.endsWith("/download-duplicates")) {
        await route.fulfill({
          json: { dismissed: false, truncated: false, groups: [] },
        });
        return;
      }
      if (url.pathname.endsWith("/filename-migration")) {
        await route.fulfill({
          json: {
            version: "category-separator-v1",
            dismissed: true,
            eligible: 0,
            review: 0,
            truncated: false,
            items: [],
          },
        });
        return;
      }
      if (url.pathname.endsWith("/archive")) {
        if (archiveExpired) {
          await route.fulfill({
            status: 410,
            json: { error: "Preview expired. Refresh the search." },
          });
        } else if (url.searchParams.has("file")) {
          const png = Buffer.from(
            "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/lU8AAAAASUVORK5CYII=",
            "base64"
          );
          await route.fulfill({
            body: png,
            contentType: "image/png",
          });
        } else {
          await route.fulfill({
            json: {
              files: Array.from({ length: 8 }, (_, index) => ({
                index,
                name: `album/page-${index + 1}.png`,
                bytes: 1024,
                format: "png",
              })),
              skipped: 1,
            },
          });
        }
        return;
      }
      if (url.pathname.endsWith("/creator-icon")) {
        await route.fulfill({ status: 404, json: { error: "No picture" } });
        return;
      }
      if (url.pathname.endsWith("/creators") && url.searchParams.has("sort")) {
        creatorListRequests.push(Object.fromEntries(url.searchParams));
        const service = url.searchParams.get("service");
        const all = [
          {
            id: "111",
            name: "Top Artist",
            service: "patreon",
            favorited: 4634,
            updated: Math.floor(Date.now() / 1000) - 3 * 86400,
          },
          {
            id: "420",
            name: "Fanbox Artist",
            service: "fanbox",
            favorited: 12,
          },
        ];
        await route.fulfill({
          json: {
            creators: all.filter(
              (creator) => !service || creator.service === service
            ),
            services: ["fanbox", "patreon"],
            page: Number(url.searchParams.get("page")),
            hasMore: !service && url.searchParams.get("page") === "1",
          },
        });
        return;
      }
      if (url.pathname.endsWith("/creators")) {
        const q = url.searchParams.get("q");
        await route.fulfill({
          json: {
            creators:
              q === "Artist Name"
                ? [
                    { id: "111", name: "Artist Name", service: "patreon" },
                    { id: "420", name: "Artist Name", service: "fanbox" },
                  ]
                : [],
            page: 1,
            hasMore: false,
          },
        });
        return;
      }
      if (url.pathname.endsWith("/bookmarks")) {
        if (route.request().method() === "POST") {
          const value = route.request().postDataJSON();
          if (value.action === "favorite")
            bookmarks.favorites = value.favorite
              ? [
                  {
                    instance: "fixture-danbooru",
                    id: value.key.replace(/^a+/, "") || "101",
                  },
                ]
              : [];
          else {
            bookmarks.searches = bookmarks.searches.filter(
              (item) => item.name !== value.name
            );
            if (value.action === "search") {
              const params = new URLSearchParams(value.search);
              if (!params.get("q")?.trim() && params.get("favorites") !== "1")
                params.set("q", "");
              bookmarks.searches.push({
                name: value.name,
                search: `?${params}`,
              });
            }
          }
        }
        await route.fulfill({ json: bookmarks });
        return;
      }
      if (url.pathname.endsWith("/account-favorites")) {
        const value = result(url.searchParams.get("source"), "favorite", 1);
        value.posts = [{ ...value.posts[0], id: "777" }];
        if (url.searchParams.get("blacklist") === "show")
          value.posts.unshift({ ...value.posts[0], id: "776" });
        value.total = value.posts.length;
        value.hasMore = false;
        await route.fulfill({ json: value });
        return;
      }
      if (url.pathname.endsWith("/download-settings")) {
        if (route.request().method() === "GET" && holdNextPreferences) {
          holdNextPreferences = false;
          heldPreferences = {
            route,
            json: {
              convert: defaultJXL,
              defaultDirectory,
              filenameTemplate,
              roots: ["/library"],
            },
          };
          return;
        }
        if (route.request().method() === "GET" && onHeldEditorPreferences) {
          const resolve = onHeldEditorPreferences;
          onHeldEditorPreferences = undefined;
          resolve({
            route,
            json: {
              convert: defaultJXL,
              defaultDirectory,
              filenameTemplate,
              roots: ["/library"],
            },
          });
          return;
        }
        if (route.request().method() === "POST") {
          const data = route.request().postDataJSON();
          defaultJXL = data.convert;
          defaultDirectory = data.defaultDirectory;
          filenameTemplate = data.filenameTemplate ?? "";
        }
        await route.fulfill({
          json: {
            convert: defaultJXL,
            defaultDirectory,
            filenameTemplate,
            roots: ["/library"],
          },
        });
        return;
      }
      if (url.pathname.endsWith("/directories")) {
        const current = url.searchParams.get("path");
        await route.fulfill({
          json: {
            directories:
              current === "/library"
                ? ["/library/custom"]
                : current
                  ? []
                  : ["/library"],
            parent: current === "/library/custom" ? "/library" : "",
          },
        });
        return;
      }
      if (url.pathname.endsWith("/tag-path")) {
        const data = route.request().postDataJSON();
        assert.equal(data.path, "/models/tags.csv");
        tagDatabase = { count: 2, revision: "path-installed", path: data.path };
        await route.fulfill({ json: tagDatabase });
        return;
      }
      if (url.pathname.endsWith("/tag-types")) {
        const asked = route.request().postDataJSON();
        tagTypeRequests.push(asked);
        await route.fulfill({
          json: {
            types: { untyped_tag: { category: "artist" } },
            categoryStatus: "ready",
          },
        });
        return;
      }
      if (
        url.pathname.endsWith("/autocomplete") &&
        url.searchParams.get("mode") === "local"
      ) {
        await route.fulfill({
          json: {
            mode: "local",
            suggestions:
              url.searchParams.get("q") === "late"
                ? [{ name: "late_known", category: "general", count: 7 }]
                : [],
          },
        });
        return;
      }
      if (url.pathname.endsWith("/autocomplete")) {
        autocompleteRequests.push({
          source: url.searchParams.get("source"),
          mode: url.searchParams.get("mode"),
          query: url.searchParams.get("q"),
        });
        if (url.searchParams.get("q") === "late") {
          lateCompletions.push(route);
          return;
        }
        if (
          url.searchParams.get("source") === "gelbooru" &&
          url.searchParams.get("q")?.startsWith("az")
        ) {
          await route.fulfill({
            status: 502,
            json: { error: "Fixture live suggestions unavailable" },
          });
          return;
        }
        await route.fulfill({
          json: {
            mode:
              url.searchParams.get("mode") === "database" ? "database" : "live",
            suggestions:
              url.searchParams.get("q") === "blue_hair"
                ? [
                    { name: "blue_hair", category: "general", count: 42 },
                    {
                      name: "blue_hair_ornament",
                      category: "general",
                      count: 4,
                    },
                  ]
                : url.searchParams.get("q")?.startsWith("az")
                  ? [
                      {
                        name: "blue_hair",
                        category: "general",
                        count: 42,
                        alias: "azure_hair",
                      },
                    ]
                  : [],
          },
        });
        return;
      }
      if (url.pathname.endsWith("/tags")) {
        if (
          url.searchParams.get("source") === "gelbooru" &&
          url.searchParams.get("q")?.startsWith("az")
        ) {
          await route.fulfill({
            status: 500,
            json: { error: "Fixture tag database unavailable" },
          });
          return;
        }
        if (route.request().method() === "POST") {
          assert.equal(
            route.request().headers()["x-booru-revision"] ?? "",
            tagDatabase.revision
          );
          assert.ok(route.request().postData().includes("azure_hair"));
          tagDatabase = { count: 2, revision: "uploaded" };
        }
        await route.fulfill({
          json: {
            ...tagDatabase,
            suggestions:
              url.searchParams.get("q")?.startsWith("az") && tagDatabase.count
                ? [
                    {
                      name: "blue_hair",
                      category: "general",
                      count: 42,
                      alias: "azure_hair",
                    },
                  ]
                : [],
          },
        });
        return;
      }
      if (
        url.pathname.endsWith("/post-details") &&
        url.searchParams.get("key") === "e".repeat(48)
      ) {
        const post = result("pawchive", "preview-filter-fixture", 1).posts[1];
        await route.fulfill({ json: { post } });
        return;
      }
      if (url.pathname.endsWith("/media")) {
        if (url.searchParams.get("kind") === "motion") {
          motionRequests.push(url.href);
          await route.fulfill({
            contentType: motionKind === "gif" ? "image/gif" : "video/webm",
            body: motionKind === "gif" ? animatedGIF : previewVideo,
          });
          return;
        }
        if (
          ["b".repeat(48), "d".repeat(48)].includes(url.searchParams.get("key"))
        )
          await route.fulfill({ status: 502, body: "Unavailable" });
        else
          await route.fulfill({
            contentType: "image/png",
            body: Buffer.from(
              "iVBORw0KGgoAAAANSUhEUgAAAKAAAAB4CAIAAAD6wG44AAACV0lEQVR4nO3dwU3DQBBG4Q2iEKiBJrhQE6IruqEVDpYsK5Ht4Gyy/zzed46UyTytoxwcn17ePpq4nkYPoPsyMJyB4QwMZ2A4A8MZGM7AcAaGMzCcgeEMDGdgOAPDGRjOwHAGhjMwnIHhDAxnYDgDwxkYzsBwBoYzMNzz6AHu7vvzdfsF718/j5lkiBPy3qTdqGt4sVGBD3e9hCkNCdwx7RIgc/nAd0q7VDpz4cAPSLtUNHPVn0kPrjvkHbsoGXjUris2LnaJDllxoct1pRMcUrclTbKrTOC0nabNs6ZG4MxtZk51pkZgHVYgcPJBSZ5tkh44f4PhE0YHDt/dLHnO6MC6XW7g5GNxKXba3MDqIjRw7IHYkDlzaGD1khg48yhcI3DyxMDqyMBwcYEDr3J/kjZ/XGD1ZWA4A8NlBU77Ajsm6lNkBVZ3BoYzMJyB4QwMZ2A4A8MZGM7AcAaGywpc6LbMDVGfIiuwujMwnIHh4gJHfYEdkDZ/XGD1ZWC4xMBpV7nrBU6eGFgdhQYOPAq7MmcODaxecgNnHog1sdPmBlYX0YFjj8WZ5DmjA7fs3U3CJ0wP3LI3mDzbpEBg3aJG4MyDkjnVmRqBW9420+ZZUyZwS9ppziS7iv2l/2Tg/ZmF0k4qneDZqC2Xq9uKBm4jdl2xbit6iV7yyWfbygee+OzCNZDAE58+egkVeObzg2fMwEs+ARwe+J+r+jNJVzIwnIHhDAxnYDgDwxkYzsBwBoYzMJyB4QwMZ2A4A8MZGM7AcAaGMzCcgeEMDGdgOAPDGRjOwHAGhvsFSzt+pR7bQwoAAAAASUVORK5CYII=",
              "base64"
            ),
          });
        return;
      }
      if (url.pathname.endsWith("/download")) {
        if (route.request().method() === "POST") {
          const payload = route.request().postDataJSON();
          if (payload.cancel)
            downloadState = {
              jobID: 71,
              token: "c".repeat(32),
              status: "cancelled",
              converted: false,
            };
          else {
            downloadRequests.push(payload);
            downloadState = holdNextDownload
              ? {
                  jobID: 71,
                  token: "c".repeat(32),
                  status: "queued",
                  converted: false,
                }
              : failNextDownload
                ? {
                    jobID: 71,
                    token: "c".repeat(32),
                    status: "failed",
                    error: "Fixture checksum mismatch",
                    converted: false,
                  }
                : {
                    jobID: 71,
                    token: "c".repeat(32),
                    status: "complete",
                    converted: payload.convert,
                    library: {
                      kind: "image",
                      id: "42",
                      path: "/library/danbooru-101.jxl",
                      converted: true,
                    },
                    filename: "danbooru-101.jxl",
                  };
            if (payload.computer) {
              downloadState = {
                jobID: 71,
                token: "c".repeat(32),
                status: "complete",
                converted: false,
                url: "downloads/test/pawchive-702.swf",
                filename: "pawchive-702.swf",
              };
            }
            failNextDownload = false;
            holdNextDownload = false;
          }
          if (delayNextDownload) {
            delayNextDownload = false;
            await new Promise((resolve) => setTimeout(resolve, 400));
          }
          await route.fulfill({ json: { jobID: 71, token: "c".repeat(32) } });
        } else await route.fulfill({ json: downloadState });
        return;
      }
      if (url.pathname.endsWith("/review/read")) {
        const payload = route.request().postDataJSON();
        await route.fulfill({
          json: payload.posts.map((post) => ({
            ...reviewState(payload.source, payload.instance, post.id),
            checkedAt: "2026-10-17T23:30:00Z",
            matchStatus: "no-indexed-match",
            downloads:
              rememberedDownloads[`${payload.source}:${post.id}`] ?? [],
            matches:
              payload.source === "danbooru" && post.id === "101"
                ? [
                    {
                      kind: "image",
                      id: 42,
                      fileID: "1",
                      evidence: "current-file-md5",
                    },
                    {
                      kind: "scene",
                      id: 42,
                      fileID: "2",
                      evidence: "current-file-md5",
                    },
                  ]
                : [],
          })),
        });
        return;
      }
      if (url.pathname.endsWith("/review/update")) {
        const payload = route.request().postDataJSON();
        // A slow write reproduces keys pressed before the server answers.
        if (slowReviewWrites)
          await new Promise((resolve) => setTimeout(resolve, 800));
        reviewWrites.push(payload);
        if (
          reviewConflict ||
          payload.changes.some(
            (change) =>
              reviewState(payload.source, payload.instance, change.id)
                .version !== change.version
          )
        ) {
          reviewConflict = false;
          await route.fulfill({
            status: 409,
            json: {
              error:
                "Review state changed. Nothing was changed; reload review status.",
            },
          });
          return;
        }
        const states = payload.changes.map((change) => {
          const state = {
            ...reviewState(payload.source, payload.instance, change.id),
            version: change.version + 1,
            updatedAt: "2026-10-17T23:30:00Z",
          };
          if (change.ignored !== undefined)
            state.ignoredAt = change.ignored ? "2026-10-17T23:30:00Z" : "";
          if (change.downloaded !== undefined)
            state.downloadedAt = change.downloaded
              ? "2026-10-17T23:30:00Z"
              : "";
          review.set(
            `${payload.source}:${payload.instance}:${change.id}`,
            state
          );
          return state;
        });
        await route.fulfill({ json: states });
        return;
      }
      if (url.pathname.endsWith("/settings")) {
        if (route.request().method() === "GET") {
          await route.fulfill({ json: settingsView() });
          return;
        }
        const payload = route.request().postDataJSON();
        writes.push(payload);
        if (payload.action === "blacklist-add") {
          if (blacklistFailure) {
            blacklistFailure = false;
            await route.fulfill({
              status: 500,
              json: { error: "Cannot save blacklist fixture." },
            });
            return;
          }
          const old = savedSources.find(
            (source) => source.id === payload.source?.id
          );
          if (!old || old.instance !== payload.instance) {
            await route.fulfill({
              status: 409,
              json: { error: "Booru source changed." },
            });
            return;
          }
          const normalized = (value) =>
            value.replace(/_/g, " ").trim().toLowerCase();
          if (
            !(old.blacklistTags ?? []).some(
              (tag) => normalized(tag) === normalized(payload.tag)
            )
          ) {
            old.blacklistTags = [
              ...(old.blacklistTags ?? []),
              payload.tag.replace(/ /g, "_"),
            ];
            revision++;
          }
          await route.fulfill({ json: settingsView() });
          return;
        }
        if (conflict || payload.revision !== String(revision)) {
          conflict = false;
          await route.fulfill({
            status: 409,
            json: {
              error:
                "Source settings changed. Reload saved sources before saving again.",
            },
          });
          return;
        }
        const old = savedSources.find(
          (source) => source.id === payload.source.id
        );
        if (payload.action === "remove")
          savedSources = savedSources.filter(
            (source) => source.id !== payload.source.id
          );
        else {
          const { apiKey, cookies, ...source } = payload.source;
          const next = {
            ...sources[0],
            ...old,
            ...source,
            preset: old?.preset ?? false,
            apiKeyConfigured: payload.clearAPIKey
              ? false
              : !!apiKey || !!old?.apiKeyConfigured,
            cookiesConfigured: payload.clearCookies
              ? false
              : !!cookies || !!old?.cookiesConfigured,
          };
          savedSources = savedSources
            .filter((source) => source.id !== next.id)
            .concat(next);
        }
        revision++;
        await route.fulfill({ json: settingsView() });
        return;
      }
      if (url.pathname.endsWith("/sources")) {
        await route.fulfill({
          status: sourcesDenied ? 500 : 200,
          json: sourcesDenied
            ? { error: "Configuration unavailable" }
            : publicSources(),
        });
        return;
      }
      const source = url.searchParams.get("source");
      const query = url.searchParams.get("q");
      const number = Number(url.searchParams.get("page"));
      requests.push({
        source,
        query,
        page: number,
        limit: Number(url.searchParams.get("limit")),
        blacklist: url.searchParams.get("blacklist"),
        fill: url.searchParams.get("fill"),
        ignored: url.searchParams.get("ignored"),
        media: url.searchParams.get("media"),
        ai: url.searchParams.get("ai"),
        minfav: url.searchParams.get("minfav"),
        refresh: url.searchParams.get("refresh"),
        scan: url.searchParams.get("scan"),
      });
      if (query === "mostly-hidden") {
        // Each round reads 32 site pages and keeps one post. The fourth
        // request fails once, the fifth finishes the page.
        const at = Number(url.searchParams.get("scan")?.split(".")[0] ?? 1);
        const round = (at - 1) / 32;
        if (round === 3 && !scanFailed) {
          scanFailed = true;
          await route.fulfill({
            status: 502,
            json: { error: "Fixture outage" },
          });
          return;
        }
        const value = result(source, query, number);
        value.posts = [{ ...value.posts[0], id: String(7001 + round) }];
        value.hasMore = true;
        if (round < 3)
          value.scan = { page: at + 32, eligible: 96 + round + 1, asked: 32 };
        await route.fulfill({ json: value });
        return;
      }
      if (query === "typed-later") {
        const value = result(source, query, number);
        value.typesPending = true;
        value.posts[0].tags = [
          { name: "untyped_tag", category: "unknown" },
          { name: "still_unknown", category: "unknown" },
        ];
        await route.fulfill({ json: value });
        return;
      }
      if (query === "slow") {
        delayed.push({ route, source, query, number });
        return;
      }
      if (holdBlankReload && source === "danbooru" && query === "") {
        holdBlankReload = false;
        heldBlankReload = route;
        return;
      }
      if (source === "gelbooru" && denied) {
        await route.fulfill({
          status: 429,
          json: { error: "Fixture rate limit", retryAfter: 60 },
        });
        return;
      }
      const value = result(source, query, number);
      if (query === "kaguya shinomiya" && number === 1) {
        // The server found nothing and retried in tag format.
        value.rewrittenQuery = "shinomiya_kaguya";
        value.searchNotice =
          "No posts matched “kaguya shinomiya”. Showing results for “shinomiya_kaguya” instead.";
      }
      if (
        query === "blacklist-toggle" &&
        url.searchParams.get("blacklist") !== "show"
      ) {
        value.posts = value.posts.slice(1);
        value.blacklistedCount = 1;
      }
      const blocked =
        savedSources.find((item) => item.id === source)?.blacklistTags ?? [];
      if (url.searchParams.get("blacklist") !== "show" && blocked.length) {
        const canonical = (value) => value.toLowerCase().replace(/ /g, "_");
        const countBefore = value.posts.length;
        value.posts = value.posts.filter(
          (post) =>
            !post.tags.some((tag) =>
              blocked.some((name) => canonical(name) === canonical(tag.name))
            )
        );
        value.blacklistedCount =
          (value.blacklistedCount ?? 0) + countBefore - value.posts.length;
      }
      await route.fulfill({ json: value });
    });
    await page.route("https://cdn.example.org/**", (route) =>
      route.request().url().endsWith("missing.jpg")
        ? route.fulfill({ status: 404, body: "" })
        : route.fulfill({
            contentType: "image/svg+xml",
            body: '<svg xmlns="http://www.w3.org/2000/svg" width="640" height="480"><rect width="640" height="480" fill="#20334d"/><circle cx="320" cy="240" r="130" fill="#d8b26e"/></svg>',
          })
    );
    await page.goto(`${baseURL}/booru`);
    await sourceOption("Gelbooru").waitFor({ state: "attached" });
    assert.equal(
      requests.length,
      0,
      "opening the browser searched automatically"
    );
    // Live completion works before any tag database has been installed.
    const initialInput = page.getByLabel("Search tags (native source syntax)", {
      exact: true,
    });
    await initialInput.fill("az");
    await page.getByRole("option", { name: /blue_hair/ }).waitFor();
    assert.equal(tagDatabase.count, 0);
    assert.equal(autocompleteRequests.at(-1).mode, "live");
    await initialInput.press("ArrowDown");
    await initialInput.press("Enter");
    await page
      .getByRole("button", {
        name: "Remove search term blue_hair",
        exact: true,
      })
      .click();
    assert.equal(await initialInput.inputValue(), "");
    assert.equal(requests.length, 0);
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    assert.equal(new URL(page.url()).pathname, "/booru/settings");
    await setChecked(
      page.getByLabel("Convert new downloads using Media converter defaults"),
      true
    );
    await page
      .getByLabel("Download filename template", { exact: true })
      .fill("%artist%/%md5%.%ext%");
    await page
      .getByRole("button", { name: "Save download settings", exact: true })
      .click();
    await page.getByText("Download settings saved.", { exact: true }).waitFor();
    await page
      .getByLabel("Autocomplete database CSV path on the server", {
        exact: true,
      })
      .fill("/models/tags.csv");
    await page
      .getByRole("button", { name: "Load database from path", exact: true })
      .click();
    await page
      .getByText("Imported 2 tags for Danbooru.", { exact: true })
      .waitFor();
    await page.getByLabel("Tag database CSV", { exact: true }).setInputFiles({
      name: "danbooru.csv",
      mimeType: "text/csv",
      buffer: Buffer.from("blue_hair,0,42,azure_hair\nartist_a,1,5,\n"),
    });
    await page
      .getByRole("button", { name: "Upload tag database", exact: true })
      .click();
    await page
      .getByText("Imported 2 tags for Danbooru.", { exact: true })
      .waitFor();
    await page
      .getByRole("button", { name: "Edit Danbooru", exact: true })
      .click();
    const editor = page.getByRole("dialog");
    await editor.getByLabel("Username", { exact: true }).fill("fixture-user");
    await editor.getByLabel("API key", { exact: true }).fill("fixture-secret");
    const cookieBox = editor.getByLabel("Site cookies (optional)", {
      exact: true,
    });
    const clearCookies = editor.getByLabel("Remove saved cookies on save", {
      exact: true,
    });
    assert.equal(await clearCookies.count(), 0);
    await cookieBox.fill("session=fixture-cookie\ntheme=dark");
    assert.equal(
      await cookieBox.evaluate(
        (box) => getComputedStyle(box).webkitTextSecurity
      ),
      "disc",
      "cookies are readable on screen"
    );
    await editor
      .getByLabel("Tag blacklist for this booru", { exact: true })
      .fill("Unwanted_Tag another_tag third_tag");
    await editor
      .getByRole("button", { name: "Save source", exact: true })
      .click();
    await editor.waitFor({ state: "hidden" });
    assert.equal(writes.at(-1).source.apiKey, "fixture-secret");
    assert.equal(
      writes.at(-1).source.cookies,
      "session=fixture-cookie\ntheme=dark"
    );
    await page.getByText(/API key saved · Cookies saved/).waitFor();
    assert.deepEqual(writes.at(-1).source.blacklistTags, [
      "Unwanted_Tag",
      "another_tag",
      "third_tag",
    ]);
    await page
      .getByRole("button", { name: "Edit Danbooru", exact: true })
      .click();
    assert.equal(
      await editor.getByLabel("API key", { exact: true }).inputValue(),
      "",
      "saved key returned to input"
    );
    assert.equal(await cookieBox.inputValue(), "");
    await editor
      .getByLabel("API engine", { exact: true })
      .selectOption("pixiv");
    assert.equal(await cookieBox.count(), 0, "Pixiv offers site cookies");
    await editor
      .getByLabel("API engine", { exact: true })
      .selectOption("danbooru");
    assert.equal(
      await clearCookies.isChecked(),
      true,
      "changing the engine kept the saved cookies"
    );
    await editor.getByRole("button", { name: "Cancel", exact: true }).click();
    await page
      .getByRole("button", { name: "Edit Danbooru", exact: true })
      .click();
    assert.equal(await clearCookies.isChecked(), false);
    assert.equal(
      await editor
        .getByLabel("Tag blacklist for this booru", { exact: true })
        .inputValue(),
      "Unwanted_Tag another_tag third_tag",
      "saved blacklist did not populate editor"
    );
    await editor
      .getByLabel("Tag blacklist for this booru", { exact: true })
      .fill("Unwanted_Tag\nanother_tag third_tag");
    await editor
      .getByRole("button", { name: "Save source", exact: true })
      .click();
    await editor.waitFor({ state: "hidden" });
    assert.deepEqual(writes.at(-1).source.blacklistTags, [
      "Unwanted_Tag",
      "another_tag",
      "third_tag",
    ]);
    assert.equal(writes.at(-1).source.apiKey, "");
    assert.equal(writes.at(-1).clearAPIKey, false);
    assert.equal(writes.at(-1).source.cookies, "");
    assert.equal(writes.at(-1).clearCookies, false);
    await page
      .getByRole("button", { name: "Edit Danbooru", exact: true })
      .click();
    await setChecked(clearCookies, true);
    await setChecked(
      editor.getByLabel("Remove saved credentials on save", { exact: true }),
      true
    );
    await editor
      .getByRole("button", { name: "Save source", exact: true })
      .click();
    await editor.waitFor({ state: "hidden" });
    assert.equal(writes.at(-1).clearAPIKey, true);
    assert.equal(writes.at(-1).clearCookies, true);
    assert.equal(writes.at(-1).source.login, "");
    await page
      .getByRole("button", { name: "Edit Danbooru", exact: true })
      .click();
    await editor.getByLabel("API key", { exact: true }).fill("unsaved-secret");
    await editor.getByLabel("Username", { exact: true }).fill("fixture-user");
    conflict = true;
    await editor
      .getByRole("button", { name: "Save source", exact: true })
      .click();
    await editor
      .getByRole("alert")
      .filter({ hasText: "settings changed" })
      .waitFor();
    assert.equal(
      await editor.getByLabel("API key", { exact: true }).inputValue(),
      "unsaved-secret",
      "failed save discarded draft"
    );
    await editor
      .getByRole("button", { name: "Reload saved sources", exact: true })
      .click();
    await editor.waitFor({ state: "hidden" });
    await page
      .getByRole("button", { name: "Add custom booru", exact: true })
      .click();
    await editor.getByLabel("Name", { exact: true }).fill("Fixture custom");
    await editor
      .getByLabel("Source ID", { exact: true })
      .fill("fixture-custom");
    assert.equal(
      await editor
        .getByLabel("API engine", { exact: true })
        .locator('option[value="twitter"]')
        .textContent(),
      "X (Twitter) API v2 (experimental)"
    );
    await editor
      .getByLabel("API engine", { exact: true })
      .selectOption("gelbooru");
    await editor
      .getByLabel("Site URL", { exact: true })
      .fill("https://custom.example.org");
    await editor
      .getByLabel("Additional image hosts", { exact: true })
      .fill("cdn.example.org");
    await editor.getByLabel("User ID", { exact: true }).fill("42");
    await editor
      .getByLabel("API key", { exact: true })
      .fill("fixture-custom-secret");
    const writesBeforeDuplicate = writes.length;
    await editor.getByLabel("Source ID", { exact: true }).fill("danbooru");
    await editor
      .getByRole("button", { name: "Save source", exact: true })
      .click();
    await editor
      .getByRole("alert")
      .filter({ hasText: "already in use" })
      .waitFor();
    assert.equal(
      writes.length,
      writesBeforeDuplicate,
      "duplicate custom ID overwrote a source"
    );
    await editor
      .getByLabel("Source ID", { exact: true })
      .fill("fixture-custom");
    assert.equal(
      await editor.evaluate(
        (element) => element.scrollWidth > window.innerWidth + 1
      ),
      false,
      "settings editor overflow"
    );
    await page.waitForFunction(() => {
      const dialog = document.querySelector(".modal.show .modal-dialog");
      return dialog && getComputedStyle(dialog).transform === "none";
    });
    await editor.evaluate((element) => {
      element.scrollTop = 0;
    });
    if (process.env.STASH_BROWSER_SCREENSHOTS) {
      fs.mkdirSync(process.env.STASH_BROWSER_SCREENSHOTS, { recursive: true });
      await page.screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          `booru-settings-${viewport.width}.png`
        ),
        fullPage: false,
      });
    }
    await editor
      .getByRole("button", { name: "Save source", exact: true })
      .click();
    await editor.waitFor({ state: "hidden" });
    assert.equal(writes.at(-1).source.engine, "gelbooru");
    assert.deepEqual(writes.at(-1).source.mediaHosts, ["cdn.example.org"]);
    await page
      .getByRole("button", { name: "Back to posts", exact: true })
      .click();
    await sourceOption("Fixture custom").waitFor({ state: "attached" });
    await page.reload();
    await sourceOption("Fixture custom").waitFor({ state: "attached" });
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    await page
      .getByRole("button", { name: "Edit Fixture custom", exact: true })
      .click();
    assert.equal(
      await editor.getByLabel("API key", { exact: true }).inputValue(),
      ""
    );
    await setChecked(
      editor.getByLabel("Enable this source", { exact: true }),
      false
    );
    await editor
      .getByRole("button", { name: "Save source", exact: true })
      .click();
    await editor.waitFor({ state: "hidden" });
    await page
      .getByRole("button", { name: "Back to posts", exact: true })
      .click();
    await sourceOption("Fixture custom").waitFor({ state: "hidden" });
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    await page
      .getByRole("button", { name: "Edit Fixture custom", exact: true })
      .click();
    await editor
      .getByRole("button", { name: "Remove custom source", exact: true })
      .click();
    await editor.waitFor({ state: "hidden" });
    assert.equal(
      await page
        .getByRole("button", { name: "Edit Fixture custom", exact: true })
        .count(),
      0
    );
    await page
      .getByRole("button", { name: "Back to posts", exact: true })
      .click();
    assert.equal(requests.length, 0, "editing settings issued searches");

    const queryInput = page.getByLabel("Search tags (native source syntax)", {
      exact: true,
    });
    await queryInput.fill("cat -az fox");
    await queryInput.evaluate((input) => input.setSelectionRange(7, 7));
    await queryInput.press("ArrowLeft");
    await queryInput.press("ArrowRight");
    await page.getByRole("option", { name: /blue_hair/ }).waitFor();
    if (process.env.STASH_BROWSER_SCREENSHOTS)
      await page.screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          `booru-autocomplete-${viewport.width}.png`
        ),
      });
    await queryInput.press("ArrowDown");
    await queryInput.press("Enter");
    assert.equal(await queryInput.inputValue(), "cat -blue_hair fox");
    assert.equal(
      requests.length,
      0,
      "autocomplete submitted a search despite a partial database failure"
    );

    await page
      .getByLabel("Search tags (native source syntax)", { exact: true })
      .fill("landscape");
    assert.equal(
      requests.length,
      0,
      "editing the query searched automatically"
    );
    await page
      .getByRole("button", { name: "Search selected sources", exact: true })
      .click();
    const dan = page.getByRole("region", { name: "Danbooru", exact: true });
    const gel = page.getByRole("region", { name: "Gelbooru", exact: true });
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .waitFor();
    assert.equal(requests.length, 1);

    const tagPanel = page.getByRole("region", {
      name: "Tags on this page",
      exact: true,
    });
    if (viewport.width < 768)
      await tagPanel
        .getByRole("button", { name: "Show page tags", exact: true })
        .click();
    await tagPanel
      .getByRole("button", { name: "artist a", exact: true })
      .click();
    assert.equal(
      await page
        .getByLabel("Search tags (native source syntax)", { exact: true })
        .inputValue(),
      "artist_a"
    );
    await page.waitForURL((url) => url.searchParams.get("q") === "artist_a");
    await dan.locator(".booru-post").first().waitFor();
    assert.equal(requests.length, 2, "sidebar tag did not search immediately");
    if (viewport.width < 768)
      await tagPanel
        .getByRole("button", { name: "Hide page tags", exact: true })
        .click();
    await page
      .getByLabel("Search tags (native source syntax)", { exact: true })
      .fill("draft query");
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .click();
    const dialog = page.getByRole("dialog");
    await dialog.waitFor();
    await dialog.getByText("artist_a", { exact: true }).waitFor();
    await dialog.getByText("series_a", { exact: true }).waitFor();
    await dialog
      .getByText("Tags — category not supplied", { exact: true })
      .waitFor();
    assert.equal(await dialog.locator("script").count(), 0);
    assert.ok(page.url().includes("inspect=danbooru%3A101"));
    assert.equal(requests.length, 2, "inspection refetched searches");
    assert.ok(
      await dialog
        .getByLabel("Convert using Media converter defaults")
        .isChecked()
    );
    await dialog
      .getByRole("button", { name: "Download to Stash", exact: true })
      .click();
    await dialog
      .getByRole("link", { name: "Open in Stash", exact: true })
      .waitFor();
    if (process.env.STASH_BROWSER_SCREENSHOTS) {
      await dialog
        .getByRole("region", { name: "Download this post" })
        .scrollIntoViewIfNeeded();
      await page.screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          `booru-download-${viewport.width}.png`
        ),
      });
    }
    assert.equal(downloadRequests.at(-1).convert, true);
    assert.equal(downloadRequests.at(-1).key, "a".repeat(48));
    assert.equal(downloadRequests.at(-1).destination, "/library");
    await dialog
      .getByRole("button", { name: "Download to…", exact: true })
      .click();
    const picker = page
      .getByRole("dialog")
      .filter({ hasText: "Choose Stash download folder" });
    assert.equal(
      await picker
        .getByRole("button", { name: "Open directory", exact: true })
        .count(),
      0
    );
    await picker.getByRole("button", { name: "Root", exact: true }).click();
    await picker.getByRole("button", { name: "/library", exact: true }).click();
    await picker
      .getByRole("button", { name: "/library/custom", exact: true })
      .click();
    await picker
      .getByRole("button", { name: "Use this folder", exact: true })
      .click();
    await dialog.getByText("Job #71: complete", { exact: true }).waitFor();
    assert.equal(downloadRequests.at(-1).destination, "/library/custom");

    failNextDownload = true;
    await dialog
      .getByRole("button", { name: "Retry download to Stash", exact: true })
      .click();
    await dialog
      .getByText("Fixture checksum mismatch", { exact: true })
      .waitFor();
    assert.equal(
      await dialog
        .getByRole("link", { name: "Open in Stash", exact: true })
        .count(),
      0,
      "failed download retained a library link"
    );

    holdNextDownload = true;
    await dialog
      .getByRole("button", { name: "Retry download to Stash", exact: true })
      .click();
    await dialog
      .getByRole("button", { name: "Cancel download", exact: true })
      .click();
    await dialog.getByText("Job #71: cancelled", { exact: true }).waitFor();
    holdNextDownload = true;
    await dialog
      .getByRole("button", { name: "Retry download to Stash", exact: true })
      .click();
    await dialog
      .getByRole("button", { name: "Cancel download", exact: true })
      .waitFor();
    await page.keyboard.press("Escape");
    await dialog.waitFor({ state: "hidden" });
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .click();
    await dialog
      .getByRole("button", { name: "Cancel download", exact: true })
      .waitFor();
    downloadState = {
      jobID: 71,
      token: "c".repeat(32),
      status: "complete",
      converted: true,
      library: {
        kind: "image",
        id: "42",
        path: "/library/danbooru-101.jxl",
        converted: true,
      },
      filename: "danbooru-101.jxl",
    };
    await dialog
      .getByRole("link", { name: "Open in Stash", exact: true })
      .waitFor();
    await page.evaluate(() => {
      for (const key of Object.keys(sessionStorage))
        if (key.startsWith("booru-download:")) sessionStorage.removeItem(key);
    });
    delayNextDownload = true;
    await dialog
      .getByRole("button", { name: "Retry download to Stash", exact: true })
      .click();
    await page.keyboard.press("Escape");
    await dialog.waitFor({ state: "hidden" });
    await page.waitForFunction(() =>
      Object.keys(sessionStorage).some((key) =>
        key.startsWith("booru-download:")
      )
    );
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .click();
    await dialog
      .getByRole("link", { name: "Open in Stash", exact: true })
      .waitFor();
    await page.keyboard.press("Escape");
    await dialog.waitFor({ state: "hidden" });
    assert.equal(
      await page
        .getByLabel("Search tags (native source syntax)", { exact: true })
        .inputValue(),
      "draft query"
    );

    const listingPagination = dan.locator(
      ".booru-pagination.pagination-footer-container > .pagination-footer > .pagination"
    );
    await listingPagination.waitFor();
    assert.equal(
      await dan
        .locator(".booru-pagination")
        .evaluate((node) => getComputedStyle(node).position),
      "sticky",
      "Booru pagination should use native floating footer positioning"
    );
    assert.equal(
      await listingPagination.locator(".page-count").innerText(),
      "Page 1"
    );
    assert.equal(await listingPagination.getByTitle("Last page").count(), 0);
    await listingPagination.getByTitle("Next page").click();
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 201", exact: true })
      .waitFor();
    assert.ok(page.url().includes("p.danbooru=2"));
    assert.equal(
      requests.filter((r) => r.source === "gelbooru").length,
      0,
      "paging fetched an unselected source"
    );
    await page.goBack();
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .waitFor();

    // Providers may supply only hasMore, not a reliable total. Use the native
    // pagination layout while retaining a jump-to-page control and no fake last.
    await listingPagination.locator(".page-count").click();
    const jumpPage = page.locator("#select_page_popover input[type=number]");
    await jumpPage.waitFor();
    const chooserBox = await page.locator("#select_page_popover").boundingBox();
    const footerBox = await listingPagination.boundingBox();
    assert.ok(
      chooserBox &&
        footerBox &&
        chooserBox.y + chooserBox.height <= footerBox.y + 12,
      "Floating footer's page selector opens above pagination"
    );
    await jumpPage.fill("50");
    await jumpPage.press("Enter");
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 5001", exact: true })
      .waitFor();
    assert.ok(page.url().includes("p.danbooru=50"));
    assert.equal(
      await listingPagination.locator(".page-count").innerText(),
      "Page 50"
    );
    assert.equal(
      await listingPagination.getByTitle("Next page").isDisabled(),
      true,
      "Provider hasMore=false disables Next without preventing page jumps"
    );
    assert.equal(await listingPagination.getByTitle("Last page").count(), 0);
    await listingPagination.getByTitle("First page").click();
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .waitFor();
    await chooseSource("Gelbooru");
    await gel.getByRole("alert").filter({ hasText: "60 seconds" }).waitFor();
    denied = false;
    await gel
      .getByRole("button", { name: "Retry source", exact: true })
      .click();
    await gel
      .getByRole("button", { name: "Inspect Gelbooru post 101", exact: true })
      .waitFor();
    const searches = requests.length;
    await gel
      .getByRole("button", { name: "Inspect Gelbooru post 101", exact: true })
      .click();
    await page.getByRole("dialog").waitFor();
    await page.reload();
    await page.getByRole("dialog").waitFor();
    assert.ok(
      requests.length > searches,
      "refresh did not reconstruct URL state"
    );
    await page
      .getByRole("dialog")
      .getByRole("button", { name: "Close", exact: true })
      .last()
      .click();

    await chooseSource("Danbooru");
    const input = page.getByLabel("Search tags (native source syntax)", {
      exact: true,
    });
    await input.fill("slow");
    await page
      .getByRole("button", { name: "Search selected sources", exact: true })
      .click();
    await page.waitForFunction(
      () => document.querySelectorAll('[aria-busy="true"]').length === 1
    );
    await input.fill("fast");
    await page
      .getByRole("button", { name: "Search selected sources", exact: true })
      .click();
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 900", exact: true })
      .waitFor();
    for (const item of delayed.splice(0)) {
      await item.route
        .fulfill({ json: result(item.source, item.query, item.number) })
        .catch(() => {});
    }
    assert.equal(
      await page.getByRole("button", { name: /post 800$/ }).count(),
      0,
      "late response replaced current results"
    );
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth + 1
    );
    assert.equal(overflow, false, "page overflow");

    await input.fill("gallery");
    await page
      .getByRole("button", { name: "Search selected sources", exact: true })
      .click();
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 112", exact: true })
      .waitFor();
    await dan.locator(".card-check").first().click({ trial: true });
    assert.equal(await gel.count(), 0, "unselected provider was mounted");
    if (process.env.STASH_BROWSER_SCREENSHOTS) {
      fs.mkdirSync(process.env.STASH_BROWSER_SCREENSHOTS, { recursive: true });
      await page.screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          `booru-${viewport.width}.png`
        ),
        fullPage: true,
      });
    }
    await input.fill("broken");
    await page
      .getByRole("button", { name: "Search selected sources", exact: true })
      .click();
    await dan.getByText(/Remote preview could not be loaded\./).waitFor();
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .click();
    await page
      .getByRole("dialog")
      .getByText(/Remote preview could not be loaded\./)
      .waitFor();
    assert.equal(
      await page
        .getByRole("dialog")
        .evaluate((element) => element.scrollWidth > window.innerWidth + 1),
      false,
      "inspection overflow"
    );
    await page.keyboard.press("Escape");
    // A download from an earlier session is still known after a reload, even
    // though its converted file no longer matches the site's MD5.
    rememberedDownloads["danbooru:101"] = [
      {
        id: "101",
        at: "2026-12-01T10:00:00Z",
        kind: "image",
        libraryID: "77",
        status: "library",
      },
    ];
    await page.evaluate(() => {
      for (const key of Object.keys(sessionStorage))
        if (key.startsWith("booru-download:")) sessionStorage.removeItem(key);
    });
    await page.reload();
    await dan.getByLabel("Downloaded", { exact: true }).waitFor();
    // Its preview is the library's copy, so the site's broken one is not used.
    const localPreview = (root, picture) =>
      root.locator(`img[src="image/77/${picture}"]`);
    await page.waitForFunction(
      () =>
        document.querySelector(
          'img[src="image/77/thumbnail?placeholder=false"]'
        )?.naturalWidth > 0
    );
    assert.equal(
      await dan.getByText(/Remote preview could not be loaded\./).count(),
      0
    );
    await dan.locator(".booru-post-downloaded.complete").waitFor();
    assert.equal(
      await dan
        .getByRole("link", { name: "In library · Image #77", exact: true })
        .getAttribute("href"),
      "/images/77"
    );
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .click();
    const rememberedDialog = page.getByRole("dialog");
    await rememberedDialog
      .getByRole("button", { name: "Download again", exact: true })
      .waitFor();
    await localPreview(rememberedDialog, "image").waitFor();
    if (process.env.STASH_BROWSER_SCREENSHOTS)
      await page.screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          `booru-remembered-dialog-${viewport.width}.png`
        ),
      });
    await page.keyboard.press("Escape");
    await rememberedDialog.waitFor({ state: "hidden" });
    if (process.env.STASH_BROWSER_SCREENSHOTS)
      await page.screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          `booru-remembered-${viewport.width}.png`
        ),
      });
    // A finished download marks its post without a new search.
    rememberedDownloads["danbooru:101"] = [];
    await page.reload();
    await dan
      .getByRole("button", { name: "Mark downloaded", exact: true })
      .waitFor();
    assert.equal(
      await dan.getByLabel("Downloaded", { exact: true }).count(),
      0
    );
    rememberedDownloads["danbooru:101"] = [
      { id: "101", kind: "image", libraryID: "42", status: "library" },
    ];
    await dan
      .getByRole("button", { name: "Download danbooru post 101", exact: true })
      .click();
    await dan.getByLabel("Downloaded", { exact: true }).waitFor();
    delete rememberedDownloads["danbooru:101"];
    await page.evaluate(() => {
      for (const key of Object.keys(sessionStorage))
        if (key.startsWith("booru-download:")) sessionStorage.removeItem(key);
    });
    await page.reload();
    // B02 states are independent, persisted and filtered only within this provider page.
    await dan
      .getByRole("button", { name: "Mark downloaded", exact: true })
      .click();
    await dan
      .getByLabel("Marked downloaded · manual", { exact: true })
      .waitFor();
    assert.equal(
      await gel
        .getByLabel("Marked downloaded · manual", { exact: true })
        .count(),
      0,
      "state leaked to the same ID on another provider"
    );
    await dan.getByRole("button", { name: "Ignore", exact: true }).click();
    await dan
      .getByText("All posts on this provider page are ignored.", {
        exact: false,
      })
      .waitFor();
    assert.equal(
      await dan
        .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
        .count(),
      0
    );
    assert.equal(
      await dan
        .locator(".booru-pagination .pagination")
        .getByTitle("Next page")
        .isEnabled(),
      true,
      "local filtering changed provider paging"
    );
    await dan
      .getByRole("button", { name: "Undo last review change", exact: true })
      .click();
    await dan
      .getByLabel("Marked downloaded · manual", { exact: true })
      .waitFor();
    await dan.getByRole("button", { name: "Ignore", exact: true }).click();
    await dan
      .getByText("All posts on this provider page are ignored.", {
        exact: false,
      })
      .waitFor();
    await setChecked(
      page.getByLabel("Show ignored posts", { exact: true }),
      true
    );
    await dan.getByLabel("Ignored", { exact: true }).waitFor();
    assert.ok(page.url().includes("ignored=1"));
    await page.reload();
    await dan.getByLabel("Ignored", { exact: true }).waitFor();
    await dan
      .getByLabel("Marked downloaded · manual", { exact: true })
      .waitFor();
    await dan.getByRole("button", { name: "Unignore", exact: true }).click();
    await dan.getByRole("button", { name: "Ignore", exact: true }).waitFor();
    await dan
      .getByRole("button", { name: "Clear manual mark", exact: true })
      .click();
    await dan
      .getByRole("button", { name: "Mark downloaded", exact: true })
      .waitFor();
    assert.equal(
      await dan
        .getByRole("link", { name: "In library · Image #42", exact: true })
        .getAttribute("href"),
      "/images/42"
    );
    assert.equal(
      await dan
        .getByRole("link", { name: "In library · Video #42", exact: true })
        .getAttribute("href"),
      "/scenes/42"
    );
    await chooseSource("Gelbooru");
    await gel
      .getByRole("button", { name: "Mark downloaded", exact: true })
      .click();
    await gel
      .getByLabel("Marked downloaded · manual", { exact: true })
      .waitFor();
    assert.equal(
      await gel.getByRole("link", { name: /In library/ }).count(),
      0,
      "manual marking fabricated a local link"
    );
    await chooseSource("Danbooru");
    await selectVisible();
    await dan
      .getByRole("button", { name: "Ignore selected", exact: true })
      .click();
    await dan.getByLabel("Ignored", { exact: true }).waitFor();
    await selectVisible();
    await setChecked(
      page.getByLabel("Show ignored posts", { exact: true }),
      false
    );
    await setChecked(
      page.getByLabel("Show ignored posts", { exact: true }),
      true
    );
    assert.equal(
      await dan
        .getByLabel("Select Danbooru post 101", { exact: true })
        .isChecked(),
      false,
      "hidden selections were resurrected by the filter"
    );
    await selectVisible();
    await dan
      .getByRole("button", { name: "Mark selected downloaded", exact: true })
      .click();
    await dan
      .getByLabel("Marked downloaded · manual", { exact: true })
      .waitFor();
    await dan
      .getByRole("button", { name: "Undo last review change", exact: true })
      .click();
    await dan
      .getByRole("button", { name: "Mark downloaded", exact: true })
      .waitFor();
    await dan.getByLabel("Ignored", { exact: true }).waitFor();
    await selectVisible();
    reviewConflict = true;
    await dan
      .getByRole("button", { name: "Unignore selected", exact: true })
      .click();
    await dan
      .getByRole("alert")
      .filter({ hasText: "Nothing was changed" })
      .waitFor();
    await dan.getByLabel("Ignored", { exact: true }).waitFor();
    assert.equal(
      await dan
        .getByRole("button", { name: "Unignore selected", exact: true })
        .isDisabled(),
      true,
      "stale review writes remained enabled"
    );
    await dan
      .getByRole("button", { name: "Reload review status", exact: true })
      .click();
    await dan
      .getByRole("button", { name: "Clear selection", exact: true })
      .click();
    await dan.getByRole("button", { name: "Unignore", exact: true }).click();
    await dan.getByRole("button", { name: "Ignore", exact: true }).waitFor();
    await setChecked(
      page.getByLabel("Show ignored posts", { exact: true }),
      false
    );
    const searchesBeforeFilter = requests.length;
    await setChecked(
      page.getByLabel("Show ignored posts", { exact: true }),
      true
    );
    await setChecked(
      page.getByLabel("Show ignored posts", { exact: true }),
      false
    );
    // Filled pages apply the ignored-post filter on the server, so changing
    // this switch must refetch once per state change (not reuse stale results).
    const filterRequests = requests.slice(searchesBeforeFilter);
    assert.deepEqual(
      filterRequests.map(({ source, query, page, fill, ignored }) => ({
        source,
        query,
        page,
        fill,
        ignored,
      })),
      [
        {
          source: "danbooru",
          query: "broken",
          page: 1,
          fill: "1",
          ignored: null,
        },
        {
          source: "danbooru",
          query: "broken",
          page: 1,
          fill: "1",
          ignored: "hide",
        },
      ],
      "review visibility switches must request matching filled pages"
    );
    await page.goto(`${baseURL}/booru?source=disabled&q=cat`);
    await page
      .getByRole("alert")
      .filter({ hasText: "no longer enabled" })
      .waitFor();
    const beforeInvalid = requests.length;
    await page.goto(`${baseURL}/booru?source=danbooru&q=cat&p.danbooru=-1`);
    await page.getByRole("alert").filter({ hasText: "Invalid page" }).waitFor();
    assert.equal(requests.length, beforeInvalid, "invalid URL searched");
    // An empty spaced search retried in tag format keeps the working query
    // for later pages and offers it for the search box.
    await page.goto(`${baseURL}/booru?source=danbooru&q=kaguya+shinomiya`);
    const rewriteNotice = dan.locator(".booru-query-rewrite");
    await rewriteNotice
      .filter({ hasText: "Showing results for “shinomiya_kaguya”" })
      .waitFor();
    assert.equal(
      await dan.getByText("No posts matched “kaguya shinomiya”.").count(),
      1,
      "rewrite notice must show once"
    );
    const beforeRewritePage = requests.length;
    await dan
      .locator(".booru-pagination")
      .last()
      .getByTitle("Next page")
      .click();
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 201", exact: true })
      .waitFor();
    assert.deepEqual(
      requests
        .slice(beforeRewritePage)
        .filter((item) => item.source === "danbooru")
        .map((item) => [item.query, item.page]),
      [["shinomiya_kaguya", 2]],
      "later pages must use the rewritten query"
    );
    await rewriteNotice.waitFor();
    await rewriteNotice
      .getByRole("button", { name: "Use this search" })
      .click();
    await page.waitForFunction(
      () => document.querySelector("#booru-query")?.value === "shinomiya_kaguya"
    );
    // A new page-1 search asks for the typed query again, in case it now
    // has results of its own.
    const beforeFreshSearch = requests.length;
    await page.goto(`${baseURL}/booru?source=danbooru&q=kaguya+shinomiya`);
    await rewriteNotice.waitFor();
    assert.deepEqual(
      requests
        .slice(beforeFreshSearch)
        .filter((item) => item.source === "danbooru")
        .map((item) => [item.query, item.page]),
      [["kaguya shinomiya", 1]],
      "page 1 must search the typed query again"
    );
    // Refresh restores the submitted provider page and separate unfinished form.
    await page.goto(
      `${baseURL}/booru?source=danbooru&q=landscape&p.danbooru=2`
    );
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 201", exact: true })
      .waitFor();
    await page
      .getByLabel("Search tags (native source syntax)", { exact: true })
      .fill("unfinished -blue");

    await page.reload();
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 201", exact: true })
      .waitFor();
    assert.equal(
      await page
        .getByLabel("Search tags (native source syntax)", { exact: true })
        .inputValue(),
      "unfinished -blue"
    );
    assert.equal(
      await sourceOption("Danbooru").getAttribute("aria-checked"),
      "true"
    );
    await page.goto(`${baseURL}/booru`);
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 201", exact: true })
      .waitFor();
    assert.ok(page.url().includes("p.danbooru=2"));
    assert.equal(
      await page
        .getByLabel("Search tags (native source syntax)", { exact: true })
        .inputValue(),
      "unfinished -blue"
    );
    // Post titles and upload times show on cards and in the inspector.
    await page.goto(`${baseURL}/booru?source=pawchive&q=dated`);
    const datedCard = page.locator(".booru-post").first();
    await datedCard.locator(".booru-post-date").waitFor();
    assert.equal(
      await datedCard.locator(".booru-post-title").textContent(),
      "Chapter 12 <b>bold</b>"
    );
    assert.equal(
      await datedCard.locator(".booru-post-date").getAttribute("datetime"),
      "2024-01-05T12:34:56Z"
    );
    assert.match(
      await datedCard.locator(".booru-post-date").getAttribute("title"),
      /^Posted /
    );
    await datedCard.locator(".booru-preview-button").click();
    const inspectionMeta = page.locator(
      ".booru-browser-inspection .booru-inspection-heading .booru-post-meta"
    );
    await inspectionMeta.waitFor();
    assert.match(await inspectionMeta.textContent(), /Chapter 12/);
    await page.keyboard.press("Escape");
    await inspectionMeta.waitFor({ state: "detached" });
    await page.goto(`${baseURL}/booru?source=gelbooru&q=dated`);
    const updatedDate = page.locator(".booru-post .booru-post-date").first();
    await updatedDate.waitFor();
    assert.match(await updatedDate.textContent(), /^Updated /);
    assert.equal(
      await page.locator(".booru-post .booru-post-title").count(),
      0
    );
    await page.goto(`${baseURL}/booru?source=danbooru&q=proxy-fail`);
    await dan.locator("img").first().waitFor();
    await page.waitForFunction(() => {
      const image = document.querySelector(".booru-post img");
      return (
        image?.src.startsWith("https://cdn.example.org/") &&
        image.naturalWidth > 0
      );
    });
    // Changing visibility from page two starts a fresh filtered sequence.
    const blockedQuery = `${baseURL}/booru?source=danbooru&q=blacklist-toggle`;
    const visibilityPageTwo = blockedQuery + "&p.danbooru=2";
    await page.goto(visibilityPageTwo);
    const blacklistToggle = page.getByRole("button", {
      name: "Hide blacklisted posts",
      exact: true,
    });
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 202", exact: true })
      .waitFor();
    assert.equal(await blacklistToggle.getAttribute("aria-pressed"), "true");
    assert.equal(
      await blacklistToggle.locator('svg[data-icon="slash"]').count(),
      1
    );
    assert.equal(await dan.locator(".booru-post").count(), 1);
    await blacklistToggle.click();
    await page.waitForURL(
      (url) => url.searchParams.get("blacklist") === "show"
    );
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .waitFor();
    assert.equal(await blacklistToggle.getAttribute("aria-pressed"), "false");
    assert.equal(await dan.locator(".booru-post").count(), 2);
    assert.equal(requests.at(-1).blacklist, "show");
    assert.equal(requests.at(-1).page, 1);
    await page.reload();
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .waitFor();
    assert.equal(await blacklistToggle.getAttribute("aria-pressed"), "false");
    await blacklistToggle.click();
    await page.waitForURL((url) => !url.searchParams.has("blacklist"));
    await dan
      .getByText("Skipped 1 blacklisted post while loading these results.", {
        exact: true,
      })
      .waitFor();
    assert.equal(await dan.locator(".booru-post").count(), 1);
    assert.equal(requests.at(-1).blacklist, null);

    await page.goto(visibilityPageTwo);
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 202", exact: true })
      .waitFor();
    await setChecked(
      page.getByLabel("Show ignored posts", { exact: true }),
      true
    );
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 102", exact: true })
      .waitFor();
    assert.equal(requests.at(-1).ignored, null);
    assert.equal(requests.at(-1).page, 1);

    await page.goto(`${baseURL}/booru?source=danbooru&q=bad&blacklist=invalid`);
    await page
      .getByRole("alert")
      .filter({ hasText: "Invalid blacklist filter" })
      .waitFor();
    // Sidebar filters, thumbnail hiding, chips and direct card actions remain
    // integrated with native paging, downloads and saved converter preferences.
    await page.goto(`${baseURL}/booru?source=danbooru&q=gallery`);
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 102", exact: true })
      .waitFor();
    assert.equal(
      await page.getByRole("button", { name: "Sort by", exact: true }).count(),
      1
    );
    await pickFilter("Sort by", "score_asc");
    await dan.locator(".booru-post").first().waitFor();
    assert.ok(page.url().includes("sort=score_asc"));
    assert.equal(
      await page
        .getByRole("button", { name: "Sort by", exact: true })
        .getAttribute("aria-expanded"),
      "false"
    );
    await pickFilter("Sort by", "");
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 102", exact: true })
      .waitFor();
    await pickFilter("Rating", "safe");
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 102", exact: true })
      .waitFor();
    assert.ok(page.url().includes("rating=safe"));
    const hideAIGenerated = page.getByRole("button", {
      name: "Hide AI-generated posts",
      exact: true,
    });
    assert.equal(await hideAIGenerated.getAttribute("aria-pressed"), "false");
    assert.equal(
      await hideAIGenerated.locator('svg[data-icon="slash"]').count(),
      0
    );
    assert.ok(
      !(await hideAIGenerated.getAttribute("class")).includes("active")
    );
    async function openGalleryPageTwo() {
      await listingPagination.getByTitle("Next page").click();
      await dan
        .getByRole("button", { name: "Inspect Danbooru post 201", exact: true })
        .waitFor();
      assert.equal(new URL(page.url()).searchParams.get("p.danbooru"), "2");
    }
    await openGalleryPageTwo();
    // The same search again from page 2 asks the site for page 1.
    const resubmitted = page.waitForRequest((request) =>
      new URL(request.url()).pathname.endsWith("/booru-browser/search")
    );
    await page
      .getByRole("button", { name: "Search selected sources", exact: true })
      .click();
    const resubmittedParams = new URL((await resubmitted).url()).searchParams;
    assert.equal(resubmittedParams.get("page"), "1");
    assert.equal(resubmittedParams.get("refresh"), "1");
    await openGalleryPageTwo();
    assert.equal(requests.at(-1).refresh, null);
    const requestsBeforeAI = requests.length;
    const waitForFilteredPage = (media, ai) =>
      page.waitForResponse((response) => {
        const url = new URL(response.url());
        return (
          url.pathname.endsWith("/booru-browser/search") &&
          url.searchParams.get("source") === "danbooru" &&
          url.searchParams.get("fill") === "1" &&
          url.searchParams.get("media") === media &&
          url.searchParams.get("ai") === ai
        );
      });
    let filteredResponse = waitForFilteredPage(null, "hide");
    await hideAIGenerated.click();
    assert.equal(
      new URL((await filteredResponse).url()).searchParams.get("page"),
      "1"
    );
    await page.waitForURL((url) => url.searchParams.get("ai") === "hide");
    assert.equal(await hideAIGenerated.getAttribute("aria-pressed"), "true");
    assert.equal(
      await hideAIGenerated.locator('svg[data-icon="slash"]').count(),
      1
    );
    assert.ok(
      !(await hideAIGenerated.getAttribute("class")).includes("active")
    );
    await dan
      .getByText("Showing 9 posts after the selected filters.", {
        exact: false,
      })
      .waitFor();
    assert.equal(await dan.locator(".booru-post").count(), 9);
    assert.ok(
      requests.length > requestsBeforeAI,
      "AI filtering requests a filled page from the server"
    );
    assert.equal(requests.at(-1).fill, "1");
    assert.equal(requests.at(-1).ai, "hide");
    // Ordinary searches may use the server's remembered results; Refresh
    // results and reloading the page ask the site again.
    assert.equal(requests.at(-1).refresh, null);
    const beforeRefresh = requests.length;
    const refreshRequest = page.waitForRequest((request) =>
      new URL(request.url()).pathname.endsWith("/booru-browser/search")
    );
    await page
      .getByRole("button", { name: "Refresh results", exact: true })
      .click();
    assert.equal(
      new URL((await refreshRequest).url()).searchParams.get("refresh"),
      "1"
    );
    await dan.locator(".booru-post").nth(8).waitFor();
    assert.equal(requests.length, beforeRefresh + 1);
    await page.reload();
    await dan
      .getByText("Showing 9 posts after the selected filters.", {
        exact: false,
      })
      .waitFor();
    assert.equal(await hideAIGenerated.getAttribute("aria-pressed"), "true");
    assert.equal(
      await hideAIGenerated.locator('svg[data-icon="slash"]').count(),
      1
    );
    assert.equal(requests.at(-1).refresh, "1");
    filteredResponse = waitForFilteredPage(null, null);
    await hideAIGenerated.click();
    await filteredResponse;
    await page.waitForURL((url) => !url.searchParams.has("ai"));
    await dan.locator(".booru-post").nth(11).waitFor();
    assert.equal(await hideAIGenerated.getAttribute("aria-pressed"), "false");
    assert.equal(
      await hideAIGenerated.locator('svg[data-icon="slash"]').count(),
      0
    );
    await openGalleryPageTwo();
    const searchesBeforeMedia = requests.length;
    filteredResponse = waitForFilteredPage("videos", null);
    await pickFilter("Media type", "videos");
    assert.equal(
      new URL((await filteredResponse).url()).searchParams.get("page"),
      "1"
    );
    await dan
      .getByText("Showing 4 posts after the selected filters.", {
        exact: false,
      })
      .waitFor();
    assert.equal(await dan.locator(".booru-post").count(), 4);
    filteredResponse = waitForFilteredPage("videos", "hide");
    await hideAIGenerated.click();
    await filteredResponse;
    await dan
      .getByText("Showing 3 posts after the selected filters.", {
        exact: false,
      })
      .waitFor();
    assert.equal(await dan.locator(".booru-post").count(), 3);
    filteredResponse = waitForFilteredPage("videos", null);
    await hideAIGenerated.click();
    await filteredResponse;
    await dan
      .getByText("Showing 4 posts after the selected filters.", {
        exact: false,
      })
      .waitFor();
    assert.ok(
      requests.length > searchesBeforeMedia,
      "Media filtering requests filled results from the server"
    );
    assert.equal(requests.at(-1).media, "videos");
    assert.equal(requests.at(-1).ai, null);
    assert.equal(
      await page
        .getByRole("button", { name: "Media type", exact: true })
        .getAttribute("class")
        .then((c) => c.includes("active")),
      false
    );
    filteredResponse = waitForFilteredPage("images", null);
    await pickFilter("Media type", "images");
    await filteredResponse;
    await dan
      .getByText("Showing 8 posts after the selected filters.", {
        exact: false,
      })
      .waitFor();
    assert.equal(await dan.locator(".booru-post").count(), 8);
    assert.equal(requests.at(-1).media, "images");
    filteredResponse = waitForFilteredPage("videos", null);
    await pickFilter("Media type", "videos");
    await filteredResponse;
    await setChecked(
      page.getByLabel("Show thumbnails", { exact: true }),
      false
    );
    assert.equal(await dan.locator(".booru-post img").count(), 0);
    await page.reload();
    await dan
      .getByText("Showing 4 posts after the selected filters.", {
        exact: false,
      })
      .waitFor();
    assert.equal(
      await page.getByLabel("Show thumbnails", { exact: true }).isChecked(),
      false
    );
    await setChecked(page.getByLabel("Show thumbnails", { exact: true }), true);
    filteredResponse = waitForFilteredPage(null, null);
    await pickFilter("Media type", "");
    await filteredResponse;
    await dan
      .getByRole("button", { name: "Download danbooru post 102", exact: true })
      .click();
    const card102 = dan.locator(".booru-post").filter({
      has: page.getByRole("button", {
        name: "Inspect Danbooru post 102",
        exact: true,
      }),
    });
    await card102
      .getByRole("link", { name: "Open in Stash", exact: true })
      .waitFor();
    assert.equal(downloadRequests.at(-1).destination, defaultDirectory);
    assert.equal(downloadRequests.at(-1).convert, defaultJXL);
    await pickFilter("Autocomplete", "database");
    await page
      .getByLabel("Search tags (native source syntax)", { exact: true })
      .fill("az");
    await page.getByRole("option", { name: /blue_hair/ }).waitFor();
    assert.equal(autocompleteRequests.at(-1).mode, "database");
    await page
      .getByLabel("Search tags (native source syntax)", { exact: true })
      .press("Escape");
    await pickFilter("Autocomplete", "live");

    await pickFilter("Rating", "");
    await page.waitForFunction(
      () => document.documentElement.scrollWidth <= window.innerWidth + 1
    );
    if (process.env.STASH_BROWSER_SCREENSHOTS)
      await page.screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          `booru-live-${viewport.width}.png`
        ),
        fullPage: true,
      });
    assert.equal(await page.locator(".booru-results-header").count(), 0);
    assert.ok(
      await page.locator(".filtered-list-toolbar .page-size-selector").count()
    );
    assert.equal(await page.locator(".pagination-index-container").count(), 0);
    assert.equal(await page.locator(".booru-review-toolbar").count(), 0);
    assert.equal(await page.locator(".booru-selected-sources").count(), 0);
    await page.getByRole("button", { name: "Wall view", exact: true }).click();
    await dan.locator(".booru-wall-item").first().waitFor();
    await dan
      .locator(".booru-wall-item .booru-post-caption .booru-rating")
      .first()
      .waitFor();
    assert.equal(
      await dan.locator(".booru-wall-item .booru-rating").count(),
      12,
      "Wall lost card ratings"
    );
    await page.locator(".zoom-slider").fill("2");
    await page.reload();
    await dan.locator(".booru-wall-item").first().waitFor();
    assert.equal(await page.locator(".zoom-slider").inputValue(), "2");
    await page.waitForFunction(() => {
      const img = document.querySelector(".booru-wall-item img");
      const box = img?.getBoundingClientRect();
      return (
        img?.complete &&
        img.naturalWidth > 0 &&
        box?.width > 1 &&
        box?.height > 1
      );
    });
    await dan
      .locator(".booru-wall-item img")
      .first()
      .evaluate((img) => img.decode());
    const wallCheck = dan
      .locator(".booru-wall-item")
      .first()
      .locator(".card-check");
    const wallBounds = await dan
      .locator(".booru-wall-item")
      .first()
      .boundingBox();
    const checkBounds = await wallCheck.boundingBox();
    assert.ok(
      checkBounds.y - wallBounds.y < 30,
      "wall checkbox left the top corner"
    );
    // The wall hides each post's overlays until the mouse is over the tile.
    const wallOverlayOpacity = (item) =>
      item.evaluate((element) =>
        [
          ".booru-post-caption",
          ".booru-core-tags",
          ".booru-card-actions",
          ".booru-review-actions",
          ".card-check",
        ].map((selector) =>
          Number(getComputedStyle(element.querySelector(selector)).opacity)
        )
      );
    const firstWallItem = dan.locator(".booru-wall-item").first();
    await page.mouse.move(0, 0);
    await page.waitForFunction(() =>
      [
        ...document.querySelectorAll(".booru-wall-item .booru-post-caption"),
      ].every((caption) => getComputedStyle(caption).opacity === "0")
    );
    assert.deepEqual(
      await wallOverlayOpacity(firstWallItem),
      [0, 0, 0, 0, 0],
      "wall view showed a post overlay without hovering"
    );
    // Touch on a device whose main pointer is a mouse reveals the checkboxes.
    // Mouse use alone (above) keeps them hidden.
    const touchWall = (pointerType) =>
      dan
        .locator(".booru-wall")
        .first()
        .dispatchEvent("pointerdown", { pointerType, bubbles: true });
    await touchWall("mouse");
    assert.equal((await wallOverlayOpacity(firstWallItem))[4], 0);
    if (viewport.width < 600) {
      await touchWall("touch");
      await page.waitForFunction(
        () =>
          getComputedStyle(
            document.querySelector(".booru-wall-item .card-check")
          ).opacity === "1"
      );
      assert.deepEqual(
        await wallOverlayOpacity(firstWallItem),
        [0, 0, 0, 0, 1],
        "touch did not reveal only the wall checkbox"
      );
    }
    await firstWallItem.hover({ position: { x: 5, y: 40 } });
    await page.waitForFunction(
      () =>
        getComputedStyle(
          document.querySelector(".booru-wall-item .booru-post-caption")
        ).opacity === "1"
    );
    assert.deepEqual(
      await wallOverlayOpacity(firstWallItem),
      [1, 1, 1, 1, 1],
      "hovering a wall post did not show its overlay"
    );
    // While selecting, every checkbox stays visible so more posts can be picked.
    await wallCheck.check();
    await page.mouse.move(0, 0);
    const secondCheck = dan
      .locator(".booru-wall-item")
      .nth(1)
      .locator(".card-check");
    await page.waitForFunction(
      () =>
        getComputedStyle(
          document.querySelectorAll(".booru-wall-item .card-check")[1]
        ).opacity === "1"
    );
    await secondCheck.check();
    assert.equal(
      await page
        .locator(".booru-selection-actions .selected-count")
        .innerText(),
      "2 selected"
    );
    await page.getByRole("button", { name: "Clear selection" }).click();
    // The selection bar closes and the wall moves up under the mouse.
    await page.mouse.move(0, 0);
    await page.waitForFunction(() =>
      [...document.querySelectorAll(".booru-wall-item .card-check")].every(
        (check) =>
          getComputedStyle(check).opacity ===
          (check.closest(".touch-used") ? "1" : "0")
      )
    );
    if (process.env.STASH_BROWSER_SCREENSHOTS)
      await page.screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          `booru-wall-${viewport.width}.png`
        ),
        fullPage: false,
      });
    await page.getByRole("button", { name: "Grid view", exact: true }).click();
    await page.locator(".zoom-slider").fill("0");
    const defaultTagCard = dan.locator(".booru-post").first();
    await defaultTagCard
      .getByRole("button", { name: /^Artists for post/ })
      .click();
    await page.waitForURL((url) => url.searchParams.get("q") === "artist_a");
    await dan.locator(".booru-post").first().waitFor();
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    assert.equal(
      await page
        .getByLabel("Search immediately when clicking tags", { exact: true })
        .isChecked(),
      true
    );
    await setChecked(
      page.getByLabel("Search immediately when clicking tags", { exact: true }),
      false
    );
    await page
      .getByRole("button", { name: "Back to posts", exact: true })
      .click();
    await page.goto(`${baseURL}/booru?source=danbooru&q=gallery`);
    const firstCard = dan.locator(".booru-post").first();
    await firstCard.getByRole("button", { name: /^Artists for post/ }).click();
    assert.equal(
      await page
        .getByLabel("Search tags (native source syntax)", { exact: true })
        .inputValue(),
      "artist_a"
    );
    await page
      .getByRole("button", { name: "Saved search filters", exact: true })
      .click();
    await page
      .getByLabel("Saved filter name", { exact: true })
      .fill("Artist filter");
    await page
      .getByRole("button", { name: "Save current search", exact: false })
      .click();
    await page
      .getByRole("button", { name: "Saved search filters", exact: true })
      .click();
    assert.equal(
      await firstCard.getByRole("button", { name: /^Favorite post/ }).count(),
      0
    );
    await firstCard
      .getByRole("button", { name: /^Characters for post/ })
      .click();
    const tagChooser = page
      .getByRole("dialog")
      .filter({ hasText: "Choose Characters" });
    await tagChooser
      .getByRole("button", { name: "character_b", exact: true })
      .click();
    assert.equal(
      await page
        .getByLabel("Search tags (native source syntax)", { exact: true })
        .inputValue(),
      "character_b"
    );
    await page.getByRole("button", { name: "Favorites", exact: true }).click();
    await page
      .getByRole("button", { name: "Browse account favorites", exact: true })
      .click();
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 777", exact: true })
      .waitFor();
    assert.ok(page.url().includes("favorites=1"));
    await blacklistToggle.click();
    await page.waitForURL(
      (url) => url.searchParams.get("blacklist") === "show"
    );
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 776", exact: true })
      .waitFor();
    assert.equal(await dan.locator(".booru-post").count(), 2);
    await blacklistToggle.click();
    await page.waitForURL((url) => !url.searchParams.has("blacklist"));
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 777", exact: true })
      .waitFor();
    assert.equal(await dan.locator(".booru-post").count(), 1);
    await input.fill("unfinished favorite draft");
    await page
      .getByRole("button", { name: "Saved search filters", exact: true })
      .click();
    await page
      .getByLabel("Saved filter name", { exact: true })
      .fill("Favorite filter");
    await page
      .getByRole("button", { name: "Save current search", exact: false })
      .click();
    await page
      .getByRole("button", { name: "Favorite filter", exact: true })
      .waitFor();
    assert.equal(
      new URLSearchParams(
        bookmarks.searches.find((f) => f.name === "Favorite filter").search
      ).get("q"),
      "",
      "unsubmitted draft invalidated account favorites filter"
    );
    await page
      .getByRole("button", { name: "Favorite filter", exact: true })
      .click();
    assert.equal(new URL(page.url()).searchParams.get("favorites"), "1");
    assert.equal(new URL(page.url()).searchParams.get("q"), "");
    await page
      .getByRole("button", { name: "Saved search filters", exact: true })
      .click();
    await page
      .getByRole("button", {
        name: "Delete search Favorite filter",
        exact: true,
      })
      .click();
    await page
      .getByRole("button", { name: "Favorite filter", exact: true })
      .waitFor({ state: "hidden" });
    await page
      .getByRole("button", { name: "Saved search filters", exact: true })
      .click();
    await page.reload();
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 777", exact: true })
      .waitFor();
    await page
      .getByRole("button", { name: "Saved search filters", exact: true })
      .click();
    await page
      .getByRole("button", { name: "Delete search Artist filter", exact: true })
      .waitFor();
    await page
      .getByRole("button", { name: "Artist filter", exact: true })
      .click();
    await dan.locator(".booru-post").first().waitFor();
    assert.equal(new URL(page.url()).searchParams.get("q"), "artist_a");
    await page
      .getByRole("button", { name: "Saved search filters", exact: true })
      .click();
    await page
      .getByRole("button", { name: "Delete search Artist filter", exact: true })
      .click();
    await page.getByText("No saved filters", { exact: true }).waitFor();
    await page
      .getByRole("button", { name: "Saved search filters", exact: true })
      .click();
    await page.goto(`${baseURL}/booru?source=danbooru`);
    await page
      .getByRole("button", { name: "Saved search filters", exact: true })
      .click();
    await page.getByLabel("Saved filter name", { exact: true }).fill("Recent");
    await page
      .getByRole("button", { name: "Save current search", exact: false })
      .click();
    await page.getByRole("button", { name: "Recent", exact: true }).click();
    await dan.locator(".booru-post").first().waitFor();
    assert.equal(new URL(page.url()).searchParams.get("q"), "");
    await page.reload();
    await dan.locator(".booru-post").first().waitFor();
    assert.equal(
      await page
        .getByLabel("Search tags (native source syntax)", { exact: true })
        .inputValue(),
      ""
    );
    // An explicit blank q= is still a submitted search: wait for its
    // asynchronous cards before restoring the saved scroll on reload.
    await page.goto(`${baseURL}/booru?source=danbooru&q=`);
    await dan.locator(".booru-post").nth(23).waitFor();
    await page.evaluate(() => window.scrollTo(0, 300));
    await page.waitForFunction(() => {
      const memory = JSON.parse(
        localStorage.getItem("booru-browser-state-v1") ?? "{}"
      );
      return window.scrollY > 150 && memory.scroll > 150;
    });
    const savedScroll = await page.evaluate(() => window.scrollY);
    holdBlankReload = true;
    const blankRequest = page.waitForRequest(
      (request) =>
        new URL(request.url()).pathname.endsWith("/booru-browser/search") &&
        new URL(request.url()).searchParams.get("q") === ""
    );
    await page.reload();
    await blankRequest;
    await page.waitForFunction(() =>
      document.querySelector('.booru-source[aria-busy="true"]')
    );
    assert.ok(heldBlankReload, "blank result was not held for reload");
    assert.equal(
      await dan.locator(".booru-post").count(),
      0,
      "blank listing was rendered before its response"
    );
    assert.equal(
      await page.evaluate(() => window.scrollY),
      0,
      "restored scroll before blank results finished loading"
    );
    await heldBlankReload.fulfill({ json: result("danbooru", "", 1) });
    heldBlankReload = undefined;
    await page.waitForFunction(
      (expected) => window.scrollY >= expected - 5,
      savedScroll
    );
    await page.goto(`${baseURL}/booru?source=danbooru&q=attachments`);
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .click();
    const attachmentPreview = page.getByRole("dialog");
    assert.equal(
      await attachmentPreview.locator("select#booru-asset").count(),
      0,
      "legacy media dropdown should be removed"
    );
    const mediaSections = attachmentPreview.locator(".booru-inspection-asset");
    assert.equal(await mediaSections.count(), 2);
    // Only one file is expanded at a time; the others are one-line rows.
    assert.equal(
      await mediaSections.nth(1).getAttribute("aria-expanded"),
      "false"
    );
    assert.equal(await mediaSections.nth(1).locator("img").count(), 0);
    await mediaSections
      .nth(1)
      .getByRole("button", { name: /Media 2 of 2/ })
      .click();
    assert.equal(
      await mediaSections.nth(1).getAttribute("aria-expanded"),
      "true"
    );
    assert.equal(
      await mediaSections.nth(0).getAttribute("aria-expanded"),
      "false"
    );
    await attachmentPreview
      .getByRole("region", { name: "Media 2 of 2" })
      .getByRole("button", { name: "Download to Stash", exact: true })
      .click({ trial: true });
    assert.equal(
      await mediaSections.nth(1).getByText("MD5:", { exact: false }).count(),
      0,
      "attachment must show its own metadata"
    );
    assert.equal(
      await mediaSections.nth(0).getByText("MD5:", { exact: false }).count(),
      1,
      "primary MD5 must not disappear when scrolling attachments"
    );
    const attachmentRequest = page.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/booru-browser/download")
    );
    await mediaSections.nth(1).focus();
    // Focus can scroll the media body while part of the primary remains above
    // the attachment. Its explicit keyboard target must win over scroll tracking.
    await attachmentPreview.locator(".modal-body").dispatchEvent("scroll");
    assert.ok(
      await mediaSections
        .nth(1)
        .evaluate((element) => element === document.activeElement)
    );
    await page.keyboard.press("e");
    assert.equal((await attachmentRequest).postDataJSON().key, "e".repeat(48));
    await mediaSections.nth(1).focus();
    await page.keyboard.press("ArrowRight");
    await attachmentPreview
      .getByText("Danbooru #102", { exact: true })
      .waitFor();
    assert.equal(await mediaSections.count(), 2);
    assert.equal(
      await attachmentPreview
        .locator(".modal-body")
        .evaluate((element) => element.scrollTop),
      0,
      "navigating posts must reset the media scroll position"
    );
    await attachmentPreview
      .getByRole("button", { name: /^(?:Retry download|Download) to Stash$/ })
      .first()
      .click({ trial: true });
    const nextPrimaryRequest = page.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/booru-browser/download")
    );
    await attachmentPreview
      .getByRole("button", { name: "Refresh previews", exact: true })
      .focus();
    await page.keyboard.press("e");
    assert.equal((await nextPrimaryRequest).postDataJSON().key, "f".repeat(48));
    await attachmentPreview
      .getByRole("button", {
        name: "Previous preview (Left arrow)",
        exact: true,
      })
      .click();
    await attachmentPreview
      .getByText("Danbooru #101", { exact: true })
      .waitFor();
    assert.equal(await mediaSections.count(), 2);
    assert.equal(
      await mediaSections.nth(0).getByText("MD5:", { exact: false }).count(),
      1
    );
    await attachmentPreview
      .locator(".modal-footer")
      .getByRole("button", { name: "Close", exact: true })
      .click();

    await page.goto(`${baseURL}/booru?source=danbooru&q=many-attachments`);
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .click();
    const longPreview = page.getByRole("dialog");
    const scrollingBody = longPreview.locator(".modal-body");
    const streamedMedia = longPreview.locator(".booru-inspection-asset");
    assert.ok(
      (await streamedMedia.count()) < 12,
      "gallery mounted every media file instead of loading incrementally"
    );
    // A long list shows the open file, the next and the last; "…" stands
    // for the rest and shows them all.
    assert.deepEqual(
      await longPreview
        .locator(".booru-inspection-asset:not(.d-none)")
        .evaluateAll((rows) => rows.map((row) => row.dataset.assetIndex)),
      ["0", "1", "11"]
    );
    await longPreview
      .getByRole("button", { name: "… 9 more files", exact: true })
      .click();
    for (const target of [6, 9, 12]) {
      await scrollingBody.evaluate((element) => {
        element.scrollTop = element.scrollHeight;
      });
      await page.waitForFunction(
        (expected) =>
          document.querySelectorAll(
            ".booru-browser-inspection .booru-inspection-asset"
          ).length >= expected,
        target
      );
    }
    assert.equal(await streamedMedia.count(), 12);
    assert.equal(
      await longPreview.locator(".booru-media-load-more").count(),
      0,
      "stream should stop loading when all files are present"
    );
    assert.equal(
      await longPreview.getByRole("region", { name: "Media 12 of 12" }).count(),
      1
    );
    assert.equal(
      await longPreview
        .getByRole("button", {
          name: /^(?:Retry download|Download) to Stash$/,
        })
        .count(),
      1,
      "only the expanded file shows its controls"
    );
    await longPreview
      .locator(".modal-footer")
      .getByRole("button", { name: "Close", exact: true })
      .click();
    // Keyboard selection: Up/Down move one highlighted target through the
    // group header and every media file, expanding it and mounting more as it
    // goes; E downloads the highlighted file. The large group can be collapsed.
    await page.goto(`${baseURL}/booru?source=danbooru&q=many-attachments`);
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .click();
    const keyed = page.getByRole("dialog");
    const keyedMedia = keyed.locator(".booru-inspection-asset");
    const mediaToggle = keyed.getByRole("button", {
      name: "12 media files",
      exact: true,
    });
    await mediaToggle.waitFor();
    assert.equal(await mediaToggle.getAttribute("aria-expanded"), "true");
    assert.ok(
      await mediaToggle.evaluate((element) =>
        element.classList.contains("booru-target-selected")
      ),
      "the group header starts selected"
    );
    const selectedTarget = () =>
      keyed
        .locator(".booru-target-selected")
        .evaluate((element) => element.dataset.booruTarget);
    const expectTarget = async (target, why) => {
      await page
        .waitForFunction(
          (expected) =>
            document.querySelector(".booru-target-selected")?.dataset
              .booruTarget === expected,
          target,
          { timeout: 3000 }
        )
        .catch(() => {});
      assert.equal(await selectedTarget(), target, why);
    };
    // Keys work straight after opening, before anything is clicked.
    await page.waitForFunction(() =>
      document.activeElement?.classList.contains("modal-content")
    );
    await page.keyboard.press("ArrowDown");
    await expectTarget("asset:0", "keys work as soon as the post opens");
    await page.keyboard.press("ArrowDown");
    await expectTarget("asset:1");
    // Moving on expands the new file and collapses the previous one.
    assert.equal(await keyedMedia.nth(1).getAttribute("aria-expanded"), "true");
    assert.equal(
      await keyedMedia.nth(0).getAttribute("aria-expanded"),
      "false"
    );
    assert.equal(
      await keyed
        .locator(".booru-inspection-asset[aria-expanded=true]")
        .count(),
      1
    );
    if (process.env.STASH_BROWSER_SCREENSHOTS)
      await page.screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          `booru-keyboard-${viewport.width}.png`
        ),
      });
    const keyedDownload = page.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/booru-browser/download")
    );
    await page.keyboard.press("e");
    assert.equal(
      (await keyedDownload).postDataJSON().key,
      (1).toString(16).padStart(48, "b"),
      "E downloads the highlighted media"
    );
    // E then Down at once: collapsing the file must not cancel its download,
    // and the result shows again when the file is reopened.
    const cancels = [];
    const countCancel = (request) => {
      if (
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/booru-browser/download") &&
        request.postDataJSON()?.cancel
      )
        cancels.push(request);
    };
    page.on("request", countCancel);
    delayNextDownload = true;
    const inFlight = page.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/booru-browser/download")
    );
    await page.keyboard.press("e");
    await page.keyboard.press("ArrowDown");
    await inFlight;
    await expectTarget("asset:2");
    await page.keyboard.press("ArrowUp");
    await expectTarget("asset:1");
    await keyedMedia
      .nth(1)
      .getByRole("link", { name: "Open in Stash", exact: true })
      .waitFor();
    // Down then E with no wait downloads the newly opened file.
    const immediate = page.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/booru-browser/download") &&
        !request.postDataJSON()?.cancel
    );
    await page.keyboard.press("ArrowDown");
    await page.keyboard.press("e");
    assert.equal(
      (await immediate).postDataJSON().key,
      (2).toString(16).padStart(48, "b"),
      "E right after Down downloads the newly opened file"
    );
    page.off("request", countCancel);
    assert.equal(cancels.length, 0, "collapsing never cancels a download");
    for (let press = 0; press < 5; press++) {
      if ((await selectedTarget()) === "asset:0") break;
      await page.keyboard.press("Shift+ArrowUp");
    }
    await expectTarget("asset:0", "Shift still moves the selection");
    for (let press = 0; press < 40; press++) {
      if ((await selectedTarget()) === "asset:11") break;
      await page.keyboard.press("ArrowDown");
      await page.waitForTimeout(50);
    }
    assert.equal(
      await selectedTarget(),
      "asset:11",
      "Down must reach media that was not mounted yet"
    );
    assert.equal(await keyedMedia.count(), 12);
    await mediaToggle.click();
    assert.equal(await mediaToggle.getAttribute("aria-expanded"), "false");
    assert.equal(
      await selectedTarget(),
      "media",
      "collapsing moves the selection to the header"
    );
    await keyed.locator(".booru-inspection-media").waitFor({ state: "hidden" });
    await mediaToggle.click();
    await keyed
      .locator(".booru-inspection-media")
      .waitFor({ state: "visible" });
    // Gallery view shows every media as wrapping rows of thumbnails in
    // place of the list; choosing one shows it in the list, opened,
    // selected and scrolled to, mounting it first if needed.
    const viewButton = (name) =>
      keyed
        .getByRole("group", { name: "Media view", exact: true })
        .getByRole("button", { name, exact: true });
    const thumbs = keyed.locator(".booru-media-gallery .booru-media-thumb");
    await viewButton("Gallery").click();
    assert.equal(
      await viewButton("Gallery").getAttribute("aria-pressed"),
      "true"
    );
    assert.equal(await thumbs.count(), 12);
    await keyed.locator(".booru-inspection-media").waitFor({ state: "hidden" });
    const grid = await keyed
      .locator(".booru-media-gallery")
      .evaluate((element) => ({
        rows: new Set(
          [...element.children].map((child) =>
            Math.round(child.getBoundingClientRect().top)
          )
        ).size,
        overflow: element.scrollWidth - element.clientWidth,
        right: element.getBoundingClientRect().right,
      }));
    assert.ok(grid.rows > 1, "the gallery wraps into rows");
    assert.ok(grid.overflow <= 1, "the gallery never scrolls sideways");
    assert.ok(grid.right <= viewport.width, "the gallery fits the viewport");
    await keyed
      .getByRole("button", { name: "Show media 7 of 12", exact: true })
      .click();
    await expectTarget("asset:6", "a thumbnail selects its media");
    assert.equal(await thumbs.count(), 0, "a thumbnail switches to the list");
    assert.equal(await viewButton("List").getAttribute("aria-pressed"), "true");
    assert.equal(await mediaToggle.getAttribute("aria-expanded"), "true");
    assert.equal(await keyedMedia.nth(6).getAttribute("aria-expanded"), "true");
    // In the middle of a long list: first, previous, open, next, last.
    assert.deepEqual(
      await keyed
        .locator(".booru-inspection-asset:not(.d-none)")
        .evaluateAll((rows) => rows.map((row) => row.dataset.assetIndex)),
      ["0", "5", "6", "7", "11"]
    );
    assert.equal(await keyed.locator(".booru-media-gap").count(), 2);
    await page.waitForFunction(() => {
      const body = document.querySelector(
        ".booru-browser-inspection .modal-body"
      );
      const media = document.querySelector('[data-asset-index="6"]');
      if (!body || !media) return false;
      const view = body.getBoundingClientRect();
      const box = media.getBoundingClientRect();
      return box.top < view.bottom && box.bottom > view.top;
    });
    // Q ignores the selected media, not the post, and moves to the next.
    const mediaWrites = [];
    const countMediaWrite = (request) => {
      if (
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/booru-browser/review/update")
      )
        mediaWrites.push(request.postDataJSON().changes[0]);
    };
    page.on("requestfinished", countMediaWrite);
    await page.keyboard.press("q");
    await expectTarget("asset:7", "Q moves on to the next media");
    for (let wait = 0; wait < 60 && mediaWrites.length < 1; wait++)
      await page.waitForTimeout(50);
    assert.deepEqual(
      mediaWrites.map(({ id, ignored }) => ({ id, ignored })),
      [{ id: `p${(6).toString(16).padStart(32, "a")}`, ignored: true }],
      "only the selected media is ignored"
    );
    await viewButton("Gallery").click();
    assert.ok(
      await thumbs
        .nth(6)
        .evaluate((element) => element.classList.contains("ignored")),
      "the gallery marks ignored media"
    );
    // In gallery view the thumbnails are the keyboard targets: Q ignores
    // the selected one and stays in the gallery.
    await expectTarget("asset:7");
    await page.keyboard.press("q");
    await expectTarget("asset:8", "Q in the gallery moves to the next media");
    for (let wait = 0; wait < 60 && mediaWrites.length < 2; wait++)
      await page.waitForTimeout(50);
    assert.equal(mediaWrites[1].id, `p${(7).toString(16).padStart(32, "a")}`);
    assert.equal(await thumbs.count(), 12, "Q keeps the gallery open");
    // E has no button to press on a thumbnail: it shows the file in the
    // list and downloads it there.
    const galleryDownload = page.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/booru-browser/download") &&
        !request.postDataJSON()?.cancel
    );
    await page.keyboard.press("e");
    assert.equal(
      (await galleryDownload).postDataJSON().key,
      (8).toString(16).padStart(48, "b"),
      "E in the gallery downloads the selected media"
    );
    assert.equal(await viewButton("List").getAttribute("aria-pressed"), "true");
    // The post's own file has its own key: ignoring it keeps the post.
    await viewButton("Gallery").click();
    await keyed
      .getByRole("button", { name: "Show media 1 of 12", exact: true })
      .click();
    await expectTarget("asset:0");
    await page.keyboard.press("q");
    for (let wait = 0; wait < 60 && mediaWrites.length < 3; wait++)
      await page.waitForTimeout(50);
    page.off("requestfinished", countMediaWrite);
    assert.match(mediaWrites[2].id, /^p[a-f0-9]{32}$/);
    assert.notEqual(mediaWrites[2].id, "101", "the post is not ignored");
    // Choosing a thumbnail shows the list for this post only: Gallery stays
    // the remembered view until the switch says otherwise.
    assert.equal(
      await page.evaluate(() => localStorage.getItem("booru-media-view")),
      "gallery"
    );
    await viewButton("List").click();
    assert.equal(
      await page.evaluate(() => localStorage.getItem("booru-media-view")),
      null
    );
    assert.ok(await keyed.isVisible(), "the post stays open");
    // Keys still work after focus drops to the page.
    await page.evaluate(() => document.activeElement?.blur());
    await page.keyboard.press("ArrowDown");
    await page.waitForFunction(
      () =>
        document.querySelector(".booru-target-selected")?.dataset
          .booruTarget !== "asset:1"
    );
    assert.ok(
      await page.evaluate(() =>
        document.activeElement?.closest(".booru-browser-inspection")
      ),
      "focus returns to the preview"
    );
    for (const key of [...review.keys()])
      if (mediaWrites.some((change) => key.endsWith(`:${change.id}`)))
        review.delete(key);
    await keyed
      .locator(".modal-footer")
      .getByRole("button", { name: "Close", exact: true })
      .click();
    await page.goto(`${baseURL}/booru?source=danbooru&q=zip-archive`);
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .click();
    const archiveDialog = page.getByRole("dialog");
    await archiveDialog
      .getByText("8 media files in archive", { exact: false })
      .waitFor();
    const archiveFiles = archiveDialog.locator(".booru-archive-file");
    assert.ok((await archiveFiles.count()) < 8, "archive preview was not lazy");
    for (const target of [6, 8]) {
      await archiveDialog.locator(".modal-body").evaluate((element) => {
        element.scrollTop = element.scrollHeight;
      });
      await page.waitForFunction(
        (expected) =>
          document.querySelectorAll(".booru-archive-file").length >= expected,
        target
      );
    }
    assert.equal(await archiveFiles.count(), 8);
    assert.equal(
      await archiveDialog.locator(".booru-archive-file img").count(),
      8
    );
    assert.equal(
      await archiveDialog
        .getByRole("button", { name: "Download to Stash" })
        .count(),
      8,
      "each extracted media file needs its own save action"
    );
    const archiveToggle = archiveDialog.getByRole("button", {
      name: "ZIP archive · 8 media files",
      exact: true,
    });
    assert.equal(await archiveToggle.getAttribute("aria-expanded"), "true");
    await archiveToggle.focus();
    await page.keyboard.press("ArrowDown");
    assert.ok(
      await archiveFiles
        .nth(0)
        .evaluate((element) =>
          element.classList.contains("booru-target-selected")
        ),
      "Down selects the first extracted file"
    );
    const archiveDownload = page.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/booru-browser/download")
    );
    await page.keyboard.press("e");
    assert.equal(
      (await archiveDownload).postDataJSON().archiveFile,
      0,
      "E downloads the highlighted archive file"
    );
    let archiveListings = 0;
    const countListing = (request) => {
      const url = new URL(request.url());
      if (url.pathname.endsWith("/archive") && !url.searchParams.has("file"))
        archiveListings++;
    };
    page.on("request", countListing);
    await archiveToggle.click();
    assert.equal(await archiveToggle.getAttribute("aria-expanded"), "false");
    await archiveFiles.first().waitFor({ state: "hidden" });
    assert.ok(
      await archiveToggle.evaluate((element) =>
        element.classList.contains("booru-target-selected")
      ),
      "collapsing the archive selects its header"
    );
    await archiveToggle.click();
    await archiveFiles.first().waitFor({ state: "visible" });
    page.off("request", countListing);
    assert.equal(archiveListings, 0, "collapsing must not refetch the archive");
    await archiveDialog
      .locator(".modal-footer")
      .getByRole("button", { name: "Close", exact: true })
      .click();
    // Once the site's file list expired, downloaded files come from the library.
    archiveExpired = true;
    rememberedDownloads["danbooru:101"] = [
      {
        id: "member",
        filename: "page-1.png",
        kind: "image",
        libraryID: "77",
        status: "library",
      },
    ];
    await page.goto(`${baseURL}/booru?source=danbooru&q=zip-archive`);
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .click();
    await archiveDialog
      .getByText("Preview expired", { exact: false })
      .waitFor();
    await archiveDialog.locator('img[src="image/77/image"]').waitFor();
    assert.equal(
      await archiveDialog
        .getByRole("link", { name: "page-1.png", exact: true })
        .getAttribute("href"),
      "/images/77"
    );
    archiveExpired = false;
    delete rememberedDownloads["danbooru:101"];
    await page.goto(`${baseURL}/booru?source=danbooru&q=gallery`);
    await dan.locator(".booru-post").first().waitFor();
    // Native controls and compact cards expose details only in inspection.
    assert.equal(
      await page
        .getByRole("button", { name: "Downloads & autocomplete", exact: true })
        .count(),
      0
    );
    assert.equal(await dan.locator(".booru-card-tags").count(), 0);
    assert.equal(
      await dan
        .getByRole("button", { name: "Ignore selected", exact: true })
        .count(),
      0
    );
    assert.equal(await dan.locator(".card-check").count(), 12);
    assert.equal(
      (await page.locator(".custom-switch input").count()) > 0,
      true
    );
    const inputBackground = await page
      .getByLabel("Search tags (native source syntax)")
      .evaluate((input) => getComputedStyle(input).backgroundColor);
    assert.notEqual(inputBackground, "rgb(255, 255, 255)");
    await setChecked(
      dan.getByLabel("Select Danbooru post 103", { exact: true }),
      true
    );
    await dan
      .locator(".selected-items-info")
      .getByText("1 selected", { exact: true })
      .waitFor();
    await dan
      .getByRole("button", { name: "Clear selection", exact: true })
      .click();
    assert.equal(await dan.locator(".selected-items-info").count(), 0);
    await page.locator(".page-size-selector select").selectOption("40");
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 112", exact: true })
      .waitFor();
    assert.equal(requests.at(-1).limit, 40);
    assert.ok(page.url().includes("limit=40"));
    await page.reload();
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 112", exact: true })
      .waitFor();
    assert.equal(
      await page.locator(".page-size-selector select").inputValue(),
      "40"
    );
    const pageSize = page.locator(".page-size-selector select");
    for (const size of ["60", "120", "250"]) {
      assert.equal(
        await pageSize.locator(`option[value="${size}"]`).count(),
        1
      );
    }
    await pageSize.selectOption("250");
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 112", exact: true })
      .waitFor();
    assert.equal(requests.at(-1).limit, 250);
    assert.equal(new URL(page.url()).searchParams.get("limit"), "250");
    await pageSize.selectOption("40");
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 112", exact: true })
      .waitFor();
    assert.equal(
      motionRequests.length,
      0,
      "browsing loaded animated originals"
    );
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .click();
    const preview = page.getByRole("dialog");
    await page.waitForFunction(() =>
      document.activeElement?.classList.contains("modal-content")
    );
    const previewURL = page.url();
    await preview
      .getByRole("button", { name: "Tag artist_a", exact: true })
      .click();
    await preview
      .getByRole("menuitem", { name: "Connect Artist", exact: true })
      .click();
    const connectDialog = page.getByRole("dialog", {
      name: "Connect Artist",
      exact: true,
    });
    await connectDialog
      .getByRole("button", { name: "Connect to Artist A", exact: true })
      .waitFor();
    assert.equal(page.url(), previewURL, "Connecting retains the preview URL");
    await connectDialog.getByLabel("Find an existing Artist").focus();
    await page.keyboard.press("ArrowRight");
    assert.equal(
      await page.locator(".booru-browser-inspection .modal-title").innerText(),
      "Danbooru #101"
    );
    if (process.env.STASH_BROWSER_SCREENSHOTS) {
      fs.mkdirSync(process.env.STASH_BROWSER_SCREENSHOTS, { recursive: true });
      await page.screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          `contextual-connection-${viewport.width}.png`
        ),
      });
    }
    await page.keyboard.press("Escape");
    await connectDialog.waitFor({ state: "detached" });
    await page.waitForFunction(() =>
      document.activeElement?.classList.contains("modal-content")
    );
    assert.equal(
      identityWrites.filter((write) => write.action !== "observe").length,
      0,
      "Cancel creates no entity or connection"
    );
    // An uncategorised tag (Paheal sends no categories) can be connected as
    // any kind; a categorised plain tag keeps its menu.
    const metaTag = preview.getByRole("button", {
      name: "Tag ai_generated",
      exact: true,
    });
    await metaTag.click();
    await preview
      .getByRole("menuitem", { name: "Add to search", exact: true })
      .waitFor();
    assert.equal(
      await preview.getByRole("menuitem", { name: /^Connect/ }).count(),
      0,
      "a meta tag offers no Connect"
    );
    await metaTag.click();
    const plainTag = preview.getByRole("button", {
      name: "Tag untyped_tag",
      exact: true,
    });
    await plainTag.click();
    for (const kind of ["Character", "Artist", "Copyright"])
      await preview
        .getByRole("menuitem", { name: `Connect as ${kind}`, exact: true })
        .waitFor();
    await plainTag.click();
    await preview
      .getByRole("menuitem", { name: "Connect as Character", exact: true })
      .waitFor({ state: "hidden" });
    await page.locator(".booru-browser-inspection .modal-content").focus();
    await page.keyboard.press("ArrowRight");
    await preview.getByText("Danbooru #102", { exact: true }).waitFor();
    await page.keyboard.press("ArrowLeft");
    await preview.getByText("Danbooru #101", { exact: true }).waitFor();
    await preview
      .getByRole("button", {
        name: "Previous preview (Left arrow)",
        exact: true,
      })
      .waitFor();
    assert.equal(
      await preview
        .getByRole("button", {
          name: "Previous preview (Left arrow)",
          exact: true,
        })
        .isDisabled(),
      true
    );
    await preview
      .getByRole("button", { name: "Play animated preview", exact: true })
      .click();
    await page.waitForFunction(() => {
      const video = document.querySelector(".booru-browser-inspection video");
      return video?.readyState >= 2 && video.videoWidth === 64 && !video.paused;
    });
    assert.equal(motionRequests.length, 1);
    assert.equal(
      new URL(motionRequests[0]).searchParams.get("key"),
      "101".padStart(48, "a")
    );
    // Native player arrows must retain their playback behavior.
    await preview.locator("video").focus();
    await page.keyboard.press("ArrowRight");
    await preview.getByText("Danbooru #101", { exact: true }).waitFor();
    await preview
      .getByRole("button", { name: "Next preview (Right arrow)", exact: true })
      .focus();
    await page.keyboard.press("ArrowRight");
    await preview.getByText("Danbooru #102", { exact: true }).waitFor();
    await preview
      .locator("video")
      .waitFor({ state: "detached", timeout: 3000 });
    motionKind = "gif";
    await preview
      .getByRole("button", { name: "Play animated preview", exact: true })
      .click();
    await page.waitForFunction(() => {
      const image = document.querySelector(".booru-motion-preview img");
      return image?.complete && image.naturalWidth === 8;
    });
    assert.equal(
      new URL(motionRequests.at(-1)).searchParams.get("key"),
      "102".padStart(48, "a")
    );
    await preview
      .getByRole("button", { name: "Stop animated preview", exact: true })
      .click();
    assert.equal(await preview.locator('img[src*="kind=motion"]').count(), 0);
    await preview
      .getByRole("button", { name: "Next preview (Right arrow)", exact: true })
      .focus();
    await page.keyboard.press("ArrowRight");
    await preview.getByText("Danbooru #103", { exact: true }).waitFor();
    // Focus on the post's media is removed with the post: keys keep working
    // across post switches without refocusing anything.
    await preview.locator(".booru-inspection-asset").first().focus();
    await page.keyboard.press("ArrowLeft");
    await preview.getByText("Danbooru #102", { exact: true }).waitFor();
    await page.keyboard.press("ArrowRight");
    await preview.getByText("Danbooru #103", { exact: true }).waitFor();
    assert.ok(
      await page.evaluate(() =>
        document.activeElement?.closest(".booru-browser-inspection")
      ),
      "focus stays in the preview after switching posts"
    );
    const keyboardDownload = page.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/booru-browser/download")
    );
    await preview
      .getByRole("button", { name: "Download to Stash", exact: true })
      .waitFor({ state: "visible" });
    await preview
      .getByRole("button", { name: "Download to Stash", exact: true })
      .click({ trial: true });
    await preview
      .getByRole("button", { name: "Next preview (Right arrow)", exact: true })
      .focus();
    await page.keyboard.press("e");
    const keyboardPayload = (await keyboardDownload).postDataJSON();
    assert.equal(keyboardPayload.destination, defaultDirectory);
    assert.equal(keyboardPayload.key, "103".padStart(48, "a"));
    const keyboardIgnore = page.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/booru-browser/review/update")
    );
    await preview
      .getByRole("button", { name: "Ignore post (Q)", exact: true })
      .click({ trial: true });
    await preview
      .getByRole("button", { name: "Next preview (Right arrow)", exact: true })
      .focus();
    slowReviewWrites = true;
    await page.keyboard.press("q");
    const ignored = (await keyboardIgnore).postDataJSON().changes[0];
    assert.equal(ignored.ignored, true);
    assert.equal(ignored.id, "103");
    // Ignoring hides the post at once and moves to the next one.
    await preview.getByText("Danbooru #104", { exact: true }).waitFor();
    await preview
      .getByRole("button", { name: "Next preview (Right arrow)", exact: true })
      .focus();
    // ← right away (the write is still pending) skips the ignored post.
    await page.keyboard.press("ArrowLeft");
    await preview.getByText("Danbooru #102", { exact: true }).waitFor();
    slowReviewWrites = false;
    await page.keyboard.press("ArrowRight");
    await preview.getByText("Danbooru #104", { exact: true }).waitFor();
    // Q twice in a row ignores two posts: the second press waits for the
    // first review write instead of being dropped. Writes are counted once
    // answered, so the later reset sees their final state.
    await (await (await keyboardIgnore).response())?.finished();
    const ignoreWrites = [];
    const countIgnore = (request) => {
      if (
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/booru-browser/review/update")
      )
        ignoreWrites.push(request.postDataJSON().changes[0]);
    };
    page.on("requestfinished", countIgnore);
    slowReviewWrites = true;
    await page.keyboard.press("q");
    await page.keyboard.press("q");
    for (let wait = 0; wait < 120 && ignoreWrites.length < 2; wait++)
      await page.waitForTimeout(50);
    page.off("requestfinished", countIgnore);
    slowReviewWrites = false;
    assert.equal(ignoreWrites.length, 2, "both Q presses ignore a post");
    assert.equal(ignoreWrites[0].id, "104");
    assert.notEqual(ignoreWrites[1].id, "104");
    assert.ok(ignoreWrites.every((change) => change.ignored === true));
    // Later steps use these posts unignored.
    for (const key of [...review.keys()])
      if (ignoreWrites.some((change) => key.endsWith(`:${change.id}`)))
        review.delete(key);
    await page.keyboard.press("Escape");
    await preview.waitFor({ state: "hidden" });
    motionKind = "webm";

    await page.evaluate(() => sessionStorage.clear());
    // Saving preferences invalidates shared requests; a late old response must
    // not restore the old path/conversion flag on mounted download cards.
    holdNextPreferences = true;
    await page.goto(`${baseURL}/booru?source=danbooru&q=gallery`);
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 105", exact: true })
      .waitFor();
    const editorPreferencesRequested = new Promise((resolve) => {
      onHeldEditorPreferences = resolve;
    });
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    const editorPreferences = await editorPreferencesRequested;
    assert.equal(
      await page
        .getByLabel("Default Stash download folder", { exact: true })
        .isDisabled(),
      true
    );
    assert.equal(
      await page
        .getByRole("button", { name: "Choose default folder", exact: true })
        .isDisabled(),
      true
    );
    await editorPreferences.route.fulfill({ json: editorPreferences.json });
    await page
      .getByLabel("Default Stash download folder", { exact: true })
      .fill("/library/custom");
    await setChecked(
      page.getByLabel("Convert new downloads using Media converter defaults"),
      false
    );
    await page
      .getByRole("button", { name: "Save download settings", exact: true })
      .click();
    await page.getByText("Download settings saved.", { exact: true }).waitFor();
    assert.equal(defaultDirectory, "/library/custom");
    assert.equal(filenameTemplate, "%artist%/%md5%.%ext%");
    assert.equal(defaultJXL, false);
    assert.ok(heldPreferences, "card preferences request was not held");
    await heldPreferences.route.fulfill({ json: heldPreferences.json });
    heldPreferences = undefined;
    await page.evaluate(
      () =>
        new Promise((resolve) =>
          requestAnimationFrame(() => requestAnimationFrame(resolve))
        )
    );
    await page
      .getByRole("button", { name: "Back to posts", exact: true })
      .click();
    const cardDownloadRequest = page.waitForRequest(
      (request) =>
        request.method() === "POST" &&
        new URL(request.url()).pathname.endsWith("/booru-browser/download")
    );
    await dan
      .getByRole("button", { name: "Download danbooru post 105", exact: true })
      .click();
    const cardPayload = (await cardDownloadRequest).postDataJSON();
    assert.equal(cardPayload.destination, "/library/custom");
    assert.equal(cardPayload.convert, false);
    // The browser now selects exactly one site, including legacy URLs.
    await page.goto(
      `${baseURL}/booru?source=danbooru&source=gelbooru&q=gallery`
    );
    await dan.locator(".booru-post").first().waitFor();
    assert.equal(await gel.count(), 0);
    await page.getByRole("button", { name: "Source", exact: true }).click();
    assert.equal(
      await page.locator(".booru-source-selector .booru-source-icon").count(),
      6
    );
    assert.equal(
      await page
        .locator('.booru-source-selector input[type="checkbox"]')
        .count(),
      0
    );
    await page.locator(".booru-heading h2").click();
    const beforeSettingsURL = page.url();
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    assert.equal(new URL(page.url()).pathname, "/booru/settings");
    await page.reload();
    await page
      .getByRole("region", { name: "Booru settings", exact: true })
      .waitFor();
    // The Following setting is offered here too and is off by default.
    const markSeen = page.getByLabel("Mark followed posts seen once shown", {
      exact: true,
    });
    await page.waitForFunction(
      () =>
        document.querySelector("#booru-mark-seen-on-view")?.disabled === false
    );
    assert.equal(await markSeen.isChecked(), false);
    assert.equal(seenBatches.length, 0, "nothing is marked while it is off");
    await setChecked(markSeen, true);
    await page.waitForFunction(
      () => document.querySelector("#booru-mark-seen-on-view")?.checked === true
    );
    assert.equal(markSeenOnView, true);
    await page.goBack();
    await dan.locator(".booru-post").first().waitFor();
    assert.equal(page.url(), beforeSettingsURL);
    for (let i = 0; i < 50 && !seenBatches.length; i++)
      await page.waitForTimeout(100);
    assert.equal(seenBatches.at(-1)?.seen, true);
    assert.ok(seenBatches.at(-1).instance, "posts are named by their site");
    assert.ok(seenBatches.at(-1).postIDs.length > 0);
    // Turn it back off for the rest of the run.
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    // The switch waits for the saved setting before it can be changed.
    await page.waitForFunction(
      () => document.querySelector("#booru-mark-seen-on-view")?.checked === true
    );
    await setChecked(markSeen, false);
    await page.waitForFunction(
      () =>
        document.querySelector("#booru-mark-seen-on-view")?.checked === false
    );
    await page.goBack();
    await dan.locator(".booru-post").first().waitFor();
    const refinedInput = page.getByLabel("Search tags (native source syntax)", {
      exact: true,
    });
    // Enter searches typed text; only an explicit Down+Enter accepts a suggestion.
    await pickFilter("Autocomplete", "live");
    await refinedInput.fill("az");
    await page.getByRole("option", { name: /blue_hair/ }).waitFor();
    await refinedInput.press("Enter");
    await dan.locator(".booru-post").first().waitFor();
    assert.equal(new URL(page.url()).searchParams.get("q"), "az");
    assert.equal(await refinedInput.inputValue(), "az");
    assert.equal(
      await page.getByRole("listbox", { name: "Tag suggestions" }).count(),
      0
    );
    await refinedInput.fill("blue_hair");
    await page.waitForFunction(
      () =>
        document
          .querySelector("#booru-query")
          ?.getAttribute("aria-expanded") === "false"
    );
    await page.waitForResponse(
      (r) =>
        new URL(r.url()).pathname.endsWith("/autocomplete") &&
        new URL(r.url()).searchParams.get("q") === "blue_hair"
    );
    assert.equal(
      await page.getByRole("listbox", { name: "Tag suggestions" }).count(),
      0
    );
    await refinedInput.fill("az");
    await page.getByRole("option", { name: /blue_hair/ }).waitFor();
    const beforeComplete = requests.length;
    await refinedInput.press("ArrowDown");
    await refinedInput.press("Enter");
    assert.equal(await refinedInput.inputValue(), "blue_hair");
    assert.equal(requests.length, beforeComplete);
    // A completed tag can suppress a redundant autocomplete request.
    // Check late delivery when present without requiring an optional request.
    const pendingLateAutocomplete = page
      .waitForRequest(
        (r) =>
          new URL(r.url()).pathname.endsWith("/autocomplete") &&
          new URL(r.url()).searchParams.get("q") === "late",
        { timeout: 2000 }
      )
      .catch(() => undefined);
    await refinedInput.fill("late");
    await pendingLateAutocomplete;
    // What the server already knows shows while the site has not answered.
    await page.getByRole("option", { name: /late_known/ }).waitFor();
    await refinedInput.press("Enter");
    for (const route of lateCompletions.splice(0))
      await route
        .fulfill({
          json: {
            suggestions: [
              { name: "late_result", category: "general", count: 1 },
            ],
            mode: "live",
          },
        })
        .catch(() => {});
    assert.equal(new URL(page.url()).searchParams.get("q"), "late");
    assert.equal(
      await page.getByRole("listbox", { name: "Tag suggestions" }).count(),
      0
    );
    // Posts show before their tag types are known; the types follow.
    await refinedInput.fill("typed-later");
    await refinedInput.press("Enter");
    await page
      .locator("h5", { hasText: /^artist$/i })
      .first()
      .waitFor({ state: "attached" });
    assert.equal(tagTypeRequests.length, 1);
    assert.deepEqual(tagTypeRequests[0].posts[0].tags, [
      "untyped_tag",
      "still_unknown",
    ]);
    // Every rating has its own color; Sensitive remains distinct from General.
    await pickFilter("Rating", "sensitive");
    await dan.locator(".booru-post").first().waitFor();
    assert.equal(new URL(page.url()).searchParams.get("rating"), "sensitive");
    assert.ok(
      await page
        .getByRole("button", { name: "Rating", exact: true })
        .evaluate((el) => el.classList.contains("rating-sensitive"))
    );
    await pickFilter("Rating", "");
    await page.getByRole("button", { name: "Grid view", exact: true }).click();
    const size = page.getByRole("slider", {
      name: "Thumbnail size",
      exact: true,
    });
    await size.focus();
    await size.press("Home");
    const smallHeight = await dan
      .locator(".booru-preview-button")
      .first()
      .evaluate((el) => el.getBoundingClientRect().height);
    await size.press("End");
    const largeHeight = await dan
      .locator(".booru-preview-button")
      .first()
      .evaluate((el) => el.getBoundingClientRect().height);
    assert.ok(
      largeHeight > smallHeight + 150,
      `zoom did not grow previews: ${smallHeight} -> ${largeHeight}`
    );
    // Reorder any second source without depending on configuration overlay order.
    await page.getByRole("button", { name: "Source", exact: true }).click();
    const movingName = await page
      .locator(".booru-source-option")
      .nth(1)
      .getByRole("menuitemradio")
      .getAttribute("aria-label");
    const sourceRows = page.locator(".booru-source-option");
    const firstSource = () =>
      sourceRows.first().getByRole("menuitemradio").getAttribute("aria-label");
    const originalFirst = await firstSource();
    const sourceButton = page.getByRole("button", {
      name: "Source",
      exact: true,
    });
    const chosenSource = await sourceButton.innerText();
    await dragReorder(
      page,
      sourceRows.nth(1).locator(".reorder-handle"),
      sourceRows.first(),
      {
        touch: viewport.width < 500,
        shot: process.env.STASH_BROWSER_SCREENSHOTS
          ? path.join(
              process.env.STASH_BROWSER_SCREENSHOTS,
              `booru-source-order-${viewport.width}.png`
            )
          : undefined,
      }
    );
    assert.equal(await firstSource(), movingName);
    // Escape leaves the order, the open menu and the chosen source alone, and
    // so does a mouse drag of the option itself.
    await dragReorder(
      page,
      sourceRows.nth(1).getByRole("menuitemradio"),
      sourceRows.first(),
      { cancel: true }
    );
    assert.equal(await firstSource(), movingName);
    await dragReorder(
      page,
      sourceRows.nth(1).getByRole("menuitemradio"),
      sourceRows.first()
    );
    assert.equal(await firstSource(), originalFirst);
    assert.equal(await sourceButton.getAttribute("aria-expanded"), "true");
    assert.equal(await sourceButton.innerText(), chosenSource);
    await page
      .getByRole("button", {
        name: `Drag ${movingName} to reorder`,
        exact: true,
      })
      .press("ArrowUp");
    assert.equal(await firstSource(), movingName);
    await page.locator(".booru-heading h2").click();
    assert.equal(
      await page
        .getByRole("button", { name: "Source", exact: true })
        .getAttribute("aria-expanded"),
      "false"
    );
    await page.reload();
    await page.getByRole("button", { name: "Source", exact: true }).click();
    assert.equal(
      await page
        .locator(".booru-source-option")
        .first()
        .getByRole("menuitemradio")
        .getAttribute("aria-label"),
      movingName
    );
    await sourceOption("Danbooru").click();
    assert.equal(
      await page
        .getByRole("button", { name: "Source", exact: true })
        .getAttribute("class")
        .then((c) => c.includes("active")),
      false
    );
    await page.goto(`${baseURL}/booru?source=danbooru&q=gallery`);
    const selectionCards = dan.locator(".booru-post");
    await selectionCards.nth(0).locator(".card-check").check();
    await selectionCards.nth(1).locator(".booru-preview-button").click();
    await selectionCards.nth(2).locator(".booru-post-caption .btn").click();
    const downloadsBeforeSelect = downloadRequests.length;
    await selectionCards
      .nth(3)
      .getByRole("button", { name: /^Download danbooru post/ })
      .click();
    assert.equal(await dan.locator(".card-check:checked").count(), 4);
    assert.equal(downloadRequests.length, downloadsBeforeSelect);
    assert.equal(await page.getByRole("dialog").count(), 0);
    await selectionCards.nth(1).locator(".booru-preview-button").click();
    assert.equal(await dan.locator(".card-check:checked").count(), 3);
    await dan
      .getByRole("button", { name: "Clear selection", exact: true })
      .click();
    await selectionCards.nth(1).locator(".booru-preview-button").click();
    await page.getByRole("dialog").waitFor();
    await page.keyboard.press("Escape");
    await refinedInput.fill("");
    await refinedInput.press("Enter");
    await dan.locator(".booru-post").first().waitFor();
    assert.equal(new URL(page.url()).searchParams.get("q"), "");
    // Core taxonomy actions and compact native metadata in inspection.
    await page.goto(`${baseURL}/booru?source=danbooru&q=details`);
    const detailsCard = dan.locator(".booru-post").first();
    await detailsCard
      .getByRole("button", { name: "Artists for post 107", exact: true })
      .click();
    const coreChooser = page
      .getByRole("dialog")
      .filter({ hasText: "Choose Artists" });
    await coreChooser
      .getByRole("button", { name: "artist_b", exact: true })
      .click();
    assert.equal(await refinedInput.inputValue(), "artist_b");
    assert.equal(
      new URL(page.url()).searchParams.get("q"),
      "details",
      "disabled tag setting still searched"
    );
    await detailsCard
      .getByRole("button", { name: "Copyrights for post 107", exact: true })
      .click();
    assert.equal(await refinedInput.inputValue(), "series_a");
    await detailsCard
      .getByRole("button", { name: "Inspect Danbooru post 107", exact: true })
      .click();
    const detailPreview = page.getByRole("dialog");
    await page.waitForFunction(() =>
      document.activeElement?.classList.contains("modal-content")
    );
    await detailPreview
      .getByText("8K (4083 × 4672)", { exact: true })
      .waitFor();
    await detailPreview.getByText("889 KiB", { exact: true }).waitFor();
    await detailPreview.getByText("JXL", { exact: true }).waitFor();
    await detailPreview
      .locator(".booru-hash")
      .getByText("No indexed primary-file MD5 match", { exact: true })
      .waitFor();
    assert.equal(
      await detailPreview
        .getByText("Download into Stash", { exact: true })
        .count(),
      0
    );
    assert.equal(
      await detailPreview
        .getByText(/Uses the converter.s saved format/)
        .count(),
      0
    );
    assert.equal(await detailPreview.getByText(/Default folder:/).count(), 0);
    assert.equal(
      await detailPreview.locator(".booru-tag.tag-artist").count(),
      2
    );
    if (process.env.STASH_BROWSER_SCREENSHOTS) {
      await detailPreview
        .locator(".booru-file-details")
        .scrollIntoViewIfNeeded();
      await page.screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          `booru-inspection-${viewport.width}.png`
        ),
      });
    }
    const reviewWritesBeforeTag = reviewWrites.length;
    await detailPreview
      .getByRole("button", { name: "Tag artist_a", exact: true })
      .click();
    await page.keyboard.press("ArrowDown");
    assert.equal(
      reviewWrites.length,
      reviewWritesBeforeTag,
      "tag menu navigation ignored the post"
    );
    await detailPreview
      .getByRole("menuitem", { name: "Add to search", exact: true })
      .click();
    await detailPreview.waitFor({ state: "hidden" });
    assert.equal(await refinedInput.inputValue(), "series_a artist_a");
    await detailsCard
      .getByRole("button", { name: "Inspect Danbooru post 107", exact: true })
      .click();
    await detailPreview
      .getByRole("button", { name: "Tag series_a", exact: true })
      .click();
    await detailPreview
      .getByRole("menuitem", { name: "Replace search", exact: true })
      .click();
    await detailPreview.waitFor({ state: "hidden" });
    assert.equal(await refinedInput.inputValue(), "series_a");
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    await setChecked(
      page.getByLabel("Search immediately when clicking tags", { exact: true }),
      true
    );
    await page
      .getByRole("button", { name: "Back to posts", exact: true })
      .click();
    await page.goto(`${baseURL}/booru?source=danbooru&q=details`);
    await refinedInput.fill("details");
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 107", exact: true })
      .click();
    await page
      .getByRole("dialog")
      .getByRole("button", { name: "Tag artist_a", exact: true })
      .click();
    await page
      .getByRole("dialog")
      .getByRole("menuitem", { name: "Add to search", exact: true })
      .click();
    await page.waitForURL(
      (url) => url.searchParams.get("q") === "details artist_a"
    );
    await page.getByRole("dialog").waitFor({ state: "hidden" });
    await dan.locator(".booru-post").first().waitFor();
    await dan
      .locator(".booru-post")
      .first()
      .getByRole("button", { name: /^Inspect/ })
      .click();
    await page
      .getByRole("dialog")
      .getByRole("button", { name: "Tag series_a", exact: true })
      .click();
    await page
      .getByRole("dialog")
      .getByRole("menuitem", { name: "Replace search", exact: true })
      .click();
    await page.waitForURL((url) => url.searchParams.get("q") === "series_a");
    await page.getByRole("dialog").waitFor({ state: "hidden" });
    if (viewport.width < 768)
      await page
        .getByRole("button", { name: "Show page tags", exact: true })
        .click();
    await page
      .getByRole("region", { name: "Tags on this page", exact: true })
      .getByRole("button", { name: "artist a", exact: true })
      .click();
    await page.waitForURL((url) => url.searchParams.get("q") === "artist_a");
    // Artist names resolve to the selected service/identity on both archives.
    for (const name of ["Pawchive", "Kemono"]) {
      await chooseSource(name);
      if (name === "Pawchive")
        assert.equal(
          new URL(page.url()).searchParams.get("q"),
          "artist_a",
          "Pawchive must preserve ordinary post search text when switching sources"
        );
      await page.getByLabel("Artist name", { exact: true }).fill("Artist Name");
      await page.getByRole("button", { name: /Artist Name fanbox/ }).click();
      await page
        .getByRole("region", { name, exact: true })
        .locator(".booru-post")
        .first()
        .waitFor();
      assert.equal(
        new URL(page.url()).searchParams.get("q"),
        "creator:fanbox:420"
      );
      assert.equal(requests.at(-1).source, name.toLowerCase());
      await page.reload();
      await page
        .getByRole("region", { name, exact: true })
        .locator(".booru-post")
        .first()
        .waitFor();
    }
    await page.goto(`${baseURL}/booru?source=danbooru&q=gallery`);
    await dan.locator(".booru-post").first().waitFor();
    const beforeBlacklistWrites = writes.length;
    await dan
      .getByRole("button", { name: "Inspect Danbooru post 101", exact: true })
      .click();
    const blacklistPreview = page.getByRole("dialog");
    await blacklistPreview
      .getByRole("button", { name: "Tag artist_a", exact: true })
      .click();
    blacklistFailure = true;
    await blacklistPreview
      .getByRole("menuitem", { name: "Add to blacklist", exact: true })
      .click();
    await blacklistPreview
      .getByRole("alert")
      .filter({ hasText: "Cannot save blacklist fixture." })
      .waitFor();
    assert.ok(await blacklistPreview.isVisible());
    assert.ok(
      !savedSources
        .find((item) => item.id === "danbooru")
        .blacklistTags.includes("artist_a")
    );
    assert.equal(new URL(page.url()).searchParams.get("q"), "gallery");
    await blacklistPreview
      .getByRole("button", { name: "Tag artist_a", exact: true })
      .click();
    await blacklistPreview
      .getByRole("menuitem", { name: "Add to blacklist", exact: true })
      .click();
    await blacklistPreview.waitFor({ state: "hidden" });
    await dan
      .getByRole("status")
      .filter({ hasText: "artist_a is blacklisted on Danbooru." })
      .waitFor();
    assert.equal(writes.length, beforeBlacklistWrites + 2);
    assert.deepEqual(
      {
        action: writes.at(-1).action,
        source: writes.at(-1).source,
        instance: writes.at(-1).instance,
        tag: writes.at(-1).tag,
      },
      {
        action: "blacklist-add",
        source: { id: "danbooru" },
        instance: "fixture-danbooru",
        tag: "artist_a",
      }
    );
    assert.ok(
      savedSources
        .find((item) => item.id === "danbooru")
        .blacklistTags.includes("artist_a")
    );
    assert.ok(
      !savedSources
        .find((item) => item.id === "gelbooru")
        .blacklistTags.includes("artist_a")
    );
    await dan
      .getByText(/Skipped \d+ blacklisted posts? while loading/)
      .waitFor();
    assert.equal(await dan.locator(".booru-post").count(), 0);
    assert.equal(new URL(page.url()).searchParams.get("q"), "gallery");
    sourcesDenied = true;
    await page.goto(`${baseURL}/booru`);
    await page
      .getByRole("alert")
      .filter({ hasText: "Configuration unavailable" })
      .waitFor();
    sourcesDenied = false;
    await page
      .getByRole("button", { name: "Retry source", exact: true })
      .click();
    await sourceOption("Danbooru").waitFor({ state: "attached" });
    await page
      .getByLabel("Search tags (native source syntax)", { exact: true })
      .fill("slow");
    await page
      .getByRole("button", { name: "Search selected sources", exact: true })
      .click();
    await page.getByRole("button", { name: "Cancel", exact: true }).click();
    await page
      .getByRole("alert")
      .filter({ hasText: "Search cancelled" })
      .waitFor();
    await page
      .getByRole("link", { name: "Leave browser fixture", exact: true })
      .click();
    for (const item of delayed.splice(0))
      await item.route
        .fulfill({ json: result(item.source, item.query, item.number) })
        .catch(() => {});
    const flashPage = `${baseURL}/booru?source=pawchive&q=preview-filter-fixture`;
    await page.evaluate(() => {
      const key = "booru-browser-state-v1";
      const saved = JSON.parse(localStorage.getItem(key));
      localStorage.setItem(key, JSON.stringify({ ...saved, thumbnails: true }));
    });
    await page.goto(flashPage);
    const card = (id) =>
      page.getByRole("button", {
        name: `Inspect Pawchive post ${id}`,
        exact: true,
      });
    await card(702).waitFor();
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    const hide = page.getByLabel("Pawchive: hide posts without previews", {
      exact: true,
    });
    assert.equal(await hide.isChecked(), false);
    await page
      .locator('label[for="booru-hide-pawchive-without-preview"]')
      .click();
    assert.equal(await hide.isChecked(), true);
    await page
      .getByRole("button", { name: "Back to posts", exact: true })
      .click();
    await card(704).scrollIntoViewIfNeeded();
    await page
      .getByText(/Hidden without previews on this Pawchive page: 2/)
      .waitFor();
    assert.equal(await card(701).count(), 1);
    assert.equal(await card(702).count(), 0);
    assert.equal(await card(703).count(), 0);
    await card(704).getByRole("img").waitFor();

    // A hidden post is still reachable from its direct inspector link.
    await page.goto(flashPage + "&inspect=pawchive%3A702");
    const flash = page.getByRole("dialog");
    await flash.getByText(/Flash animation/).waitFor();
    assert.equal(
      await flash.getByLabel("Convert using Media converter defaults").count(),
      0
    );
    await flash
      .getByRole("button", { name: "Prepare SWF download", exact: true })
      .click();
    const save = flash.getByRole("link", { name: "Download SWF original" });
    await save.waitFor();
    assert.equal(await save.getAttribute("download"), "pawchive-702.swf");
    assert.equal(
      await save.getAttribute("href"),
      "downloads/test/pawchive-702.swf"
    );
    assert.deepEqual(downloadRequests.at(-1), {
      key: "e".repeat(48),
      computer: true,
      convert: false,
    });
    assert.equal(
      await flash.locator("video, iframe, object, embed").count(),
      0
    );
    const reviewCount = reviewWrites.length;
    await flash
      .getByRole("button", { name: "Ignore post (Q)", exact: true })
      .click();
    await page
      .getByText("Saved review state for 1 post.", { exact: true })
      .waitFor();
    assert.equal(reviewWrites.length, reviewCount + 1);
    assert.deepEqual(reviewWrites.at(-1).changes, [
      { id: "702", version: 0, ignored: true },
    ]);
    await page.goto(flashPage);
    await card(704).scrollIntoViewIfNeeded();
    assert.equal(await card(702).count(), 0, "preference survives a reload");

    // Pawchive slop filter: hide posts by artists with few favorites.
    await page.goto(`${baseURL}/booru?source=pawchive&q=*`);
    const slop = page.getByLabel("Slop filter", { exact: true });
    await slop.selectOption("250");
    await page.waitForURL(/minfav=250/);
    await page
      .getByText(/Hiding posts by artists with fewer than 250 favorites/)
      .waitFor();
    await expectEventually(
      () => requests.at(-1)?.minfav === "250" && requests.at(-1)?.fill === "1",
      "minfav sent with a filled search"
    );
    await page.reload();
    assert.equal(await slop.inputValue(), "250", "slop filter is in the URL");

    // Artists page: browse every artist, most favorited first.
    await page
      .getByRole("button", { name: "Browse all Pawchive artists", exact: true })
      .click();
    await page.waitForURL(/view=artists/);
    await page.getByRole("heading", { name: "Pawchive artists" }).waitFor();
    const topArtist = page.getByRole("button", {
      name: /Top Artist/,
    });
    await topArtist.waitFor();
    await topArtist.getByText("♥ 4.6k", { exact: true }).waitFor();
    await topArtist.getByText("updated 3d ago", { exact: true }).waitFor();
    assert.equal(await page.locator(".booru-results").isHidden(), true);
    const postRequestsInArtists = requests.length;
    assert.deepEqual(
      {
        sort: creatorListRequests.at(-1).sort,
        q: creatorListRequests.at(-1).q,
        page: creatorListRequests.at(-1).page,
      },
      { sort: "favorites", q: "", page: "1" }
    );
    await page
      .getByRole("button", { name: "More artists", exact: true })
      .click();
    await expectEventually(
      () => creatorListRequests.at(-1)?.page === "2",
      "artist paging"
    );
    await page
      .getByLabel("Service", { exact: true })
      .selectOption({ label: "Pixiv Fanbox" });
    await expectEventually(
      () =>
        creatorListRequests.at(-1)?.service === "fanbox" &&
        creatorListRequests.at(-1)?.page === "1",
      "service filter resets paging"
    );
    await page.getByRole("button", { name: /Fanbox Artist/ }).waitFor();
    assert.equal(await topArtist.count(), 0);
    await page
      .getByLabel("Sort artists by", { exact: true })
      .selectOption("updated");
    await expectEventually(
      () => creatorListRequests.at(-1)?.sort === "updated",
      "artist sort"
    );
    assert.equal(
      requests.length,
      postRequestsInArtists,
      "hidden posts are not loaded while the artist list is open"
    );
    await page.getByRole("button", { name: /Fanbox Artist/ }).click();
    await page.waitForURL(/q=creator%3Afanbox%3A420/);
    assert.doesNotMatch(page.url(), /view=artists/);
    await page.locator(".booru-results").waitFor();
    assert.equal(
      await page.getByText(/Hiding posts by artists with fewer/).count(),
      0,
      "a chosen artist is never slop-filtered"
    );
    await slop.selectOption("");
    await expectEventually(() => !/minfav=/.test(page.url()), "filter off");
    // A main search from the artist list shows that search's posts.
    await page
      .getByRole("button", { name: "Browse all Pawchive artists", exact: true })
      .click();
    await page.getByRole("heading", { name: "Pawchive artists" }).waitFor();
    const artistSearch = page.getByLabel("Search tags (native source syntax)", {
      exact: true,
    });
    await artistSearch.fill("dated");
    await artistSearch.press("Enter");
    await page.waitForURL(/q=dated/);
    assert.doesNotMatch(page.url(), /view=artists/);
    await page.locator(".booru-results").waitFor();
    assert.equal(
      await page.getByRole("heading", { name: "Pawchive artists" }).count(),
      0
    );
    // Filters that hide most posts: the page is filled over several requests,
    // pauses with what it found, and continues where it stopped.
    await page.goto(
      `${baseURL}/booru?source=danbooru&q=mostly-hidden&p.danbooru=5&limit=24`
    );
    const paused = dan.locator(".booru-scan-paused");
    await paused
      .getByText("Looked through 64 site pages and found 2 of 24 posts", {
        exact: false,
      })
      .waitFor();
    const scans = () =>
      requests
        .filter((item) => item.query === "mostly-hidden")
        .map((item) => item.scan);
    assert.deepEqual(scans(), [null, "33.97"]);
    assert.equal(await dan.locator(".booru-post").count(), 2);
    assert.ok(
      !(await dan.getByTitle("Next page").count()) ||
        (await dan.getByTitle("Next page").first().isDisabled()),
      "the next page waits for this one"
    );
    assert.equal(
      await page.evaluate(
        () => document.documentElement.scrollWidth > innerWidth
      ),
      false
    );
    if (process.env.STASH_BROWSER_SCREENSHOTS)
      await page.screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          `booru-scan-${viewport.width}.png`
        ),
      });
    await paused.getByRole("button", { name: "Keep looking" }).click();
    // An outage keeps the posts, and Retry goes on from the same place.
    await dan.getByText("Fixture outage", { exact: false }).waitFor();
    assert.equal(await dan.locator(".booru-post").count(), 3);
    await dan.getByRole("button", { name: "Retry source" }).click();
    await dan.locator(".booru-post").nth(3).waitFor();
    assert.deepEqual(scans(), [null, "33.97", "65.98", "97.99", "97.99"]);
    assert.equal(await paused.count(), 0);
    assert.deepEqual(errors, []);
    await page.close();
    console.log(
      `Booru browser ${viewport.width}×${viewport.height}: native dark inputs/switches/icon filters/card selection/page size, Left/Right/Up/Down inspection keys, decoded WebM and animated GIF with cleanup, compact actions, same-origin PNG thumbnails, CSV upload/alias keyboard autocomplete, converter defaults/library destination/custom folder/download/failure/cancel/reopen; durable review/bulk/undo/filters/conflicts/typed links; settings create/credentials/clear/conflict/reload/disable/remove; tag sidebar/search/paging/inspection/refresh/back, partial failures/retry, missing previews, races/cancel/cleanup and overflow passed.`
    );
  }
} catch (error) {
  if (
    process.env.STASH_BROWSER_SCREENSHOTS &&
    browser.contexts()[0]?.pages()[0]
  )
    await browser
      .contexts()[0]
      .pages()[0]
      .screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          "booru-failure.png"
        ),
        fullPage: true,
      })
      .catch(() => {});
  throw error;
} finally {
  await browser.close();
  await server.close();
}
