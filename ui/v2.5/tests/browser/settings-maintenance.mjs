import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { createServer } from "vite";
import { dragReorder } from "./helpers/dragReorder.mjs";
const stashBooruVersion = fs
  .readFileSync(
    path.resolve(
      import.meta.dirname,
      "../../../../internal/build/stashbooru-version.txt"
    ),
    "utf8"
  )
  .trim();

const engines = await import(process.env.PLAYWRIGHT_MODULE ?? "playwright");
const root = path.resolve(import.meta.dirname, "../..");
const baseline = process.env.STASH_SETTINGS_BASELINE === "1";
const server = await createServer({
  root,
  define: {
    "import.meta.env.VITE_APP_STASH_VERSION": JSON.stringify(
      "v0.1.0-1348-g516246302 (fixture)"
    ),
    "import.meta.env.VITE_APP_GITHASH": JSON.stringify("fixture-build"),
    "import.meta.env.VITE_APP_DATE": JSON.stringify("2026-10-05 (fixture)"),
  },
  server: { host: "127.0.0.1", port: 0 },
  plugins: [
    {
      name: "settings-fixture-route",
      configureServer(vite) {
        vite.middlewares.use((req, _res, next) => {
          const pathname = req.url?.split("?")[0];
          if (
            pathname === "/settings" ||
            pathname === "/upload-recovery" ||
            pathname === "/trash" ||
            pathname === "/generate-tagging"
          ) {
            req.url = `/tests/browser/fixtures/settings-maintenance.html${req.url.includes("?") ? req.url.slice(req.url.indexOf("?")) : ""}`;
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
const shots = process.env.STASH_BROWSER_SCREENSHOTS;
if (shots) fs.mkdirSync(shots, { recursive: true });
const active = (page) => page.locator(".tab-pane.active");
async function setAdvanced(page, on) {
  const toggle = page.locator("#advanced-settings");
  if ((await toggle.isChecked()) !== on) {
    await toggle.focus();
    await toggle.press("Space");
  }
  await page.waitForFunction(
    (value) => document.querySelector("#advanced-settings")?.checked === value,
    on
  );
}
async function chooseSection(page, tab) {
  const chooser = page.getByRole("combobox", {
    name: "Settings section",
    exact: true,
  });
  if (await chooser.isVisible()) await chooser.selectOption(tab);
  else
    await page
      .locator(`#settings-menu-container a[href*="tab=${tab}"]`)
      .click();
}
// Screenshot a Processing group with its inner details open, then restore them.
async function shootProcessingGroup(page, group, path) {
  const box = page.locator(`#processing-group-${group}`);
  const opened = await box.evaluate((root) => {
    const closed = [...root.querySelectorAll("details:not([open])")];
    for (const d of closed) {
      d.dataset.shotOpen = "1";
      d.open = true;
    }
    return closed.length;
  });
  await page.waitForTimeout(100);
  const height = Math.round(
    await box.evaluate((root) => root.getBoundingClientRect().height)
  );
  await box.screenshot({ path });
  if (opened)
    await box.evaluate((root) => {
      for (const d of root.querySelectorAll("details[data-shot-open]")) {
        d.open = false;
        delete d.dataset.shotOpen;
      }
    });
  console.log(`processing ${group} ${path.split("/").pop()}: ${height}px`);
}
// Settings groups start closed; open each in the active pane as a user would.
// Experimental shows only in Advanced mode: a link to Upscaling offers to
// turn it on, and the section then opens at the link.
async function showUpscaling(page) {
  const turnOn = page
    .locator(".tab-pane.active")
    .getByRole("button", { name: "Turn on Advanced mode", exact: true });
  const enabled = page.locator("#experimental-upscaling-enabled");
  await Promise.race([
    turnOn.waitFor().catch(() => {}),
    enabled.waitFor().catch(() => {}),
  ]);
  if (await turnOn.isVisible()) await turnOn.click();
  await enableUpscaling(page);
}
// A new library has upscaling off: only the switch shows, and turning it on
// brings back the worker paths and defaults.
async function enableUpscaling(page) {
  const enabled = page.locator("#experimental-upscaling-enabled");
  await enabled.waitFor();
  if (!(await enabled.isChecked())) {
    assert.equal(await page.locator("#upscaling-default-scale").count(), 0);
    // Original backups stay restorable while upscaling is off.
    await page
      .locator("#experimental-upscaling-restore")
      .getByText("2 original backups", { exact: true })
      .waitFor();
    await enabled.check({ force: true });
  }
  await page.locator("#upscaling-default-scale").waitFor();
}
// Open Experimental › Upscaling unless it is already open.
async function openUpscaling(page) {
  const group = page.locator("#experimental-upscaling");
  await group.waitFor({ state: "attached" });
  if (!(await group.evaluate((d) => d.open)))
    await group.locator(":scope > summary").click();
  await enableUpscaling(page);
}
async function openSettingsGroups(page) {
  const closed = page.locator(
    ".tab-pane.active details.settings-disclosure:not([open]) > summary"
  );
  while ((await closed.count()) > 0) await closed.first().click();
}
// Generate's Image tagging switch: off on every open, lists the sources the
// saved tagging settings turn on, and starts one bulk job with them.
async function checkGenerateTagging(page) {
  let tagging = {
    bulkTaggingEnabled: false,
    filenameEnabled: true,
    threshold: 0.5,
    eva02Threshold: 0.35,
    limit: 40,
  };
  let installed = { camie: true, eva02: false };
  // Enabled Booru sources: the default MD5 site Danbooru is usable.
  let sources = [
    {
      id: "danbooru",
      name: "Danbooru",
      engine: "danbooru",
      url: "https://danbooru.donmai.us",
      credentialsConfigured: false,
    },
  ];
  const generated = [];
  const bulk = [];
  const statusReads = [];
  await page.route("**/graphql", (route) => {
    const body = route.request().postDataJSON();
    if (body?.operationName !== "MetadataGenerate") return route.fallback();
    generated.push(body.variables.input);
    return route.fulfill({ json: { data: { metadataGenerate: "31" } } });
  });
  await page.route("**/image/visual-similarity/**", (route) => {
    const { pathname } = new URL(route.request().url());
    const path = pathname.replace(/^.*\/image\/visual-similarity\//, "");
    if (path === "camie/config") return route.fulfill({ json: tagging });
    if (path === "bulk-tag") {
      bulk.push(route.request().postDataJSON());
      return route.fulfill({ json: { jobID: 32 } });
    }
    const model = { "camie/status": "camie", status: "eva02" }[path];
    assert.ok(model, `Unexpected tagging request ${path}`);
    statusReads.push(model);
    return route.fulfill({
      json: { installed: installed[model], workerOK: true },
    });
  });
  await page.route("**/booru-browser/sources", (route) =>
    route.fulfill({ json: sources })
  );
  const dialog = page.getByRole("dialog");
  const toggle = page.locator("#image-tagging-task");
  const row = page.locator(".setting").filter({ has: toggle });
  async function open(ids) {
    await page.goto(`${baseURL}/generate-tagging?ids=${ids}`);
    await dialog.waitFor();
    await row.getByText(/saved tagging settings/).waitFor();
  }
  async function generate() {
    await dialog.getByRole("button", { name: "Generate", exact: true }).click();
    await page.getByText("Generate closed", { exact: true }).waitFor();
  }

  // One Image, models off: filename metadata and MD5 lookup; no model check.
  await open("7");
  await row
    .getByText(
      "Tags the selected Image in one job with the saved tagging settings (filename metadata and MD5 lookup), without per-Image review."
    )
    .waitFor();
  await row
    .getByText(/only when bulk model tagging is on in tagging setup/)
    .waitFor();
  assert.equal(await toggle.isChecked(), false, "Off on every open");
  assert.deepEqual(statusReads, [], "Models are not checked while off");
  await generate();
  assert.equal(generated.length, 1);
  assert.deepEqual(generated[0].imageIDs, ["7"]);
  assert.equal(bulk.length, 0, "Off starts no tagging job");

  await open("7");
  await toggle.click();
  assert.equal(await toggle.isChecked(), true);
  await generate();
  assert.equal(bulk.length, 1);
  assert.deepEqual(bulk[0].imageIDs, [7]);
  assert.equal(bulk[0].useFilename, true);
  assert.equal(bulk[0].useBooru, true);
  assert.equal(bulk[0].addPostLinks, true);
  assert.equal(bulk[0].useCamie, false);
  assert.equal(bulk[0].threshold, 0.5);
  assert.equal(bulk[0].limit, 40);
  await page.getByText(/Started Image Tagging for 1 Image/).waitFor();

  // MD5 lookup with no usable chosen site stays off instead of failing the job.
  sources = [];
  await open("7");
  await row
    .getByText(/the saved tagging settings \(filename metadata\), without/)
    .waitFor();
  sources = [
    {
      id: "danbooru",
      name: "Danbooru",
      engine: "danbooru",
      url: "https://danbooru.donmai.us",
      credentialsConfigured: false,
    },
  ];

  // Models on: only the installed ones run.
  tagging = { ...tagging, bulkTaggingEnabled: true };
  await open("7,8");
  await row
    .getByText(
      /the 2 selected Images .*\(filename metadata, MD5 lookup and Camie\)/
    )
    .waitFor();
  await toggle.click();
  await generate();
  assert.equal(bulk.length, 2);
  assert.deepEqual(bulk[1].imageIDs, [7, 8]);
  assert.equal(bulk[1].useCamie, true);
  assert.equal(bulk[1].useEva02, false);
  assert.equal(bulk[1].usePixai, false);

  // Nothing on: the switch is disabled and says where to turn a source on.
  tagging = {
    ...tagging,
    bulkTaggingEnabled: false,
    filenameEnabled: false,
    booruLookupSources: [],
  };
  installed = { camie: false, eva02: false };
  await page.goto(`${baseURL}/generate-tagging?ids=7`);
  await row
    .getByText("No tagging source is on in the saved tagging settings.", {
      exact: false,
    })
    .waitFor();
  assert.equal(await toggle.isDisabled(), true);
  assert.equal(
    await row.getByRole("link", { name: "Tagging setup (new tab)" }).count(),
    1
  );
  assert.ok(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth + 1
    ),
    "Generate dialog fits the viewport"
  );
  if (shots)
    await page.screenshot({
      path: `${shots}/generate-tagging-${page.viewportSize().width}.png`,
    });
  await page.unroute("**/graphql");
  await page.unroute("**/image/visual-similarity/**");
  await page.unroute("**/booru-browser/sources");
}
async function checkUploadRecovery(page) {
  // The native metadata selectors use StashService's HTTP client rather than
  // the fixture's Apollo context. Keep their initial lookups in the fixture.
  await page.route("**/graphql", (route) => {
    const operation = route.request().postDataJSON().operationName;
    const fields = {
      FindStudiosForSelect: ["findStudios", "studios"],
      FindGalleriesForSelect: ["findGalleries", "galleries"],
      FindTagsForSelect: ["findTags", "tags"],
    };
    const field = fields[operation];
    assert.ok(field, `Unexpected upload fixture query: ${operation}`);
    const [name, items] = field;
    return route.fulfill({
      json: { data: { [name]: { [items]: [], count: 0 } } },
    });
  });
  const sentFiles = [];
  const sentDestinations = [];
  const batchFolder = "/stash/uploads/batch";
  await page.route("**/booru-browser/directories?**", (route) => {
    const path = new URL(route.request().url()).searchParams.get("path");
    return route.fulfill({
      json: {
        directories: path === batchFolder ? [] : [batchFolder],
        parent: "",
      },
    });
  });
  let finishCurrent;
  const held = new Promise((resolve) => {
    finishCurrent = resolve;
  });
  await page.route("**/media-upload", async (route) => {
    const body = route.request().postData() ?? "";
    const name = /filename="([^"]+)"/.exec(body)?.[1];
    const destination = /name="destination"\r\n\r\n([^\r\n]+)/.exec(body)?.[1];
    assert.ok(name && destination, "Missing upload name or destination");
    sentFiles.push(name);
    sentDestinations.push(destination);
    if (name === "quick-first.png") await held;
    const path = `${destination}/${name}`;
    if (name === "retained.png") {
      return route.fulfill({
        status: 500,
        json: {
          error: "The file was imported, but metadata could not be applied.",
          savedPath: path,
          result: {
            kind: "image",
            id: "42",
            path,
          },
        },
      });
    }
    return route.fulfill({
      json: {
        kind: "image",
        id: "43",
        path,
      },
    });
  });
  const savedEvent = {
    type: "processing",
    savedPath: "/stash/uploads/remote.png",
  };
  await page.route("**/media-upload/url", (route) =>
    route.fulfill({
      contentType: "application/x-ndjson",
      body: `${JSON.stringify(savedEvent)}\n`,
    })
  );

  await page.goto(baseURL + "/upload-recovery");
  await page.getByRole("dialog").waitFor();
  const png = Buffer.from(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/lU8AAAAASUVORK5CYII=",
    "base64"
  );
  const files = ["retained.png", "pending.png"].map((name) => ({
    name,
    mimeType: "image/png",
    buffer: png,
  }));
  await page.locator('input[type="file"]').setInputFiles(files);
  await page
    .getByRole("button", { name: "Choose folder for 2 pending items…" })
    .click();
  const picker = page.getByRole("dialog");
  await picker.getByText("Choose folder for pending uploads").waitFor();
  const loadedFolder = page.waitForResponse((response) => {
    const url = new URL(response.url());
    return (
      url.pathname.endsWith("/booru-browser/directories") &&
      url.searchParams.get("path") === batchFolder
    );
  });
  await picker.getByRole("button", { name: batchFolder, exact: true }).click();
  await loadedFolder;
  await picker.getByRole("button", { name: "Use this folder" }).click();
  const importItems = (count) =>
    page.getByRole("button", { name: `Import ${count} item(s)`, exact: true });
  await importItems(2).click();

  const saved = page.locator(".media-upload-attention").filter({
    hasText: "Imported; needs attention",
  });
  await saved
    .getByText(batchFolder + "/retained.png", { exact: true })
    .waitFor();
  const open = saved.getByRole("link", { name: "Open in Stash", exact: true });
  assert.equal(await open.getAttribute("href"), "/images/42");
  assert.equal(await open.getAttribute("target"), "_blank");
  assert.deepEqual(sentFiles, ["retained.png"]);

  await importItems(1).click();
  await page.locator('a[href="/images/43"]').waitFor();
  assert.deepEqual(sentFiles, ["retained.png", "pending.png"]);
  assert.deepEqual(sentDestinations, [batchFolder, batchFolder]);

  await page
    .getByLabel("Or download from a direct image/video URL")
    .fill("https://example.org/remote.png");
  await page.getByRole("button", { name: "Add URL", exact: true }).click();
  await importItems(1).click();
  const interrupted = page.locator(".media-upload-attention").filter({
    hasText: "File saved; check import",
  });
  await interrupted.getByText("/stash/uploads/remote.png").waitFor();
  assert.equal(await interrupted.getByRole("link").count(), 0);
  assert.equal(await importItems(0).isDisabled(), true);

  const firstQuick = page.waitForRequest(
    (request) =>
      request.url().endsWith("/media-upload") &&
      request.postData()?.includes('filename="quick-first.png"')
  );
  try {
    await page.goto(baseURL + "/upload-recovery?quick=1");
    await firstQuick;
    await page
      .getByRole("button", { name: "Pause after current", exact: true })
      .click();
    assert.deepEqual(sentFiles.slice(2), ["quick-first.png"]);
  } finally {
    finishCurrent();
  }
  await page
    .getByText("Upload queue paused. Pending items stay queued.")
    .waitFor();
  assert.deepEqual(sentFiles.slice(2), ["quick-first.png"]);
  await page
    .getByRole("button", { name: "Resume 1 item(s)", exact: true })
    .click();
  await page.getByText(/Import complete.*2\/2 complete/).waitFor();
  assert.deepEqual(sentFiles.slice(2), ["quick-first.png", "quick-next.png"]);
  assert.deepEqual(sentDestinations.slice(2), [
    "/stash/uploads",
    "/stash/uploads",
  ]);
}
const formats = [
  {
    id: "webp",
    label: "WebP",
    family: "image",
    available: true,
    controls: ["quality", "lossless"],
    encoders: [{ id: "webp", label: "WebP", hardware: "cpu" }],
  },
  {
    id: "jxl",
    label: "JPEG XL",
    family: "image",
    available: true,
    controls: ["quality", "effort", "decodingSpeed"],
    decodingSpeedLevels: 4,
    encoders: [{ id: "cjxl", label: "cjxl", hardware: "cpu" }],
  },
  {
    id: "png",
    label: "PNG",
    family: "image",
    available: true,
    controls: [],
    encoders: [{ id: "png", label: "PNG", hardware: "cpu" }],
  },
  {
    id: "mp4",
    label: "MP4",
    family: "video",
    available: true,
    controls: ["quality"],
    encoders: [{ id: "h264", label: "H.264", hardware: "cpu" }],
  },
];
let currentPage;
try {
  console.log(`Browser: ${browser.version()}`);
  for (const [name, viewport] of [
    ["desktop", { width: 1440, height: 1000 }],
    ["mobile", { width: 390, height: 844 }],
  ]) {
    const page = await browser.newPage({ viewport });
    currentPage = page;
    const errors = [];
    page.on("pageerror", (error) => errors.push(error.message));
    page.on("console", (msg) => {
      if (/unmounted component|Maximum update depth/i.test(msg.text()))
        errors.push(msg.text());
    });
    const requests = [];
    const trashRequests = [];
    const budgetRequests = [];
    const GiB = 1024 ** 3;
    const budgetIDs = ["conversion_restore", "upscale_restore", "trash"];
    // Each cache's own limit, as its menu sets it (GiB; -1 is no limit).
    const own = {
      conversion_restore: 5,
      upscale_restore: 20,
      trash: 20,
    };
    const budgetStatus = (totalGiB, sizes = {}) => {
      const set = Object.values(sizes).filter((v) => v !== null);
      const share =
        (totalGiB - set.reduce((a, b) => a + b, 0)) /
        (budgetIDs.length - set.length);
      return {
        active: totalGiB > 0,
        totalGiB,
        caches: budgetIDs.map((id) => ({
          id,
          sizeGiB: sizes[id] ?? null,
          usageBytes: id === "trash" ? 3 * GiB : 0,
          limitBytes:
            totalGiB > 0
              ? Math.round((sizes[id] ?? share) * GiB)
              : own[id] * GiB,
          ownLimitBytes: own[id] < 0 ? -1 : own[id] * GiB,
        })),
      };
    };
    let budget = budgetStatus(0);
    let pixaiInstalled = true;
    let failLocal = false;
    let failConverterConfig = true;
    let holdNextConverterConfig = false;
    let releaseConverterConfig;
    let converterConfigStarted;
    let failReadiness = false;
    let holdNextLocalCheck = false;
    let releaseLocalCheck;
    let localCheckStarted;
    let holdStatus;
    let holdNextStatus = false;
    let statusStarted;
    let tagging = {
      threshold: 0.492,
      eva02Threshold: 0.35,
      limit: 50,
      filenameEnabled: true,
      filenameLayout: "[%artist%](%copyright%).%character%_%md5%.%ext%",
    };
    let worker = {
      url: "http://worker.invalid:8000",
      tokenConfigured: true,
      enabled: true,
      fallbackLocal: false,
    };
    let local = {
      waifu2xExecutable: "/usr/bin/waifu2x-ncnn-vulkan",
      waifu2xModels: "/models/cunet",
      seedVR2CLI: "",
      seedVR2Models: "",
      seedVR2Model: "",
      seedVR2Python: "",
      seedVR2BlocksToSwap: 0,
    };
    const config = {
      backend: "local",
      savings: { minimumSavedBytes: 4096, minimumSavedPercent: 0 },
      formatDefaults: { image: "webp", video: "mp4" },
      encodingDefaults: {
        image: { quality: 90, effort: 7 },
        video: { quality: 80, effort: 7 },
      },
    };
    const capability = (backend) => ({
      backend,
      formats,
      upscalers: [
        {
          id: "waifu2x",
          label: "waifu2x",
          available: true,
          cpu: true,
          notice: "Fixture model ready",
        },
        {
          id: "seedvr2",
          label: "SeedVR2",
          available: true,
          cpu: false,
          notice: "Fixture GPU model ready",
        },
      ],
    });
    const status = {
      installed: true,
      loaded: false,
      workerOK: true,
      backend: "remote",
      model: "EVA02",
      revision: "fixture",
      dimensions: 768,
      indexedImages: 42,
      totalImages: 60,
      modelPath: `/models/${"long-path-".repeat(20)}model.onnx`,
    };
    // Regression: upload settings handlers must snapshot checked during the
    // event, before React evaluates their state updater callbacks.
    let uploadSettings = {
      enabled: true,
      allowURL: true,
      allowFolderCreation: true,
      defaultDirectory: "",
      quickUpload: false,
      quickTagDefaults: false,
      quickConvertDefaults: false,
    };
    const uploadSettingsSaves = [];
    await page.route("**/media-upload/settings", (route) => {
      if (route.request().method() === "POST") {
        uploadSettings = route.request().postDataJSON();
        uploadSettingsSaves.push(uploadSettings);
      }
      return route.fulfill({ json: uploadSettings });
    });
    await page.route("**/booru-browser/sources", (route) =>
      route.fulfill({
        json: [
          {
            id: "danbooru",
            name: "Danbooru",
            engine: "danbooru",
            url: "https://danbooru.donmai.us",
            credentialsConfigured: false,
          },
          {
            id: "gelbooru",
            name: "Gelbooru",
            engine: "gelbooru",
            url: "https://gelbooru.com",
            credentialsConfigured: false,
          },
          {
            id: "rule34",
            name: "Rule34",
            engine: "gelbooru",
            url: "https://rule34.xxx",
            credentialsConfigured: false,
          },
          {
            id: "e621",
            name: "e621",
            engine: "e621",
            url: "https://e621.net",
            credentialsConfigured: true,
          },
          {
            id: "pixiv",
            name: "Pixiv",
            engine: "pixiv",
            url: "https://app-api.pixiv.net",
            credentialsConfigured: false,
          },
        ],
      })
    );
    await page.route(/\/(image|metadata)\//, async (route) => {
      const url = new URL(route.request().url());
      if (url.pathname.endsWith("/image/trash/thumbnail")) {
        // A 2x1 teal PNG preview.
        return route.fulfill({
          contentType: "image/png",
          body: Buffer.from(
            "iVBORw0KGgoAAAANSUhEUgAAAAIAAAABCAYAAAD0In+KAAAAEUlEQVR4nGNgYPj/PyM2D4gBAFsoBvlxIuu+AAAAAElFTkSuQmCC",
            "base64"
          ),
        });
      }
      const method = route.request().method();
      const body =
        method === "POST" ? route.request().postDataJSON() : undefined;
      requests.push({ path: url.pathname, search: url.search, method, body });
      if (url.pathname.endsWith("/image/cache-budget")) {
        if (body) {
          budgetRequests.push(body);
          const set = Object.values(body.sizes).filter((v) => v !== null);
          if (
            body.totalGiB > 0 &&
            set.reduce((a, b) => a + b, 0) > body.totalGiB
          )
            return route.fulfill({
              status: 400,
              body: "main cache too small: the set sizes add up to 12.00 GiB",
            });
          // With the main size off the rows are own limits.
          const next =
            body.totalGiB > 0
              ? budgetStatus(body.totalGiB, body.sizes)
              : undefined;
          const trashLimit = next
            ? next.caches.find((c) => c.id === "trash").limitBytes
            : (body.sizes.trash ?? -1) * GiB;
          if (!body.confirm && trashLimit >= 0 && trashLimit < 3 * GiB)
            return route.fulfill({
              status: 409,
              json: {
                trims: [
                  { id: "trash", usageBytes: 3 * GiB, limitBytes: trashLimit },
                ],
              },
            });
          if (!next)
            for (const [id, v] of Object.entries(body.sizes))
              if (v !== null || id === "trash") own[id] = v ?? -1;
          budget = next ?? budgetStatus(0);
        }
        return route.fulfill({ json: budget });
      }
      let data = {};
      if (url.pathname.endsWith("/image/trash")) {
        const item = (id, title, extra = {}) => ({
          id,
          kind: "image",
          mediaId: 7,
          title,
          deletedAt: "2026-12-10T12:00:00Z",
          state: "ready",
          size: 2048,
          paths: [`/library/${title.toLowerCase().replace(/ /g, "-")}.png`],
          fileKept: false,
          preview: id === "a",
          fullSize: id === "a",
          restoring: false,
          ...extra,
        });
        data = {
          settings: {
            enabled: true,
            retentionDays: 30,
            maxSizeGiB: Math.max(0, own.trash),
          },
          folder: "/cache/stashbooru-trash",
          usage: 4096,
          items: [
            item("a", "Beach sunset"),
            item("b", "Taken path", {
              error:
                "a file already exists at /library/taken-path.png; move it away first",
            }),
            item("c", "Kept file", { fileKept: true, size: 0 }),
            item("d", "Holiday clip", {
              kind: "scene",
              paths: ["/library/holiday-clip.mp4"],
            }),
          ],
          restored: {
            gone: { imageId: 12, skipped: ["tag 4", "stack 2"] },
            clip: { sceneId: 5, skipped: [] },
          },
        };
        trashRequests.push(body);
      } else if (url.pathname.endsWith("/remote-config")) {
        if (body)
          worker = {
            url: body.url,
            tokenConfigured: body.clearToken
              ? false
              : !!body.token || worker.tokenConfigured,
            enabled: body.enabled ?? worker.enabled,
            fallbackLocal: body.fallbackLocal ?? worker.fallbackLocal,
          };
        data = worker;
      } else if (url.pathname.endsWith("/camie/config")) {
        if (body) tagging = body;
        data = tagging;
      } else if (url.pathname.endsWith("/camie/status"))
        data = {
          ...status,
          model: "Camie",
          modelExists: true,
          modelSize: "full",
          metadataExists: true,
          metadataPath: "/models/camie.json",
          tagCount: 1000,
        };
      else if (url.pathname.endsWith("/pixai/status"))
        data = {
          ...status,
          installed: pixaiInstalled,
          workerOK: true,
          model: "PixAI",
          modelExists: true,
          runtimeExists: true,
        };
      else if (url.pathname.endsWith("/visual-similarity/status")) {
        if (holdNextStatus) {
          holdNextStatus = false;
          await new Promise((resolve) => {
            holdStatus = resolve;
            statusStarted?.();
          });
        }
        data = status;
      } else if (
        /\/(index|download|pixai\/install|camie\/install)$/.test(url.pathname)
      )
        data = { jobID: 71 };
      else if (url.pathname.endsWith("/upscale-restore"))
        data = { historyTotal: 2 };
      else if (url.pathname.endsWith("/upscaler-config")) {
        if (failLocal) {
          await route.fulfill({ status: 503, body: "Local setup unavailable" });
          return;
        }
        if (body)
          local = { ...body, waifu2xExecutable: body.waifu2xExecutable.trim() };
        data = local;
      } else if (url.pathname.endsWith("/converter")) {
        if (url.searchParams.has("capabilities")) {
          const isLocal = url.searchParams.get("backend") === "local";
          if (isLocal && holdNextLocalCheck) {
            holdNextLocalCheck = false;
            await new Promise((resolve) => {
              releaseLocalCheck = resolve;
              localCheckStarted?.();
            });
          }
          if (isLocal && failReadiness) {
            await route.fulfill({ status: 503, body: "Readiness unavailable" });
            return;
          }
          data = capability(isLocal ? "local" : "remote");
        } else if (url.searchParams.has("config")) {
          if (holdNextConverterConfig) {
            holdNextConverterConfig = false;
            await new Promise((resolve) => {
              releaseConverterConfig = resolve;
              converterConfigStarted?.();
            });
          }
          if (failConverterConfig) {
            await route.fulfill({
              status: 503,
              body: "Saved defaults unavailable",
            });
            return;
          }
          data = {
            config,
            inputFormats: [
              { id: "image", label: "Other images", family: "image" },
              { id: "video", label: "Other videos", family: "video" },
            ],
            outputFormats: formats,
          };
        } else if (body?.action === "save-defaults") {
          Object.assign(config, body);
          data = config;
        }
      } else if (url.pathname.includes("association"))
        data = {
          settings: {
            characters: true,
            artists: true,
            copyrights: true,
            tags: true,
          },
        };
      await route.fulfill({
        contentType: "application/json",
        body: JSON.stringify(data),
      });
    });
    await page.goto(
      `${baseURL}/settings?tab=${baseline ? "system" : "library"}&return=images%2F42`
    );
    if (baseline) {
      await page.locator("#inference-worker input[type=url]:enabled").waitFor();
      if (shots)
        await page.screenshot({ path: `${shots}/before-settings-${name}.png` });
      await page.close();
      continue;
    }
    await page.locator("#library-group-folders").waitFor();
    await openSettingsGroups(page);
    await page.locator("#inherit-character-ancestors").waitFor();
    assert.equal(
      requests.filter((r) => r.path.startsWith("/image/")).length,
      0,
      "unvisited processing settings must not contact workers"
    );

    // Search must locate settings in other tabs without mounting every panel.
    const settingsSearch = page.getByRole("searchbox", {
      name: "Find a setting",
    });
    await settingsSearch.fill("converter");
    const converterResult = page
      .locator("#settings-search-results a")
      .filter({ hasText: "Media converter and format rules" });
    assert.match(
      (await converterResult.getAttribute("href")) ?? "",
      /tab=processing.*#media-converter$/
    );
    // Media uploads left Experimental for Library; search must follow it.
    await settingsSearch.fill("media uploads");
    const uploadResult = page
      .locator("#settings-search-results a")
      .filter({ hasText: "Media uploads" });
    assert.match(
      (await uploadResult.getAttribute("href")) ?? "",
      /tab=library.*#library-media-uploads$/
    );
    await settingsSearch.fill("image titles");
    await page
      .locator("#settings-search-results a")
      .filter({ hasText: "Image titles" })
      .click();
    await page.waitForURL(/tab=interface.*#image-filename-display$/);
    await page.locator("#image-filename-display").waitFor();
    await settingsSearch.fill("not-a-real-setting-xyz");
    await page.getByText("No matching settings.", { exact: true }).waitFor();
    await settingsSearch.fill("");

    // Interface and System fold into groups that remember their last state.
    // Customisation (CSS/JS) and its search results need Advanced mode;
    // custom localisation stays available in General.
    await settingsSearch.fill("custom css");
    await page.getByText("No matching settings.", { exact: true }).waitFor();
    await settingsSearch.fill("");
    const groups = () =>
      page
        .locator(".tab-pane.active details.settings-disclosure")
        .evaluateAll((els) => els.map((el) => [el.id, el.open]));
    await chooseSection(page, "interface");
    await page
      .locator("#interface-group-general")
      .waitFor({ state: "attached" });
    // Lists was opened by the Image titles result above and stays open.
    assert.deepEqual(await groups(), [
      ["interface-group-general", false],
      ["interface-group-lists", true],
      ["interface-group-videos", false],
      ["interface-group-images", false],
    ]);
    assert.equal(
      await page
        .locator("#interface-group-general #interface-custom-locales")
        .count(),
      1
    );
    // Copyrights has its own Menu items switch instead of following Tags.
    assert.deepEqual(
      await page
        .locator('#interface-group-general input[id^="menu-items-"]')
        .evaluateAll((els) => els.map((el) => el.id).slice(-2)),
      ["menu-items-copyrights", "menu-items-tags"]
    );
    await page.locator("#interface-group-videos > summary").click();
    // The toggle event (and its save) fires after the click.
    await page.waitForFunction(
      (value) =>
        localStorage.getItem("settings-group-open:interface-group-videos") ===
        value,
      "1"
    );
    await page.reload();
    await page
      .locator("#interface-group-general")
      .waitFor({ state: "attached" });
    assert.deepEqual(
      (await groups()).map(([, open]) => open),
      [false, true, true, false]
    );
    await page.locator("#interface-group-videos > summary").click();
    // The toggle event (and its save) fires after the click.
    await page.waitForFunction(
      (value) =>
        localStorage.getItem("settings-group-open:interface-group-videos") ===
        value,
      null
    );
    await page.reload();
    await page
      .locator("#interface-group-general")
      .waitFor({ state: "attached" });
    assert.deepEqual(
      (await groups()).map(([, open]) => open),
      [false, true, false, false]
    );
    await chooseSection(page, "system");
    await page.locator("#system-group-storage").waitFor({ state: "attached" });
    assert.deepEqual(await groups(), [
      ["system-group-storage", false],
      ["system-group-video", false],
      ["system-group-performance", false],
      ["system-group-security", false],
    ]);
    // Within these groups a description sits behind a help button beside its
    // heading; consequence warnings (restarts, moving data) stay visible.
    await page.locator("#system-group-storage > summary").click();
    await page
      .getByText(/WARNING: storing the database/)
      .first()
      .waitFor();
    // Cache sizes: a too-small main size is refused, a smaller limit asks
    // before trimming, and the trash size then follows the main size.
    // Settings › System no longer holds the Trash options; they are on
    // Tasks, where the size limit links to the shared sizes while it keeps
    // its own.
    assert.equal(await active(page).locator("#trash").count(), 0);
    await chooseSection(page, "tasks");
    assert.equal(
      await page.locator("#trash-max-size").isDisabled(),
      false,
      "Trash size is editable while the main size is off"
    );
    assert.equal(
      await page
        .locator("#trash .cache-budget-note-own a")
        .getAttribute("href"),
      "/settings?tab=system#cache-sizes"
    );
    await chooseSection(page, "system");
    const caches = page.locator("#cache-sizes");
    await caches.locator(".cache-budget-table tbody tr").nth(2).waitFor();
    // The Trash row links to its own limit on Tasks.
    assert.deepEqual(
      await caches
        .locator(".cache-budget-own-link")
        .evaluateAll((links) =>
          links.map((a) => [
            a.closest("tr").dataset.cache,
            a.getAttribute("href"),
          ])
        ),
      [["trash", "/settings?tab=tasks#trash"]]
    );
    const restoreRow = caches.getByLabel(
      "Size of Conversion restore copies in GiB"
    );
    const trashRow = caches.getByLabel("Size of Trash in GiB");
    // Off: each row is that cache's own limit, as its menu shows it.
    assert.equal(await restoreRow.inputValue(), "5");
    assert.equal(await trashRow.inputValue(), "20");
    await caches.locator("#cache-budget-total").fill("10");
    await caches
      .getByLabel("Size of Conversion restore copies in GiB")
      .fill("12");
    await caches.locator(".cache-budget-save").click();
    await caches.getByText(/main cache too small/).waitFor();
    await caches
      .getByLabel("Size of Conversion restore copies in GiB")
      .fill("6");
    // Turning it on starts from the own limits; clear rows to share.
    for (const id of ["Upscaling restore copies", "Trash"])
      await caches.getByLabel(`Size of ${id} in GiB`).fill("");
    let trimPrompt = "";
    page.once("dialog", (dialog) => {
      trimPrompt = dialog.message();
      return dialog.accept();
    });
    await Promise.all([
      page.waitForResponse(
        (r) =>
          r.url().endsWith("/image/cache-budget") &&
          r.request().method() === "POST" &&
          r.status() === 200
      ),
      caches.locator(".cache-budget-save").click(),
    ]);
    assert.match(trimPrompt, /Trash: 3 GiB used, limit 2 GiB/);
    assert.deepEqual(budgetRequests.at(-1), {
      totalGiB: 10,
      sizes: {
        conversion_restore: 6,
        upscale_restore: null,
        trash: null,
      },
      confirm: true,
    });
    await caches.scrollIntoViewIfNeeded();
    if (shots)
      await page.screenshot({ path: `${shots}/cache-sizes-${name}.png` });
    // The Trash row opens the Trash options on Tasks.
    await caches.locator('tr[data-cache="trash"] a').click();
    await page.waitForURL(/tab=tasks#trash$/);
    await page
      .locator("#trash")
      .getByText(/Part of the main cache size/)
      .waitFor();
    // The trash's size box is its Cache sizes row: saving it keeps the
    // other sizes, asks before trimming, and the row follows.
    assert.equal(await page.locator("#trash-max-size").inputValue(), "");
    await page.locator("#trash-max-size").fill("2.5");
    page.once("dialog", (dialog) => dialog.accept());
    await Promise.all([
      page.waitForResponse(
        (r) =>
          r.url().endsWith("/image/cache-budget") &&
          r.request().method() === "POST" &&
          r.status() === 200
      ),
      page.locator("#trash").getByRole("button", { name: "Save" }).click(),
    ]);
    assert.deepEqual(budgetRequests.at(-1), {
      totalGiB: 10,
      sizes: {
        conversion_restore: 6,
        upscale_restore: null,
        trash: 2.5,
      },
      confirm: true,
    });
    await chooseSection(page, "system");
    await page.waitForFunction(
      () =>
        document.querySelector(
          '#cache-sizes [aria-label="Size of Trash in GiB"]'
        )?.value === "2.5"
    );
    // Clearing the main size shows the own limits again (not the shares);
    // setting it again shows the saved sizes.
    await caches.locator("#cache-budget-total").fill("");
    assert.equal(await restoreRow.inputValue(), "5");
    assert.equal(await trashRow.inputValue(), "20");
    await caches.locator("#cache-budget-total").fill("10");
    assert.equal(await restoreRow.inputValue(), "6");
    assert.equal(await trashRow.inputValue(), "2.5");
    await chooseSection(page, "tasks");
    const trashOptions = page.locator("#trash");
    await trashOptions.locator(".trash-usage").getByText("4 items").waitFor();
    await page.locator("#trash-retention-days").fill("7");
    let limitPrompt = "";
    page.once("dialog", (dialog) => {
      limitPrompt = dialog.message();
      return dialog.dismiss();
    });
    const settingsPosts = trashRequests.filter((r) => r?.action).length;
    await trashOptions.getByRole("button", { name: "Save" }).click();
    await page.waitForFunction(() => true);
    assert.match(limitPrompt, /permanently/);
    assert.equal(
      trashRequests.filter((r) => r?.action).length,
      settingsPosts,
      "A dismissed prompt saves nothing"
    );
    await page.locator("#trash-retention-days").fill("30");

    // The Trash page: a card grid like Images, with selection and zoom.
    await trashOptions.locator(".trash-open").click();
    await page.waitForURL(/\/trash$/, { waitUntil: "commit" });
    const trash = page.locator("#trash-page");
    await trash.locator(".trash-gallery").waitFor();
    assert.equal(
      await trash.locator('a[href="/settings?tab=tasks#trash"]').count(),
      1,
      "The Trash page links to its options on Tasks"
    );
    assert.equal(await trash.locator(".trash-card").count(), 4);
    await trash.getByText("move it away first").waitFor();
    // Videos share the page, marked and linked back to the Video.
    assert.equal(await trash.locator(".trash-card-kind").count(), 1);
    assert.equal(
      await trash.locator("a[href$='/scenes/5']").count(),
      1,
      "A restored Video links to its page"
    );
    await page.waitForFunction(() => {
      const img = document.querySelector("#trash-page .trash-card img");
      return img?.complete && img.naturalWidth > 0;
    });
    assert.equal(await trash.locator(".trash-card-placeholder").count(), 3);
    assert.match(
      (await trash
        .locator(".trash-card")
        .first()
        .locator("a[href*='trash/thumbnail']")
        .first()
        .getAttribute("href")) ?? "",
      /full=1/,
      "Clicking a picture opens the file, not the thumbnail"
    );
    await trash.locator(".trash-restored").first().waitFor();
    assert.equal(await trash.locator(".trash-restored").count(), 2);
    await trash.getByText("tag 4, stack 2").waitFor();
    await trash.getByText(/until the file is scanned again/).waitFor();
    await Promise.all([
      page.waitForResponse(
        (r) =>
          r.url().endsWith("/image/trash") && r.request().method() === "POST"
      ),
      trash.getByRole("button", { name: "Restore Beach sunset" }).click(),
    ]);
    assert.ok(
      trashRequests.some((r) => r?.action === "restore" && r.id === "a"),
      "Restore posts the item"
    );
    // Shift-click selects a range; the selection restores together.
    const checks = trash.locator(".trash-card .card-check");
    await checks.nth(0).click();
    await checks.nth(2).click({ modifiers: ["Shift"] });
    const restoreAll = trash.getByRole("button", { name: "Restore 3" });
    await restoreAll.waitFor();
    const before = trashRequests.length;
    await restoreAll.click();
    await page.waitForFunction(
      () =>
        !document.querySelector(
          "#trash-page .trash-selection-actions button:disabled"
        )
    );
    assert.deepEqual(
      trashRequests
        .slice(before)
        .filter((r) => r?.action === "restore")
        .map((r) => r.id),
      ["a", "b", "c"]
    );
    // Zoom changes the card size, as on Images; phones show one column.
    if (name === "desktop") {
      const cardWidth = () =>
        trash
          .locator(".trash-card")
          .first()
          .evaluate((n) => n.offsetWidth);
      const narrow = await cardWidth();
      await trash.locator(".zoom-slider").fill("3");
      await page.waitForFunction(
        (w) =>
          document.querySelector("#trash-page .trash-card").offsetWidth !== w,
        narrow
      );
    }
    if (shots) await page.screenshot({ path: `${shots}/trash-${name}.png` });
    await page.goBack();
    await page.locator("#trash .trash-usage").waitFor();
    // The old System link still lands on the Trash options.
    await page.goto(`${baseURL}/settings?tab=system#trash`);
    await page.waitForURL(/tab=tasks#trash$/);
    await page.locator("#trash .trash-usage").waitFor();
    await page.locator("#tasks-trash > summary").click();
    await chooseSection(page, "system");
    await page.locator("#system-group-storage > summary").click();
    await chooseSection(page, "interface");
    await page.locator("#interface-group-general > summary").click();
    const sfw = page
      .locator(".setting")
      .filter({ has: page.locator("#sfw-content-mode") });
    const sfwHelp = "Enable if using stash to store SFW content";
    await sfw.waitFor();
    assert.equal(await sfw.getByText(sfwHelp, { exact: false }).count(), 0);
    await sfw.getByRole("button", { name: "Help", exact: true }).click();
    await page
      .locator(".setting-help-popover")
      .getByText(sfwHelp, { exact: false })
      .waitFor();
    assert.equal(await page.locator("#sfw-content-mode").isChecked(), false);
    // The help button toggles its popover closed again.
    await sfw.getByRole("button", { name: "Help", exact: true }).click();
    await page.locator(".setting-help-popover").waitFor({ state: "detached" });
    // The Organized flag is off until turned on here, and the choice saves.
    const organized = page.locator("#organized-enabled");
    assert.equal(await organized.isChecked(), false);
    await organized.check({ force: true });
    await page.waitForFunction(() =>
      window.settingsFixture.changes.some(
        (change) => change.ui?.organizedEnabled === true
      )
    );
    await organized.uncheck({ force: true });
    await page.waitForFunction(() =>
      window.settingsFixture.changes.some(
        (change) => change.ui?.organizedEnabled === false
      )
    );
    await page.locator("#interface-group-general > summary").click();

    // Experimental results stay out of search until Advanced mode is on.
    await settingsSearch.fill("p12");
    await page.getByText("No matching settings.", { exact: true }).waitFor();
    await settingsSearch.fill("");
    // A bookmark still opens the tab, with a way to turn Advanced mode on.
    await page.goto(`${baseURL}/settings?tab=experimental`);
    await page
      .getByRole("button", { name: "Turn on Advanced mode", exact: true })
      .click();
    await page.locator("#experimental-storage-assess").waitFor();
    await chooseSection(page, "interface");
    await page.locator("#image-filename-display").waitFor();
    // P12/P13 tools are only on Experimental; direct old Task bookmarks
    // and the Settings search must both reach the same lazy-mounted page.
    await settingsSearch.fill("p12");
    await page
      .locator("#settings-search-results a")
      .filter({ hasText: "P12/P13 image storage experiments" })
      .click();
    await page.waitForURL(/tab=experimental.*#experimental-image-storage$/);
    await page.locator("#experimental-storage-assess").waitFor();
    assert.equal(
      await page.locator("#experimental-storage-candidates").count(),
      1
    );
    // Media uploads live on Library, not Experimental. Every toggle must work
    // without dereferencing a nulled event.currentTarget.
    assert.equal(
      await active(page).locator("#library-media-uploads").count(),
      0
    );
    await chooseSection(page, "library");
    await page.locator("#library-media-uploads > summary").click();
    const uploadEnabled = page.locator("#library-enable-uploads");
    await page.locator("label[for='library-enable-uploads']").click();
    assert.equal(await uploadEnabled.isChecked(), false);
    await page.locator("label[for='library-enable-uploads']").click();
    await page.locator("label[for='library-enable-url-imports']").click();
    await page
      .locator("label[for='library-enable-upload-folder-creation']")
      .click();
    await page.locator("label[for='library-enable-quick-upload']").click();
    await page
      .locator("label[for='library-quick-upload-tag-defaults']")
      .click();
    await page
      .locator("label[for='library-quick-upload-conversion-defaults']")
      .click();
    await page.getByRole("button", { name: "Save upload settings" }).click();
    await page.getByText("Media upload settings saved.").waitFor();
    assert.equal(uploadSettingsSaves.length, 1);
    assert.deepEqual(uploadSettingsSaves[0], {
      enabled: true,
      allowURL: false,
      allowFolderCreation: false,
      defaultDirectory: "",
      quickUpload: true,
      quickTagDefaults: true,
      quickConvertDefaults: true,
    });
    assert.deepEqual(errors, [], errors.join("\\n"));

    await chooseSection(page, "tasks");
    await page.locator("#tasks-library").waitFor();
    assert.equal(await active(page).locator("#video-overlap-task").count(), 0);
    assert.equal(
      await active(page).locator("#image-storage-estimate-task").count(),
      0
    );
    await page.goto(
      `${baseURL}/settings?tab=tasks&return=images%2F42#image-storage-estimate-task`
    );
    await page.waitForURL(/tab=experimental.*#image-storage-estimate-task$/);
    await setAdvanced(page, true);
    await page.locator("#image-storage-estimate-task").waitFor();
    await page.waitForFunction(
      () => document.querySelector("#experimental-storage-assess")?.open
    );
    assert.equal(new URL(page.url()).searchParams.get("return"), "images/42");
    await setAdvanced(page, false);
    await chooseSection(page, "library");
    await openSettingsGroups(page);
    await page.locator("#inherit-character-ancestors").waitFor();

    const chooser = page.locator("#settings-section");
    assert.equal(
      await page
        .getByRole("combobox", { name: "Settings section", exact: true })
        .count(),
      name === "mobile" ? 1 : 0
    );
    const desktopLinks = page.locator(
      "#settings-menu-container .nav-link:visible"
    );
    // Experimental is hidden until Advanced mode is on.
    assert.equal(await desktopLinks.count(), name === "mobile" ? 0 : 9);
    assert.equal(await chooser.isVisible(), name === "mobile");
    assert.equal(await chooser.inputValue(), "library");
    assert.equal(
      await page.locator("#settings-menu-container .nav-link.active").count(),
      1
    );
    assert.equal(
      await page
        .locator("#settings-menu-container .nav-link.active")
        .textContent(),
      "Library"
    );
    assert.deepEqual(
      await chooser
        .locator("option")
        .evaluateAll((options) => options.map((option) => option.value)),
      [
        "tasks",
        "library",
        "processing",
        "interface",
        "metadata-providers",
        "services",
        "system",
        "plugins",
        "about",
      ]
    );
    if (name === "mobile") {
      // Native select supports keyboard navigation without exposing hidden links.
      await chooser.focus();
      await chooser.press("Home");
      await chooser.press("Enter");
      await page.waitForURL(/tab=tasks/);
      assert.equal(await chooser.inputValue(), "tasks");
      await page.goBack();
      await page.waitForURL(/tab=library/);
      assert.equal(await chooser.inputValue(), "library");
    }
    await page.locator("#advanced-settings").focus();
    await page.locator("#advanced-settings").press("Space");
    await page.waitForFunction(() =>
      window.settingsFixture.changes.some(
        (change) => change.ui?.advancedMode === true
      )
    );
    assert.equal(
      await chooser.locator('option[value="experimental"]').count(),
      1
    );
    // Advanced mode adds the Customisation group (CSS/JS) and its search results.
    await chooseSection(page, "interface");
    await page
      .locator("#interface-group-customisation #interface-custom-css")
      .waitFor({ state: "attached" });
    assert.equal(
      await page
        .locator("#interface-group-customisation #interface-custom-locales")
        .count(),
      0
    );
    await page
      .getByRole("searchbox", { name: "Find a setting" })
      .fill("custom css");
    await page
      .locator("#settings-search-results a")
      .filter({ hasText: "Custom CSS" })
      .waitFor();
    await page.getByRole("searchbox", { name: "Find a setting" }).fill("");
    await chooseSection(page, "processing");
    await openSettingsGroups(page);
    assert.equal(new URL(page.url()).searchParams.get("return"), "images/42");
    await page
      .getByRole("button", { name: "Save tagging defaults", exact: true })
      .waitFor();
    await page.locator("#inference-worker-url:enabled").waitFor();
    if (shots)
      for (const group of ["worker", "similarity", "conversion"])
        await shootProcessingGroup(
          page,
          group,
          `${shots}/processing-${group}-${name}.png`
        );
    assert.equal(
      await active(page)
        .getByRole("button", { name: "Save tagging defaults", exact: true })
        .count(),
      1
    );
    // Upscaling moved to Experimental.
    assert.equal(await active(page).locator("#media-upscaling").count(), 0);
    assert.equal(
      await active(page).locator("#processing-group-upscaling").count(),
      0
    );
    // Optional taggers are one compact row each: status, one action, help
    // icon to the manual, and closed details. Refresh status covers all.
    // PixAI setup lives on Experimental and is not checked from here.
    const camie = page.locator("#camie-model");
    await camie.locator(".processing-status").waitFor();
    assert.equal(await camie.getByRole("button").count(), 1);
    assert.equal(await camie.locator("details[open]").count(), 0);
    assert.equal(
      await camie.locator('a[href$="/help/Processing.md"]').count(),
      1
    );
    // Model size: full-size by default with the trade-off in its help; the
    // EVA02 picker is hidden for a remote worker (set up with a flag there).
    const camieSize = camie.locator("#camie-model-size");
    assert.equal(await camieSize.inputValue(), "full");
    await camie
      .getByText(/0\.53 s instead of 0\.41 s on a 4-core CPU/)
      .waitFor();
    assert.equal(await active(page).locator("#eva02-model-size").count(), 0);
    assert.equal(
      await active(page)
        .getByText(/--download-model --model-size half/)
        .count(),
      1
    );
    // Picking the other size offers a switch, which installs that size.
    await camieSize.selectOption("half");
    const camieSwitch = camie.getByRole("button", {
      name: "Switch to half-size (0.39 GB)",
    });
    await camieSwitch.waitFor();
    await camieSize.selectOption("full");
    assert.equal(await camieSwitch.count(), 0);
    assert.equal(
      await page.locator(".tab-pane.active #pixai-model").count(),
      0
    );
    const pixaiChecks = () =>
      requests.filter((request) => request.path.endsWith("/pixai/status"))
        .length;
    assert.equal(pixaiChecks(), 0);
    await chooseSection(page, "experimental");
    const pixaiSection = page.locator("#experimental-pixai");
    await pixaiSection.waitFor();
    assert.equal(pixaiChecks(), 0);
    await pixaiSection.locator(":scope > summary").click();
    const pixai = pixaiSection.locator("#pixai-model");
    await pixai.locator(".processing-status").waitFor();
    assert.equal(pixaiChecks(), 1);
    assert.equal(
      await pixaiSection.locator("#experimental-pixai-enabled").isChecked(),
      false
    );
    await page.locator("#experimental-mask-restoration").waitFor();
    await pixai
      .getByRole("button", { name: "Delete PixAI model and runtime" })
      .waitFor();
    if (shots)
      await page.screenshot({ path: `${shots}/settings-pixai-${name}.png` });
    // Installing PixAI also turns its tagging switch on.
    pixaiInstalled = false;
    await pixai
      .getByRole("button", { name: "Delete PixAI model and runtime" })
      .waitFor();
    await pixaiSection
      .getByRole("button", { name: "Refresh PixAI status", exact: true })
      .click();
    await pixai.getByRole("button", { name: /^Install PixAI/ }).click();
    await page.waitForFunction(() =>
      window.settingsFixture.changes.some(
        (change) => change.ui?.pixaiEnabled === true
      )
    );
    await page.waitForURL(/tab=tasks/);
    pixaiInstalled = true;
    await chooseSection(page, "experimental");
    await pixaiSection.locator(":scope > summary").click();
    await chooseSection(page, "processing");
    assert.equal(
      await page
        .getByRole("button", { name: /^Refresh (Camie|PixAI)/ })
        .count(),
      0
    );
    await page.waitForFunction(
      () =>
        getComputedStyle(document.querySelector(".tab-pane.active")).opacity ===
        "1"
    );
    assert.equal(await page.locator("#advanced-settings").isChecked(), true);
    if (name === "mobile") {
      await page.evaluate(() => window.scrollTo(0, 0));
      const contentTop = await page
        .locator("#settings-container")
        .evaluate((element) => element.getBoundingClientRect().top);
      assert.notEqual(
        await chooser.evaluate(
          (element) => getComputedStyle(element).backgroundColor
        ),
        "rgb(255, 255, 255)"
      );
      assert.ok(
        contentTop >= 0 && contentTop < 300,
        `Settings content starts at ${contentTop}px`
      );
      if (shots)
        await page.screenshot({ path: `${shots}/compact-settings-mobile.png` });
    }
    await page.locator("#inference-worker").scrollIntoViewIfNeeded();
    const remoteEnabled = page.locator("#inference-worker-enabled");
    const fallbackLocal = page.locator("#inference-worker-fallback-local");
    assert.equal(await remoteEnabled.isChecked(), true);
    assert.equal(await fallbackLocal.isChecked(), false);
    // Native BooleanSetting switches, toggled like the other settings rows.
    await remoteEnabled.uncheck({ force: true });
    await fallbackLocal.check({ force: true });
    assert.equal(await remoteEnabled.isChecked(), false);
    assert.equal(await fallbackLocal.isChecked(), true);
    const savedWorker = page.waitForResponse(
      (response) =>
        response.url().endsWith("/remote-config") &&
        response.request().method() === "POST"
    );
    await page
      .getByRole("button", { name: "Save worker", exact: true })
      .click();
    await savedWorker;
    assert.equal(worker.enabled, false);
    assert.equal(worker.fallbackLocal, true);
    assert.equal(worker.url, "http://worker.invalid:8000");
    assert.equal(worker.tokenConfigured, true);
    if (shots)
      await page.screenshot({
        path: `${shots}/processing-settings-${name}.png`,
      });

    // Recover an initial defaults read without refreshing Settings or its drafts.
    const converter = page.locator("#media-converter");
    const retryDefaults = converter.getByRole("button", {
      name: "Retry loading defaults",
      exact: true,
    });
    const converterReads = () =>
      requests.filter(
        (r) => r.path.endsWith("/converter") && r.search === "?config=1"
      ).length;
    await retryDefaults.waitFor();
    assert.equal(
      await converter.getByLabel("Run on", { exact: true }).isDisabled(),
      true
    );
    assert.equal(
      await converter
        .getByRole("button", { name: "Save conversion defaults", exact: true })
        .count(),
      0
    );
    if (shots) {
      await converter.evaluate((element) =>
        element.scrollIntoView({ block: "start" })
      );
      await page.screenshot({
        path: `${shots}/converter-load-error-${name}.png`,
      });
    }
    const failedRetry = page.waitForResponse(
      (response) =>
        response.url().endsWith("/converter?config=1") &&
        response.status() === 503
    );
    await retryDefaults.focus();
    await retryDefaults.press("Enter");
    await failedRetry;
    await converter
      .locator("button:enabled")
      .filter({ hasText: "Retry loading defaults" })
      .waitFor();
    assert.equal(converterReads(), 2, "a failed retry must stay retryable");
    const urlBeforeRetry = page.url();
    const writesBeforeRetry = requests.filter(
      (r) => r.method === "POST"
    ).length;
    failConverterConfig = false;
    holdNextConverterConfig = true;
    const configRetryStarted = new Promise((resolve) => {
      converterConfigStarted = resolve;
    });
    await retryDefaults.click();
    await configRetryStarted;
    assert.equal(await retryDefaults.isDisabled(), true);
    await converter
      .getByRole("status")
      .getByText("Loading conversion defaults…")
      .waitFor();
    await page
      .getByLabel("EVA02 tagging threshold", { exact: true })
      .fill("0.55");
    releaseConverterConfig();
    await converter.locator("#converter-default-backend:enabled").waitFor();
    if (shots)
      await shootProcessingGroup(
        page,
        "conversion",
        `${shots}/processing-conversion-loaded-${name}.png`
      );
    assert.equal(
      await converter.getByLabel("Run on", { exact: true }).inputValue(),
      "local"
    );
    // Less frequently used savings settings stay available on demand.
    const advancedDefaults = converter.locator(
      "#converter-advanced-defaults > summary"
    );
    assert.equal(
      await converter
        .getByLabel("Minimum saved bytes", { exact: true })
        .isVisible(),
      false
    );
    await advancedDefaults.click();
    assert.equal(
      await converter
        .getByLabel("Minimum saved bytes", { exact: true })
        .inputValue(),
      "4096"
    );
    assert.equal(
      await retryDefaults.count(),
      0,
      "retry must disappear after successful load"
    );
    assert.equal(converterReads(), 3);
    assert.equal(page.url(), urlBeforeRetry);
    assert.equal(
      requests.filter((r) => r.method === "POST").length,
      writesBeforeRetry,
      "retry must only read defaults"
    );
    assert.equal(
      await page
        .getByLabel("EVA02 tagging threshold", { exact: true })
        .inputValue(),
      "0.55"
    );
    await converter
      .getByLabel("Minimum saved bytes", { exact: true })
      .fill("8192");
    // The default presentation is compact. Technical values remain editable
    // on demand and their stored values survive hiding the advanced columns.
    const advancedRuleToggle = converter.getByRole("button", {
      name: "Show advanced rule options",
      exact: true,
    });
    const imageQuality = converter.getByLabel("quality for image", {
      exact: true,
    });
    assert.equal(await imageQuality.isVisible(), false);
    await advancedRuleToggle.click();
    assert.equal(await imageQuality.isVisible(), true);
    assert.equal(await imageQuality.inputValue(), "90");
    // Auto effort appears only for JPEG XL rules and takes over the number.
    const imageOutput = converter.getByLabel("Output format for Other images", {
      exact: true,
    });
    const imageEffort = converter.getByLabel("effort for image", {
      exact: true,
    });
    const imageAutoEffort = converter.getByLabel(
      "Auto JPEG XL effort for image",
      { exact: true }
    );
    assert.equal(await imageAutoEffort.count(), 0);
    await imageOutput.selectOption("jxl");
    await imageAutoEffort.check();
    assert.equal(await imageEffort.isDisabled(), true);
    await imageOutput.selectOption("webp");
    assert.equal(await imageAutoEffort.count(), 0);
    assert.equal(await imageEffort.isDisabled(), false);
    await converter
      .getByRole("button", { name: "Hide advanced rule options", exact: true })
      .click();
    assert.equal(await imageQuality.isVisible(), false);

    // A rule can be paused without dropping its saved output or encoder settings.
    const imageRule = converter.getByRole("checkbox", {
      name: "Enable image format rule",
    });
    assert.equal(await imageRule.isChecked(), true);
    assert.equal(
      await page
        .locator('.processing-settings-nav a[href="/help/Processing.md"]')
        .count(),
      1
    );
    await imageRule.uncheck();
    await converter
      .getByRole("button", { name: "Save conversion defaults", exact: true })
      .click();
    await page
      .getByText("Saved media conversion defaults.", { exact: true })
      .waitFor();
    assert.equal(config.formatRulesEnabled.image, false);
    assert.equal(config.formatDefaults.image, "webp");
    assert.equal(config.encodingDefaults.image.quality, 90);
    // Auto is not saved for a rule whose output is no longer JPEG XL.
    assert.equal(config.encodingDefaults.image.autoEffort, false);

    // A status refresh must not discard an unsaved tagging draft.
    await page
      .getByLabel("EVA02 tagging threshold", { exact: true })
      .fill("0.6");
    await page
      .getByLabel("Filename layout", { exact: true })
      .fill("%character%_%md5%.%ext%");
    await page
      .getByRole("button", { name: "Refresh status", exact: true })
      .click();
    await page.locator("#tagging-eva02-threshold:enabled").waitFor();
    assert.equal(
      await page
        .getByLabel("EVA02 tagging threshold", { exact: true })
        .inputValue(),
      "0.6"
    );
    await page
      .getByRole("button", { name: "Save tagging defaults", exact: true })
      .click();
    await page.getByText("Saved tagging defaults.", { exact: true }).waitFor();
    assert.equal(tagging.eva02Threshold, 0.6);
    assert.equal(tagging.filenameLayout, "%character%_%md5%.%ext%");
    // MD5 lookup sites: MD5-capable Booru sources only, the original sites
    // ticked by default, Rule34 unavailable without its API key.
    const sites = page.locator(".booru-lookup-sites");
    await sites.locator("#booru-lookup-site-e621").waitFor();
    assert.equal(await sites.locator("#booru-lookup-site-pixiv").count(), 0);
    assert.equal(
      await sites.locator("#booru-lookup-site-danbooru").isChecked(),
      true
    );
    assert.equal(
      await sites.locator("#booru-lookup-site-rule34").isDisabled(),
      true
    );
    await sites.locator("#booru-lookup-site-gelbooru").uncheck();
    await sites.locator("#booru-lookup-site-e621").check();
    await page
      .getByRole("button", { name: "Save tagging defaults", exact: true })
      .click();
    await page
      .getByText("Saved tagging defaults.", { exact: true })
      .first()
      .waitFor();
    assert.deepEqual(tagging.booruLookupSources, ["danbooru", "e621"]);
    // The numbered order is the lookup priority and can be changed.
    // Either by the grip, or with a mouse from anywhere on the row; the site
    // stays ticked when the drag ends on its own checkbox label.
    const site = (id) =>
      sites.locator(".booru-lookup-site", {
        has: page.locator(`#booru-lookup-site-${id}`),
      });
    await dragReorder(
      page,
      site("e621").locator(".reorder-handle"),
      site("danbooru"),
      {
        touch: viewport.width < 500,
        shot: process.env.STASH_BROWSER_SCREENSHOTS
          ? path.join(
              process.env.STASH_BROWSER_SCREENSHOTS,
              `md5-site-order-${viewport.width}.png`
            )
          : undefined,
      }
    );
    assert.match(
      await sites.locator(".booru-lookup-site").first().innerText(),
      /^1\. e621/i
    );
    await dragReorder(page, site("danbooru").locator("label"), site("e621"));
    assert.match(
      await sites.locator(".booru-lookup-site").first().innerText(),
      /^1\. danbooru/i
    );
    assert.equal(
      await sites.locator("#booru-lookup-site-danbooru").isChecked(),
      true
    );
    await site("e621").locator(".reorder-handle").press("ArrowUp");
    assert.match(
      await sites.locator(".booru-lookup-site").first().innerText(),
      /^1\. e621/i
    );
    await page
      .getByRole("button", { name: "Save tagging defaults", exact: true })
      .click();
    await page
      .getByText("Saved tagging defaults.", { exact: true })
      .first()
      .waitFor();
    assert.deepEqual(tagging.booruLookupSources, ["e621", "danbooru"]);
    // Duplicate detection: on by default with every mode; the modes follow
    // the main switch and each saves on its own.
    const reversedNames = page.locator("#tagging-duplicates-reversed");
    const onePerson = page.locator("#tagging-duplicates-one-person");
    assert.equal(await reversedNames.isChecked(), true);
    assert.equal(await onePerson.isChecked(), true);
    await onePerson.uncheck();
    // The row label toggles the switch, like the switch's own label.
    await page
      .locator('label[for="tagging-duplicates-enabled"]')
      .first()
      .click();
    assert.equal(
      await page.locator("#tagging-duplicates-enabled").isChecked(),
      false
    );
    assert.equal(await reversedNames.isDisabled(), true);
    await page
      .getByRole("button", { name: "Save tagging defaults", exact: true })
      .click();
    await page
      .getByText("Saved tagging defaults.", { exact: true })
      .first()
      .waitFor();
    assert.deepEqual(tagging.duplicateDetection, {
      enabled: false,
      reversedNames: true,
      onePerson: false,
    });
    await page.getByLabel("Per-category limit", { exact: true }).fill("0");
    assert.equal(
      await page
        .getByRole("button", { name: "Save tagging defaults", exact: true })
        .isDisabled(),
      true
    );
    await page.getByLabel("Per-category limit", { exact: true }).fill("50");

    // Browser defaults and server setup have separate save actions and effects.
    // Upscaling lives on Experimental.
    await chooseSection(page, "experimental");
    await openUpscaling(page);
    assert.equal(
      await page.locator("#media-upscaling details[open]").count(),
      0
    );
    await page.getByLabel("Scale", { exact: true }).selectOption("4");
    await page
      .getByRole("button", { name: "Save upscaling defaults", exact: true })
      .click();
    assert.equal(
      JSON.parse(
        await page.evaluate(() =>
          localStorage.getItem("stashbooru-upscaling-defaults")
        )
      ).scale,
      4
    );
    assert.equal(
      requests.filter(
        (r) => r.path.endsWith("/upscaler-config") && r.method === "POST"
      ).length,
      0
    );
    await page.locator("#media-upscaling summary").click();
    await page
      .getByLabel("Executable path", { exact: true })
      .fill(" /custom/waifu2x ");
    const localReads = () =>
      requests.filter(
        (r) => r.path.endsWith("/upscaler-config") && r.method === "GET"
      ).length;
    const readsBeforeSave = localReads();
    holdNextLocalCheck = true;
    const checkStarted = new Promise((resolve) => {
      localCheckStarted = resolve;
    });
    await page.getByLabel("Scale", { exact: true }).selectOption("2");
    await page
      .getByRole("button", { name: "Save local model setup", exact: true })
      .click();
    await page
      .getByText("Saved local upscaler setup.", { exact: true })
      .waitFor();
    await checkStarted;
    await page.getByText(/Local waifu2x: checking/).waitFor();
    await page.locator("#upscaling-waifu2x-executable:enabled").waitFor();
    assert.equal(local.waifu2xExecutable, "/custom/waifu2x");
    const executable = page.getByLabel("Executable path", { exact: true });
    assert.equal(await executable.inputValue(), "/custom/waifu2x");
    assert.equal(
      await page.locator("#media-upscaling details[open]").count(),
      1,
      "saving must keep local setup expanded"
    );
    const savedNotice = page.getByText(
      "Local model setup saved on this server."
    );
    await savedNotice.waitFor();
    if (shots) {
      await page
        .locator(".toast-container.hidden")
        .waitFor({ state: "attached" });
      await page
        .locator("#media-upscaling summary")
        .evaluate((element) => element.scrollIntoView({ block: "start" }));
      await page.screenshot({
        path: `${shots}/upscaler-save-feedback-${name}.png`,
      });
    }
    await executable.fill("/new/unsaved-draft");
    assert.equal(await savedNotice.count(), 0, "editing clears saved feedback");
    releaseLocalCheck();
    const reloadSetup = page.getByRole("button", {
      name: "Reload worker setup",
      exact: true,
    });
    await reloadSetup.waitFor();
    assert.equal(await executable.inputValue(), "/new/unsaved-draft");
    assert.equal(localReads(), readsBeforeSave, "save must not reload paths");
    assert.equal(
      await page.getByLabel("Scale", { exact: true }).inputValue(),
      "2"
    );

    // A failed readiness check does not turn a successful save into a failed save.
    failReadiness = true;
    await page
      .getByRole("button", { name: "Save local model setup", exact: true })
      .click();
    await page.getByText(/Could not check local worker readiness:/).waitFor();
    await savedNotice.waitFor();
    assert.equal(local.waifu2xExecutable, "/new/unsaved-draft");
    assert.equal(localReads(), readsBeforeSave);
    failReadiness = false;

    // A rejected save retains its draft; only explicit reload replaces it.
    failLocal = true;
    await executable.fill("/rejected/draft");
    await page
      .getByRole("button", { name: "Save local model setup", exact: true })
      .click();
    await page.getByText("Local setup unavailable", { exact: true }).waitFor();
    assert.equal(await executable.inputValue(), "/rejected/draft");
    assert.equal(await savedNotice.count(), 0);
    failLocal = false;
    await reloadSetup.click();
    await page.locator("#upscaling-waifu2x-executable:enabled").waitFor();
    assert.equal(await executable.inputValue(), "/new/unsaved-draft");
    assert.equal(localReads(), readsBeforeSave + 1);
    assert.equal(await savedNotice.count(), 0);
    assert.equal(
      await page.locator("#media-upscaling details[open]").count(),
      1
    );
    assert.equal(
      JSON.parse(
        await page.evaluate(() =>
          localStorage.getItem("stashbooru-upscaling-defaults")
        )
      ).scale,
      4,
      "saving paths must not save a browser draft"
    );
    await page.locator("#upscaling-default-scale").waitFor();
    await page
      .locator(".toast-container.hidden")
      .waitFor({ state: "attached" });
    await page.locator("#media-upscaling").scrollIntoViewIfNeeded();
    if (shots)
      await page.screenshot({
        path: `${shots}/upscaling-settings-${name}.png`,
      });
    await chooseSection(page, "processing");

    // Repeated navigation preserves local drafts; returning from a queued job re-enables controls.
    await page
      .getByLabel("EVA02 tagging threshold", { exact: true })
      .fill("0.7");
    await chooseSection(page, "system");
    assert.equal(await active(page).locator("#inference-worker").count(), 0);
    await page.goBack();
    await page.waitForURL(/tab=processing/);
    assert.equal(await chooser.inputValue(), "processing");
    assert.equal(
      await page
        .getByLabel("EVA02 tagging threshold", { exact: true })
        .inputValue(),
      "0.7"
    );
    assert.equal(
      await converter
        .getByLabel("Minimum saved bytes", { exact: true })
        .inputValue(),
      "8192"
    );
    assert.equal(
      converterReads(),
      3,
      "navigation must retain the loaded defaults draft"
    );
    // Breakpoint changes swap navigation controls without remounting the panel.
    for (const width of [575, 576, 767, 768]) {
      await page.setViewportSize({ width, height: viewport.height });
      assert.equal(await chooser.isVisible(), width < 768);
      assert.equal(await desktopLinks.count(), width < 768 ? 0 : 10);
      assert.equal(
        await page.locator("#settings-menu-container .nav-link.active").count(),
        1
      );
      assert.equal(
        await page
          .locator("#settings-menu-container .nav-link.active")
          .textContent(),
        "Processing"
      );
      assert.equal(
        await page
          .getByLabel("EVA02 tagging threshold", { exact: true })
          .inputValue(),
        "0.7"
      );
      assert.equal(await page.locator("#advanced-settings").isChecked(), true);
      assert.equal(
        await page.evaluate(
          () => document.documentElement.scrollWidth > innerWidth + 1
        ),
        false
      );
    }
    await page.setViewportSize(viewport);
    await chooseSection(page, "processing");
    await openSettingsGroups(page);
    assert.equal(
      await page
        .getByLabel("EVA02 tagging threshold", { exact: true })
        .inputValue(),
      "0.7"
    );
    await page
      .getByRole("button", { name: "Generate visual embeddings", exact: true })
      .click();
    await page.waitForURL(/tab=tasks/);
    await chooseSection(page, "processing");
    await openSettingsGroups(page);
    assert.equal(
      await page
        .getByRole("button", {
          name: "Generate visual embeddings",
          exact: true,
        })
        .isEnabled(),
      true
    );

    // Direct old bookmarks, unrelated parameters, hash positioning and browser refresh.
    // Upscaling went from System to Processing, then to Experimental.
    await page.goto(
      `${baseURL}/settings?tab=system&return=images%2F42#media-upscaling`
    );
    await page.waitForURL(/tab=experimental.*#media-upscaling$/);
    await showUpscaling(page);
    assert.equal(new URL(page.url()).searchParams.get("return"), "images/42");
    assert.equal(await chooser.inputValue(), "experimental");
    await page.goto(
      `${baseURL}/settings?tab=processing&return=images%2F42#media-upscaling`
    );
    await page.waitForURL(/tab=experimental.*#media-upscaling$/);
    await showUpscaling(page);
    assert.equal(await chooser.inputValue(), "experimental");
    await page.reload();
    await showUpscaling(page);
    assert.equal(await chooser.inputValue(), "experimental");
    await page.waitForFunction(() => {
      const y = document
        .querySelector("#media-upscaling")
        ?.getBoundingClientRect().y;
      const atBottom =
        window.scrollY + window.innerHeight >=
        document.documentElement.scrollHeight - 2;
      return y >= 0 && (y < 180 || (atBottom && y < window.innerHeight));
    });
    assert.equal(
      await page.getByLabel("Scale", { exact: true }).inputValue(),
      "4"
    );
    await chooseSection(page, "library");
    await openSettingsGroups(page);
    assert.equal(new URL(page.url()).hash, "");
    assert.equal(new URL(page.url()).searchParams.get("return"), "images/42");
    await page.goBack();
    await page.waitForURL(/tab=experimental.*#media-upscaling$/);
    assert.equal(await chooser.inputValue(), "experimental");
    await page.goto(
      `${baseURL}/settings?tab=system#association-inheritance-settings`
    );
    await page.waitForURL(/tab=library/);
    await page.locator("#inherit-character-ancestors").waitFor();

    // A bookmark into a group that was never opened must still reveal it.
    const savedGroups = await page.evaluate(() => {
      const saved = {};
      for (const key of Object.keys(localStorage))
        if (key.startsWith("settings-group-open:")) {
          saved[key] = localStorage.getItem(key);
          localStorage.removeItem(key);
        }
      return saved;
    });
    await page.goto(`${baseURL}/settings?tab=processing#media-upscaling`);
    await page.waitForURL(/tab=experimental.*#media-upscaling$/);
    await showUpscaling(page);
    assert.equal(
      await page.locator("#experimental-following").evaluate((d) => d.open),
      false,
      "groups the bookmark does not target stay closed"
    );
    // Search results open their target group too.
    await page
      .getByRole("searchbox", { name: "Find a setting" })
      .fill("Plugins and package");
    await page
      .locator("#settings-search-results a")
      .filter({ hasText: "Plugins and package manager" })
      .click();
    await page.waitForURL(/tab=plugins.*#plugins-group-installed$/);
    await page.waitForFunction(
      () => document.querySelector("#plugins-group-installed")?.open
    );
    await page.getByRole("searchbox", { name: "Find a setting" }).fill("");
    await page.evaluate((saved) => {
      for (const [key, value] of Object.entries(saved))
        localStorage.setItem(key, value);
    }, savedGroups);
    failLocal = true;
    await page.goto(`${baseURL}/settings?tab=processing#media-upscaling`);
    await showUpscaling(page);
    await page
      .getByRole("button", { name: "Save upscaling defaults", exact: true })
      .waitFor();
    await page.getByLabel("Scale", { exact: true }).selectOption("2");
    await page
      .getByRole("button", { name: "Save upscaling defaults", exact: true })
      .click();
    assert.equal(
      JSON.parse(
        await page.evaluate(() =>
          localStorage.getItem("stashbooru-upscaling-defaults")
        )
      ).scale,
      2
    );
    await page.locator("#media-upscaling summary").click();
    assert.equal(
      await page
        .getByRole("button", { name: "Save local model setup", exact: true })
        .isDisabled(),
      true
    );

    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth + 1
    );
    assert.equal(overflow, false, `${name} page must fit the viewport`);
    // The mounted About panel separates version tracks and can retry a failed check.
    // Logs load through the app's own GraphQL client, outside the fixture link.
    await page.route("**/graphql", async (route) => {
      if (route.request().postDataJSON()?.operationName !== "Logs")
        return route.fallback();
      const logs = [
        ["Error", "Fixture worker refused the connection"],
        ["Warning", "Thumbnail cache is 92% full"],
        ["Progress", "Scanning library: 42 / 60 files"],
        ["Info", "Scan finished: 3 new Images, 1 new Video"],
        ["Debug", "Booru source danbooru: 120 ms"],
      ].map(([level, message], index) => ({
        __typename: "LogEntry",
        time: `2026-11-18T12:00:0${5 - index}Z`,
        level,
        message,
      }));
      await route.fulfill({
        contentType: "application/json",
        body: JSON.stringify({ data: { logs } }),
      });
    });
    await chooseSection(page, "about");
    await page
      .getByRole("heading", {
        name: `StashBooru ${stashBooruVersion}`,
        exact: true,
      })
      .waitFor();
    await page
      .getByText("You are running the latest stable StashBooru release.")
      .waitFor();
    assert.equal(
      await page.getByRole("button", { name: "Check for updates" }).isEnabled(),
      true
    );
    await page
      .getByRole("heading", { name: "Upstream Stash version", exact: true })
      .waitFor();
    // Logs lead About in a bounded box; the task queue stays in Tasks.
    const about = page.locator(".tab-pane.active");
    assert.deepEqual(
      await about.evaluate((pane) =>
        ["about-logs", "about-changelog"].map((id) =>
          Boolean(pane.querySelector(`#${id}`))
        )
      ),
      [true, true]
    );
    assert.equal(await about.locator("#job-queue").count(), 0);
    assert.ok(
      (await about
        .locator(".logs-compact")
        .evaluate((el) => el.getBoundingClientRect().height)) <=
        22 * 16 + 4
    );
    await page.waitForFunction(
      () =>
        getComputedStyle(document.querySelector(".tab-pane.active")).opacity ===
        "1"
    );
    await page
      .locator(".toast-container.hidden")
      .waitFor({ state: "attached" });
    // The console reads as a terminal: status bar, level filter and prompt.
    await about.locator(".log-terminal-bar .log-terminal-status").waitFor();
    await about.locator(".log-prompt").waitFor({ state: "attached" });
    await about
      .locator(".log-line-error")
      .filter({ hasText: "Fixture worker refused the connection" })
      .waitFor();
    // Newest lines print last, next to the prompt, as in a terminal.
    assert.match(
      await about.locator(".log-line").last().innerText(),
      /Fixture worker refused/
    );
    if (shots)
      await about
        .locator(".log-terminal")
        .screenshot({ path: `${shots}/logs-console-${name}.png` });
    if (shots) {
      await page
        .getByRole("heading", {
          name: `StashBooru ${stashBooruVersion}`,
          exact: true,
        })
        .evaluate((element) => element.scrollIntoView({ block: "start" }));
      await page.screenshot({
        path: `${shots}/about-${name}.png`,
        fullPage: name === "mobile",
      });
    }
    // A release newer than this build, whatever version this build is.
    const newerVersion = `${Number(stashBooruVersion.split(".")[0]) + 1}.0.0`;
    for (const [version, expected] of [
      [newerVersion, `StashBooru ${newerVersion} is available.`],
      ["0.9.0", "This build is newer than the latest stable release (0.9.0)."],
      ["v0.30.0", "Could not compare release versions."],
    ]) {
      await page.evaluate((value) => {
        window.settingsFixture.release.version = value;
      }, version);
      await page.getByRole("button", { name: "Check for updates" }).click();
      await page.getByText(expected, { exact: true }).waitFor();
    }
    await page.evaluate(() => {
      window.settingsFixture.release.error = "GitHub unavailable";
    });
    await page.getByRole("button", { name: "Check for updates" }).click();
    await page
      .getByText("Could not check for updates: GitHub unavailable")
      .waitFor();
    assert.equal(
      await page
        .getByRole("link", { name: "Download release", exact: true })
        .count(),
      0
    );
    await page.evaluate((version) => {
      window.settingsFixture.release.error = "";
      window.settingsFixture.release.version = version;
    }, stashBooruVersion);
    await page.getByRole("button", { name: "Check for updates" }).click();
    await page
      .getByText("You are running the latest stable StashBooru release.")
      .waitFor();
    await chooseSection(page, "processing");
    await openSettingsGroups(page);
    await page.reload();
    await imageRule.waitFor();
    assert.equal(await imageRule.isChecked(), false);
    await imageRule.check();
    await converter
      .getByRole("button", { name: "Save conversion defaults", exact: true })
      .click();
    await page
      .getByText("Saved media conversion defaults.", { exact: true })
      .waitFor();
    assert.equal(config.formatRulesEnabled.image, true);
    assert.equal(config.formatDefaults.image, "webp");
    // Image metadata titles replace filename fallbacks, without changing custom titles.
    await chooseSection(page, "interface");
    const hideFilename = page.locator("#hide-image-filenames");
    const associationTitles = page.locator("#show-image-association-titles");
    const formattedFallback = page.locator(
      "#show-formatted-image-filename-fallback"
    );
    await associationTitles.waitFor();
    assert.equal(await hideFilename.isChecked(), false);
    assert.equal(await associationTitles.isChecked(), false);
    assert.equal(await formattedFallback.isDisabled(), true);
    await hideFilename.check();
    assert.equal(await associationTitles.isChecked(), false);
    await associationTitles.check();
    assert.equal(await hideFilename.isChecked(), false);
    assert.equal(await associationTitles.isChecked(), true);
    assert.equal(await formattedFallback.isEnabled(), true);
    await formattedFallback.check();
    await page.waitForFunction(() =>
      window.settingsFixture.changes.some(
        (change) => change.ui?.showFormattedImageFilenameFallback === true
      )
    );
    await page.waitForFunction(() =>
      window.settingsFixture.changes.some(
        (change) =>
          change.ui?.showImageAssociationTitles === true &&
          change.ui?.hideImageFilenames === false
      )
    );
    await chooseSection(page, "library");
    await openSettingsGroups(page);
    await chooseSection(page, "interface");
    assert.equal(await associationTitles.isChecked(), true);
    assert.equal(await formattedFallback.isChecked(), true);
    await hideFilename.check();
    assert.equal(await associationTitles.isChecked(), false);
    assert.equal(await formattedFallback.isDisabled(), true);
    assert.equal(await formattedFallback.isChecked(), true);
    await page.waitForFunction(() =>
      window.settingsFixture.changes.some(
        (change) =>
          change.ui?.hideImageFilenames === true &&
          change.ui?.showImageAssociationTitles === false
      )
    );
    await chooseSection(page, "processing");
    await openSettingsGroups(page);
    // Late retry/status responses after leaving Settings must not update an unmounted view.
    failConverterConfig = true;
    await page.reload();
    await retryDefaults.waitFor();
    failConverterConfig = false;
    holdNextConverterConfig = true;
    const lateRetryStarted = new Promise((resolve) => {
      converterConfigStarted = resolve;
    });
    await retryDefaults.click();
    await lateRetryStarted;
    holdNextStatus = true;
    const started = new Promise((resolve) => {
      statusStarted = resolve;
    });
    await page
      .getByRole("button", { name: "Refresh status", exact: true })
      .click();
    await started;
    const retryAborted = page.waitForEvent("requestfailed", {
      predicate: (request) => request.url().endsWith("/converter?config=1"),
    });
    await page.evaluate(() => window.settingsFixture.dispose());
    releaseConverterConfig();
    holdStatus();
    await retryAborted;
    await page.waitForTimeout(100);
    assert.deepEqual(errors, [], errors.join("\n"));

    uploadSettings = {
      ...uploadSettings,
      enabled: true,
      allowURL: true,
      quickUpload: true,
      defaultDirectory: "/stash/uploads",
    };
    await checkUploadRecovery(page);
    await checkGenerateTagging(page);
    await page.close();
    assert.deepEqual(errors, [], errors.join("\n"));
    console.log(
      `${name}: settings navigation, save scopes, draft retention, errors and layout passed`
    );
  }
} catch (error) {
  if (currentPage && !currentPage.isClosed()) {
    console.error(
      await currentPage.evaluate(() => ({
        url: location.href,
        panes: [...document.querySelectorAll(".tab-pane")].map((p) => ({
          id: p.id,
          active: p.className,
        })),
        anchor: document
          .querySelector("#media-upscaling")
          ?.getBoundingClientRect().y,
        scrollY,
      }))
    );
    if (shots)
      await currentPage.screenshot({ path: `${shots}/settings-failure.png` });
  }
  throw error;
} finally {
  await browser.close();
  await server.close();
}
