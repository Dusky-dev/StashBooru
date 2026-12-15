import assert from "node:assert/strict";
import { mkdtemp, mkdir, writeFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { startIsolatedServer } from "./helpers/isolated-server.mjs";

// Firefox throws NS_ERROR_FAILURE from localStorage.setItem when a site's
// storage is corrupted or the disk is full; hardened modes throw on any
// access. The Handy client writes to localStorage while the app module loads,
// which used to leave a blank page. The app must start in both cases.
assert.ok(process.env.STASH_BROWSER_BINARY, "Set STASH_BROWSER_BINARY");
const binary = resolve(process.env.STASH_BROWSER_BINARY);
const ui = process.env.STASH_BROWSER_UI;
const { chromium } = await import(
  process.env.PLAYWRIGHT_MODULE ?? "playwright"
);
const root = await mkdtemp(join(tmpdir(), "stashbooru-storage-"));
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
  })
);

const modes = {
  // What the reported Firefox profile does: reads work, writes throw.
  "writes-fail": () => {
    const fail = () => {
      const error = new Error("");
      error.name = "NS_ERROR_FAILURE";
      throw error;
    };
    Storage.prototype.setItem = fail;
  },
  // Storage blocked outright: even reading window.localStorage throws.
  "access-fails": () => {
    for (const name of ["localStorage", "sessionStorage"])
      Object.defineProperty(window, name, {
        configurable: true,
        get() {
          throw new DOMException("The operation is insecure.", "SecurityError");
        },
      });
  },
};

const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM_EXECUTABLE,
  args: ["--no-sandbox", "--disable-dev-shm-usage"],
});
const instance = await startIsolatedServer({
  binary,
  directory: root,
  artifacts,
  label: "storage",
  ui,
});
let passed = false;
try {
  const setup = await browser.newPage();
  const configured = await (
    await setup.request.post(instance.url + "/graphql", {
      data: {
        query:
          'mutation {configureUI(input:{lastNoteSeen:99999999, lastVersionSeen: "999.0.0"})}',
      },
    })
  ).json();
  assert.equal(configured.errors, undefined);
  await setup.close();

  for (const [label, breakStorage] of Object.entries(modes)) {
    const context = await browser.newContext();
    await context.addInitScript(breakStorage);
    const page = await context.newPage();
    const errors = [];
    page.on("pageerror", (error) => errors.push(String(error)));
    await page.goto(instance.url + "/");
    try {
      await page
        .locator(".navbar")
        .first()
        .waitFor({ state: "visible", timeout: 30000 });
    } catch (error) {
      await page.screenshot({ path: join(artifacts, label + "-blank.png") });
      throw new Error(`${label}: app did not render (${errors.join("; ")})`, {
        cause: error,
      });
    }
    // Storage-backed preferences keep working for the session.
    const remembered = await page.evaluate(() => {
      localStorage.setItem("stashbooru-test", "kept");
      return localStorage.getItem("stashbooru-test");
    });
    assert.equal(remembered, "kept", label);
    assert.deepEqual(errors, [], label);
    await page.screenshot({ path: join(artifacts, label + ".png") });
    await context.close();
    console.log(`${label}: app rendered`);
  }
  passed = true;
} finally {
  await browser.close();
  await instance.stop();
  if (passed && !process.env.STASH_BROWSER_SCREENSHOTS)
    await rm(root, { recursive: true, force: true });
}
