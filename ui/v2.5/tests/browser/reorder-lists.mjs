import assert from "node:assert/strict";
import { mkdtemp, mkdir, writeFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { dragReorder } from "./helpers/dragReorder.mjs";
import { startIsolatedServer } from "./helpers/isolated-server.mjs";

// Front page rows, Identify sources and text lists (URLs) reorder by
// dragging, with a mouse and by touch, like every other list.
assert.ok(process.env.STASH_BROWSER_BINARY, "Set STASH_BROWSER_BINARY");
const binary = resolve(process.env.STASH_BROWSER_BINARY);
const { chromium } = await import(
  process.env.PLAYWRIGHT_MODULE ?? "playwright"
);
const root = await mkdtemp(join(tmpdir(), "stashbooru-reorder-"));
const artifacts =
  process.env.STASH_BROWSER_SCREENSHOTS ?? join(root, "artifacts");
await mkdir(artifacts, { recursive: true });
for (const name of ["media", "generated", "cache", "metadata"])
  await mkdir(join(root, name), { recursive: true });
await writeFile(
  join(root, "config.yml"),
  JSON.stringify({
    stash: [{ path: join(root, "media") }],
    database: join(root, "library.sqlite"),
    generated: join(root, "generated"),
    cache: join(root, "cache"),
    metadata: join(root, "metadata"),
    blobs_path: join(root, "blobs"),
    stash_boxes: ["one", "two"].map((name) => ({
      name,
      endpoint: `http://127.0.0.1:9/${name}`,
      apikey: "fixture",
    })),
  })
);
const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM_EXECUTABLE,
  args: ["--no-sandbox", "--disable-dev-shm-usage"],
});
const instance = await startIsolatedServer({
  binary,
  directory: root,
  artifacts,
  label: "reorder",
  ui: process.env.STASH_BROWSER_UI,
});
let passed = false;
try {
  for (const [label, viewport] of [
    ["desktop", { width: 1440, height: 1000 }],
    ["mobile", { width: 390, height: 844 }],
  ]) {
    const touch = label === "mobile";
    const page = await browser.newPage({ viewport });
    const errors = [];
    page.on("pageerror", (error) => errors.push(String(error)));
    const configured = await (
      await page.request.post(instance.url + "/graphql", {
        data: {
          query:
            'mutation {configureUI(input:{lastNoteSeen:99999999, lastVersionSeen: "999.0.0"})}',
        },
      })
    ).json();
    assert.equal(configured.errors, undefined);

    // Front page rows: by the handle, by the row with a mouse, by keyboard.
    await page.goto(instance.url + "/", { waitUntil: "networkidle" });
    await page.getByRole("button", { name: "Edit main page" }).click();
    const rows = page.locator(
      ".recommendations-container-edit [data-reorder-id]"
    );
    await rows.nth(2).waitFor();
    const titles = () => rows.locator("h2").allInnerTexts();
    const start = await titles();
    assert.ok(start.length >= 3, `${start}`);
    await dragReorder(
      page,
      rows.nth(0).locator(".reorder-handle"),
      rows.nth(1),
      {
        touch,
        shot: join(artifacts, `front-page-${label}.png`),
      }
    );
    const swapped = [start[1], start[0], ...start.slice(2)];
    assert.deepEqual(await titles(), swapped);
    await dragReorder(page, rows.nth(0).locator("h2"), rows.nth(1));
    assert.deepEqual(await titles(), start, "the row itself drags");
    assert.equal(
      await page.locator(".reorder-ghost").count(),
      0,
      "nothing is left behind"
    );
    await rows.nth(0).locator(".reorder-handle").press("ArrowDown");
    await page.keyboard.press("ArrowDown");
    assert.deepEqual(
      await titles(),
      [start[1], start[2], start[0], ...start.slice(3)],
      "the keyboard keeps hold of the same row"
    );

    // URLs of a new Character: only the handle drags, so the text stays editable.
    await page.goto(instance.url + "/performers/new", {
      waitUntil: "networkidle",
    });
    const list = page
      .locator(".string-list-input", {
        has: page.locator(".reorder-handle, [placeholder]"),
      })
      .last();
    const values = () =>
      list
        .locator("input")
        .evaluateAll((inputs) => inputs.map((input) => input.value));
    for (const [index, value] of ["one", "two", "three"].entries())
      await list.locator("input").nth(index).fill(value);
    const entries = list.locator("[data-reorder-id]");
    assert.equal(await entries.count(), 3, "the empty last row stays last");
    await dragReorder(
      page,
      entries.nth(2).locator(".reorder-handle"),
      entries.nth(0),
      { touch, shot: join(artifacts, `urls-${label}.png`) }
    );
    assert.deepEqual(await values(), ["three", "one", "two", ""]);

    // Identify sources.
    await page.goto(instance.url + "/settings?tab=tasks", {
      waitUntil: "networkidle",
    });
    await page.locator("#advanced-settings").check({ force: true });
    await page.locator("summary", { hasText: "Update library" }).click();
    await page
      .getByRole("button", { name: /^Identify/ })
      .first()
      .click();
    const sources = page.locator(".scraper-source-list [data-reorder-id]");
    await sources.nth(1).waitFor();
    const before = await sources.allInnerTexts();
    await dragReorder(
      page,
      sources.nth(1).locator(".reorder-handle"),
      sources.nth(0),
      { touch, shot: join(artifacts, `identify-${label}.png`) }
    );
    assert.deepEqual(await sources.allInnerTexts(), [
      before[1],
      before[0],
      ...before.slice(2),
    ]);
    assert.deepEqual(errors, []);
    await page.close();
    console.log(`Reorder ${label}: front page, URLs and Identify passed`);
  }
  passed = true;
} finally {
  if (!passed)
    for (const page of browser.contexts().flatMap((item) => item.pages()))
      await page
        .screenshot({ path: join(artifacts, "failure.png") })
        .catch(() => {});
  await browser.close();
  await instance.stop();
  if (passed) await rm(root, { recursive: true, force: true });
  else console.error("Isolated reorder fixture:", root);
}
