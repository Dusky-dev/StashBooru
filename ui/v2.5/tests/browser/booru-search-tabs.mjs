// Booru browser search tabs: several searches open at once, each with its own
// URL, draft and scroll, kept across reloads and visits.
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { createServer } from "vite";

const engines = await import(process.env.PLAYWRIGHT_MODULE ?? "playwright");
const server = await createServer({
  root: path.resolve(import.meta.dirname, "../.."),
  server: { host: "127.0.0.1", port: 0 },
  logLevel: "error",
  plugins: [
    {
      name: "booru-fixture-route",
      configureServer(app) {
        app.middlewares.use((req, _res, next) => {
          if (req.url.startsWith("/booru?") || req.url === "/booru")
            req.url =
              "/tests/browser/fixtures/booru-browser.html" +
              (req.url.includes("?")
                ? req.url.slice(req.url.indexOf("?"))
                : "");
          next();
        });
      },
    },
  ],
});
await server.listen();
if (process.env.STASH_BROWSER_SCREENSHOTS)
  fs.mkdirSync(process.env.STASH_BROWSER_SCREENSHOTS, { recursive: true });
const baseURL = `http://127.0.0.1:${server.httpServer.address().port}`;
const browser = await engines.chromium.launch({
  headless: true,
  executablePath: process.env.CHROMIUM_EXECUTABLE,
  args: ["--no-sandbox", "--disable-dev-shm-usage", "--disable-gpu"],
});
const sources = ["danbooru", "gelbooru"].map((id) => ({
  id,
  instance: `fixture-${id}`,
  name: id[0].toUpperCase() + id.slice(1),
  engine: id,
  url: `https://${id}.example.org`,
  queryHelp: "Space-separated tags, native provider syntax.",
  authentication: "Optional API credentials on the server.",
  credentialsConfigured: false,
  accountFavorites: false,
  categorizedTags: id === "danbooru",
}));
const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="640" height="480"><rect width="640" height="480" fill="#468"/></svg>`;

function result(source, query, page) {
  return {
    sourceID: source,
    page,
    limit: 24,
    fetchedAt: "2026-12-22T16:00:00Z",
    hasMore: true,
    posts: Array.from({ length: 24 }, (_, index) => {
      const id = String(page * 1000 + index + 1);
      return {
        id,
        sourceID: source,
        postURL: `https://${source}.example.org/posts/${id}`,
        mediaKey: "a".repeat(48),
        downloadAvailable: true,
        previewURL: "https://cdn.example.org/preview.svg",
        sampleURL: "https://cdn.example.org/preview.svg",
        width: 640,
        height: 480,
        format: "png",
        rating: "safe",
        tags: [
          { name: "artist_a", category: "artist" },
          { name: query || "general_tag", category: "general" },
        ],
      };
    }),
  };
}

try {
  for (const viewport of [
    { width: 1440, height: 900 },
    { width: 390, height: 844 },
  ]) {
    const context = await browser.newContext({ viewport });
    const page = await context.newPage();
    const errors = [];
    page.on("pageerror", (error) => errors.push(error.message));
    const searches = [];
    let holdSearch;
    await context.route("https://cdn.example.org/**", (route) =>
      route.fulfill({ contentType: "image/svg+xml", body: svg })
    );
    await context.route("**/following/**", (route) =>
      route.fulfill({
        json: { intervalHours: 0, unseen: 0, running: false },
      })
    );
    await context.route("**/identities/**", (route) =>
      route.fulfill({ json: { items: [] } })
    );
    await context.route("**/booru-browser/**", async (route) => {
      const url = new URL(route.request().url());
      const endpoint = url.pathname.split("/").pop();
      if (endpoint === "sources") return route.fulfill({ json: sources });
      if (endpoint === "search") {
        if (holdSearch) await holdSearch;
        searches.push(
          `${url.searchParams.get("source")}:${url.searchParams.get("q")}`
        );
        return route.fulfill({
          json: result(
            url.searchParams.get("source"),
            url.searchParams.get("q") ?? "",
            Number(url.searchParams.get("page") ?? "1")
          ),
        });
      }
      if (endpoint === "bookmarks")
        return route.fulfill({ json: { favorites: [], searches: [] } });
      if (endpoint === "filename-migration")
        return route.fulfill({
          json: {
            version: "category-separator-v1",
            dismissed: true,
            eligible: 0,
            review: 0,
            truncated: false,
            items: [],
          },
        });
      if (endpoint === "read") {
        const payload = route.request().postDataJSON();
        return route.fulfill({
          json: payload.posts.map((post) => ({
            id: post.id,
            version: 0,
            ignoredAt: "",
            downloadedAt: "",
            updatedAt: "",
          })),
        });
      }
      if (endpoint === "media")
        return route.fulfill({ contentType: "image/svg+xml", body: svg });
      return route.fulfill({ json: {} });
    });

    const tabButton = (text) =>
      page.locator(".booru-search-tab-open", { hasText: text });
    const tabLabels = () =>
      page.locator(".booru-search-tab-label").allTextContents();
    const currentTab = () => new URL(page.url()).searchParams.get("tab");
    const queryBox = page.getByLabel("Search tags (native source syntax)", {
      exact: true,
    });
    const posts = page.locator(".booru-post");
    const waitForPosts = async () => {
      await page.waitForFunction(
        () => !document.querySelector('.booru-source[aria-busy="true"]')
      );
      await posts.nth(23).waitFor();
    };

    // A link from elsewhere (no tab id) opens a tab and gets an id.
    await page.goto(`${baseURL}/booru?source=danbooru&q=cat`);
    await waitForPosts();
    const catTab = currentTab();
    assert.match(catTab ?? "", /^[a-z0-9]{1,12}$/);
    assert.equal(new URL(page.url()).searchParams.get("q"), "cat");
    assert.deepEqual(await tabLabels(), ["cat"]);

    // A new tab starts blank on the current source; searching names it.
    await page.getByRole("button", { name: "New search tab" }).click();
    await page.waitForFunction((id) => {
      const tab = new URLSearchParams(location.search).get("tab");
      return tab && tab !== id;
    }, catTab);
    const dogTab = currentTab();
    assert.equal(await queryBox.inputValue(), "");
    assert.deepEqual(await tabLabels(), ["cat", "New search"]);
    await queryBox.fill("dog");
    await page.getByRole("button", { name: "Search selected sources" }).click();
    await waitForPosts();
    assert.equal(currentTab(), dogTab, "searching stays in its tab");
    assert.deepEqual(await tabLabels(), ["cat", "dog"]);
    assert.equal(searches.at(-1), "danbooru:dog");

    // Each tab keeps its own scroll offset and unsubmitted draft.
    await page.evaluate(() => window.scrollTo(0, 0));
    await tabButton("cat").click();
    await waitForPosts();
    assert.equal(currentTab(), catTab);
    assert.equal(await queryBox.inputValue(), "cat");
    await queryBox.fill("cat ears");
    await page.evaluate(() => window.scrollTo(0, 500));
    await page.waitForFunction(() => {
      const stored = JSON.parse(
        localStorage.getItem("booru-browser-tabs-v1") ?? "{}"
      );
      return window.scrollY > 300 && stored.tabs?.[0]?.scroll > 300;
    });
    // Let late layout settle, then use the offset the tab saved.
    await page.waitForTimeout(500);
    const catScroll = await page.evaluate(
      () =>
        JSON.parse(localStorage.getItem("booru-browser-tabs-v1")).tabs[0].scroll
    );
    assert.ok(catScroll > 300);
    // Click without Playwright scrolling the strip into view first.
    await tabButton("dog").evaluate((button) => button.click());
    await waitForPosts();
    assert.equal(await queryBox.inputValue(), "dog");
    assert.ok(
      (await page.evaluate(() => window.scrollY)) < 50,
      "dog tab keeps its own scroll"
    );
    await tabButton("cat").evaluate((button) => button.click());
    await waitForPosts();
    assert.equal(await queryBox.inputValue(), "cat ears", "draft survives");
    await page.waitForFunction(
      (y) => Math.abs(window.scrollY - y) < 5,
      catScroll
    );

    // Reload keeps the tabs and this window's tab; a bare /booru visit
    // returns to it.
    await page.reload();
    await waitForPosts();
    assert.equal(currentTab(), catTab);
    assert.deepEqual(await tabLabels(), ["cat", "dog"]);
    // Scrolling while results load keeps the user's scroll, not the saved one.
    let release;
    holdSearch = new Promise((resolve) => {
      release = resolve;
    });
    await page.reload();
    await page.waitForFunction(() =>
      document.querySelector('.booru-source[aria-busy="true"]')
    );
    await page.mouse.move(200, 300);
    await page.mouse.wheel(0, 40);
    holdSearch = undefined;
    release();
    await waitForPosts();
    await page.waitForTimeout(500);
    assert.ok(
      (await page.evaluate(() => window.scrollY)) < 300,
      "user scroll during loading wins"
    );
    await tabButton("dog").click();
    await waitForPosts();
    await page.getByRole("link", { name: "Leave browser fixture" }).click();
    await page.goto(`${baseURL}/booru`);
    await waitForPosts();
    assert.equal(currentTab(), dogTab);
    assert.equal(new URL(page.url()).searchParams.get("q"), "dog");

    // A link to a search that is already open switches to its tab; any other
    // link opens a new tab instead of replacing the current search.
    await page.goto(`${baseURL}/booru?source=danbooru&q=cat`);
    await waitForPosts();
    assert.equal(currentTab(), catTab);
    assert.deepEqual(await tabLabels(), ["cat", "dog"]);
    await page.goto(`${baseURL}/booru?source=gelbooru&q=fox`);
    await waitForPosts();
    const foxTab = currentTab();
    assert.ok(![catTab, dogTab].includes(foxTab));
    assert.deepEqual(await tabLabels(), ["cat", "dog", "fox"]);
    if (process.env.STASH_BROWSER_SCREENSHOTS)
      await page.screenshot({
        path: path.join(
          process.env.STASH_BROWSER_SCREENSHOTS,
          `booru-search-tabs-${viewport.width}.png`
        ),
        clip: { x: 0, y: 0, width: viewport.width, height: 420 },
      });

    // Back and Forward move between tabs without mixing their searches.
    await tabButton("dog").click();
    await waitForPosts();
    await page.goBack();
    await waitForPosts();
    assert.equal(currentTab(), foxTab);
    assert.equal(await queryBox.inputValue(), "fox");
    assert.deepEqual(await tabLabels(), ["cat", "dog", "fox"]);
    await page.goForward();
    await waitForPosts();
    assert.equal(currentTab(), dogTab);
    assert.equal(searches.at(-1), "danbooru:dog");

    // Ctrl-click (or middle-click) on a tag opens it in a background tab.
    if (viewport.width > 800) {
      await page
        .locator(".booru-page-tags button[title='Use tag artist_a']")
        .click({
          modifiers: ["Control"],
        });
      await page.waitForFunction(
        () => document.querySelectorAll(".booru-search-tab").length === 4
      );
      assert.equal(currentTab(), dogTab, "tag opened in the background");
      assert.deepEqual(await tabLabels(), ["cat", "dog", "fox", "artist a"]);
      await tabButton("artist a").click({ button: "middle" });
      await page.waitForFunction(
        () => document.querySelectorAll(".booru-search-tab").length === 3
      );
      assert.equal(currentTab(), dogTab);
    }

    // Closing the current tab shows its neighbour; the last tab is replaced
    // by a blank one.
    await page
      .getByRole("button", { name: "Close tab dog · Danbooru" })
      .click();
    await waitForPosts();
    assert.equal(currentTab(), foxTab);
    assert.deepEqual(await tabLabels(), ["cat", "fox"]);
    await page
      .getByRole("button", { name: "Close tab cat · Danbooru" })
      .click();
    assert.equal(currentTab(), foxTab, "closing another tab stays here");
    await page
      .getByRole("button", { name: "Close tab fox · Gelbooru" })
      .click();
    await page.waitForFunction(() =>
      [...document.querySelectorAll(".booru-search-tab-label")].some(
        (span) => span.textContent === "New search"
      )
    );
    assert.deepEqual(await tabLabels(), ["New search"]);
    assert.equal(
      new URL(page.url()).searchParams.get("source"),
      "gelbooru",
      "blank tab keeps the source"
    );
    // Closing the shown tab in another window doesn't bring it back here.
    const blankTab = currentTab();
    const other = await context.newPage();
    await other.goto(`${baseURL}/booru`);
    await other.locator(".booru-search-tab").first().waitFor();
    assert.equal(new URL(other.url()).searchParams.get("tab"), blankTab);
    // A search in the other window showing the same tab is followed here.
    await other
      .getByLabel("Search tags (native source syntax)", { exact: true })
      .fill("wolf");
    await other
      .getByRole("button", { name: "Search selected sources" })
      .click();
    await page.waitForFunction(
      () => new URLSearchParams(location.search).get("q") === "wolf"
    );
    assert.equal(currentTab(), blankTab);
    await other.locator(".booru-search-tab-close").first().click();
    await other.waitForFunction(
      (id) => new URLSearchParams(location.search).get("tab") !== id,
      blankTab
    );
    const replacement = new URL(other.url()).searchParams.get("tab");
    await page.waitForFunction(
      (id) => new URLSearchParams(location.search).get("tab") === id,
      replacement
    );
    await page.waitForTimeout(300);
    const stored = await page.evaluate(() =>
      JSON.parse(localStorage.getItem("booru-browser-tabs-v1"))
    );
    assert.deepEqual(
      stored.tabs.map((item) => item.id),
      [replacement],
      "closed tab stays closed"
    );
    await other.close();
    // A first visit to a URL that already names a tab keeps that id.
    await page.goto(`${baseURL}/package.json`);
    await page.evaluate(() => localStorage.clear());
    await page.goto(`${baseURL}/booru?tab=abc123&source=danbooru&q=owl`);
    await waitForPosts();
    assert.equal(currentTab(), "abc123");
    assert.deepEqual(
      await page.evaluate(() =>
        JSON.parse(localStorage.getItem("booru-browser-tabs-v1")).tabs.map(
          (item) => item.id
        )
      ),
      ["abc123"]
    );
    assert.deepEqual(errors, []);
    await context.close();
    console.log(
      `Booru search tabs ${viewport.width}×${viewport.height}: deep links, new/switch/close, per-tab draft and scroll, reload, Back/Forward, other-window close${viewport.width > 800 ? ", background tag tabs" : ""} passed.`
    );
  }
} finally {
  await browser.close();
  await server.close();
}
