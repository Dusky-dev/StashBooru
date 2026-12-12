import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { createServer } from "vite";
const { chromium } = await import(
  process.env.PLAYWRIGHT_MODULE ?? "playwright"
);
const server = await createServer({
  root: path.resolve(import.meta.dirname, "../.."),
  server: { host: "127.0.0.1", port: 0 },
  plugins: [
    {
      name: "tools-settings-fixture",
      configureServer(vite) {
        vite.middlewares.use((req, _res, next) => {
          if (req.url?.split("?")[0] === "/settings")
            req.url = `/tests/browser/fixtures/settings-maintenance.html${req.url.includes("?") ? req.url.slice(req.url.indexOf("?")) : ""}`;
          next();
        });
      },
    },
  ],
});
await server.listen();
const origin = `http://127.0.0.1:${server.httpServer.address().port}`;
const browser = await chromium.launch({
  headless: true,
  executablePath: process.env.CHROMIUM_EXECUTABLE,
  args: ["--no-sandbox", "--disable-dev-shm-usage", "--disable-gpu"],
});
const shots = process.env.STASH_BROWSER_SCREENSHOTS;
if (shots) fs.mkdirSync(shots, { recursive: true });
const summary = (page, group) => page.locator(`#tools-${group} > summary`);
const isOpen = (page, group) =>
  page.locator(`#tools-${group}`).evaluate((el) => el.open);
const fit = async (page) =>
  assert.equal(
    await page.evaluate(
      () => document.documentElement.scrollWidth > innerWidth + 1
    ),
    false
  );
let currentPage;
try {
  for (const [name, viewport] of [
    ["desktop", { width: 1440, height: 1000 }],
    ["mobile", { width: 390, height: 844 }],
  ]) {
    const page = await browser.newPage({ viewport });
    currentPage = page;
    const errors = [];
    page.on("pageerror", (error) => errors.push(error.message));
    const requests = [];
    let failHealth = true;
    let releaseHealth;
    let healthStarted;
    await page.route("**/image/**", async (route) => {
      const request = route.request();
      const url = new URL(request.url());
      const body =
        request.method() === "POST" ? request.postDataJSON() : undefined;
      requests.push({ path: url.pathname, search: url.search, body });
      let data = {};
      if (url.pathname.endsWith("/metadata-health")) {
        if (failHealth)
          return route.fulfill({
            status: 503,
            body: "Metadata check unavailable",
          });
        healthStarted?.();
        await new Promise((resolve) => {
          releaseHealth = resolve;
        });
        data = {
          counts: { fixture: 1 },
          findings: [
            {
              code: "fixture",
              kind: "artist",
              entityIDs: [7],
              detail: "Review this Artist explicitly",
            },
          ],
        };
      } else if (url.pathname.endsWith("/clusters/copy-metadata"))
        data = {
          sourceImageID: 1,
          results: [
            {
              imageID: 2,
              added: { characters: 1, artists: 0, copyrights: 0, tags: 2 },
            },
          ],
        };
      else if (url.pathname.endsWith("/clusters"))
        data = {
          method: url.searchParams.get("method") ?? "embedding",
          threshold: Number(url.searchParams.get("threshold")),
          neighbors: 10,
          indexedImages: 2,
          totalImages: 2,
          singletonsShown: true,
          clusters: [
            {
              ids: [1, 2],
              preferredID: 1,
              members: [
                {
                  id: 1,
                  width: 1000,
                  height: 1000,
                  fileSize: 2000,
                  preferred: true,
                },
                {
                  id: 2,
                  width: 500,
                  height: 500,
                  fileSize: 1000,
                  preferred: false,
                },
              ],
            },
          ],
        };
      else
        return route.fulfill({
          contentType: "image/svg+xml",
          body: '<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"/>',
        });
      return route.fulfill({ json: data });
    });
    // Old Tools links open the Tools group inside Tasks.
    await page.goto(`${origin}/settings?tab=tools&return=images%2F42`);
    await page.waitForURL(/tab=tasks.*#tasks-tools$/);
    await page.waitForFunction(
      () => document.querySelector("#tasks-tools")?.open
    );
    await summary(page, "health").waitFor();
    for (const group of ["health", "developer"])
      assert.equal(await isOpen(page, group), false);
    // Tasks reads the original-media backup, Trash and cache size status;
    // nothing else may start.
    const statusReads = [
      "/media-backup",
      "/image/trash",
      "/image/cache-budget",
    ];
    const work = () =>
      requests.filter(
        (r) => r.body || !statusReads.some((path) => r.path.endsWith(path))
      );
    assert.deepEqual(
      work(),
      [],
      "Entering Tools must not start scans or model/provider work"
    );
    assert.equal(
      await page
        .getByRole("link", { name: "GraphQL playground", exact: true })
        .count(),
      0
    );
    assert.equal(
      await page
        .getByRole("link", { name: "Video filename parser", exact: true })
        .count(),
      0,
      "The standalone parser is retired from Tools"
    );
    assert.equal(
      await page
        .getByRole("link", { name: "Video duplicate checker", exact: true })
        .getAttribute("href"),
      "/sceneDuplicateChecker"
    );
    await page.waitForFunction(
      () =>
        getComputedStyle(document.querySelector(".tab-pane.active")).opacity ===
        "1"
    );
    await fit(page);
    if (shots)
      await page.screenshot({
        path: `${shots}/tools-overview-${name}.png`,
        fullPage: true,
      });
    await summary(page, "health").focus();
    await summary(page, "health").press("Enter");
    assert.deepEqual(work(), []);
    await page
      .getByRole("button", { name: "Scan metadata", exact: true })
      .click();
    await page
      .getByText("Metadata check unavailable", { exact: true })
      .waitFor();
    await summary(page, "health").click();
    await summary(page, "health").click();
    await page
      .getByText("Metadata check unavailable", { exact: true })
      .waitFor();
    failHealth = false;
    const started = new Promise((resolve) => {
      healthStarted = resolve;
    });
    await page
      .getByRole("button", { name: "Scan metadata", exact: true })
      .click();
    await started;
    await summary(page, "health").click();
    releaseHealth();
    await page
      .getByText("Review this Artist explicitly", { exact: true })
      .waitFor({ state: "attached" });
    await summary(page, "health").click();
    await page
      .getByText("Review this Artist explicitly", { exact: true })
      .waitFor();
    // Findings link to the affected profile instead of listing bare IDs.
    assert.equal(
      await page
        .locator("#tools-health")
        .getByRole("link", { name: "Artist #7", exact: true })
        .getAttribute("href"),
      "/studios/7"
    );
    assert.equal(
      requests.filter((r) => r.path.endsWith("/metadata-health")).length,
      2
    );

    // The Alias Collision Inspector was removed with its endpoints.
    assert.equal(await page.locator("#tools-aliases").count(), 0);

    assert.equal(
      await page
        .locator('#settings-menu-container a[href*="tab=tools"]')
        .count(),
      0,
      "Tools is a Tasks group, not a Settings section"
    );
    assert.equal(await page.locator("#tools-similarity").count(), 0);
    assert.equal(
      requests.filter((request) => request.path.endsWith("/clusters")).length,
      0,
      "Tools should not run visual similarity clustering"
    );
    await fit(page);

    await summary(page, "developer").focus();
    await summary(page, "developer").press("Enter");
    const playground = page.getByRole("link", {
      name: "GraphQL playground",
      exact: true,
    });
    assert.equal(await playground.getAttribute("href"), "/playground");
    assert.equal(await playground.getAttribute("target"), "_blank");
    await page.goto(
      `${origin}/settings?tab=tools&return=images%2F42#tools-developer`
    );
    await page.waitForFunction(
      () => document.querySelector("#tools-developer")?.open
    );
    assert.equal(new URL(page.url()).searchParams.get("tab"), "tasks");
    assert.equal(new URL(page.url()).searchParams.get("return"), "images/42");
    await fit(page);
    await page.reload();
    await page.waitForFunction(
      () => document.querySelector("#tools-developer")?.open
    );
    await summary(page, "developer").focus();
    await summary(page, "developer").press("Space");
    assert.equal(await isOpen(page, "developer"), false);

    // Old Visual Similarity Triage bookmarks open the real image duplicate
    // review in EVA02 mode, with explicit add-only metadata copy.
    await page.goto(
      `${origin}/settings?tab=tools&return=images%2F42#tools-similarity`
    );
    await page.waitForURL(/\/image-duplicates\?.*method=embedding/);
    assert.equal(new URL(page.url()).searchParams.get("return"), "images/42");
    await page
      .getByRole("heading", { name: "Review similar images" })
      .waitFor();
    assert.equal(
      await page.locator("#duplicate-method").inputValue(),
      "embedding"
    );
    await page.getByRole("button", { name: "Copy missing metadata" }).waitFor();
    const beforeCopy = requests.filter((request) => request.body).length;
    await page.getByRole("button", { name: "Copy missing metadata" }).click();
    const dialog = page.getByRole("dialog");
    assert.equal(
      await dialog.locator("#similarity-metadata-source").inputValue(),
      "1"
    );
    assert.equal(
      await dialog
        .getByRole("button", { name: "Copy to 0 selected" })
        .isDisabled(),
      true
    );
    await dialog.getByRole("button", { name: "Cancel" }).click();
    assert.equal(
      requests.filter((request) => request.body).length,
      beforeCopy,
      "Cancel must not copy metadata or delete images"
    );
    await page.getByRole("button", { name: "Copy missing metadata" }).click();
    await dialog.getByLabel("Image #2").check();
    await dialog.getByRole("button", { name: "Copy to 1 selected" }).click();
    await page.waitForFunction(() => !document.querySelector(".modal.show"));
    assert.deepEqual(
      requests.filter((request) => request.body).map((request) => request.body),
      [{ sourceImageID: 1, targetImageIDs: [2] }]
    );
    await fit(page);
    if (shots)
      await page.screenshot({
        path: `${shots}/similar-images-metadata-${name}.png`,
        fullPage: true,
      });
    assert.deepEqual(errors, [], errors.join("\n"));
    await page.close();
    console.log(
      `${name}: Tools grouping, independent image metadata copy, bookmarks, refresh and layout passed`
    );
  }
} catch (error) {
  if (currentPage && !currentPage.isClosed()) {
    console.error(await currentPage.locator("body").innerText());
    if (shots)
      await currentPage.screenshot({ path: `${shots}/tools-failure.png` });
  }
  throw error;
} finally {
  await browser.close();
  await server.close();
}
