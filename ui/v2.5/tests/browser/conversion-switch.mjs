import assert from "node:assert/strict";
import { mkdtemp, mkdir, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { startIsolatedServer } from "./helpers/isolated-server.mjs";

// The conversion switch on a real server: on by default in Settings ›
// Processing › Media converter. Turning it off hides the format rules and
// the convert action (the Image menu offers reverting instead), the server
// refuses new conversions, and turning it back on restores everything.
assert.ok(process.env.STASH_BROWSER_BINARY, "Set STASH_BROWSER_BINARY");
const binary = resolve(process.env.STASH_BROWSER_BINARY);
const ui = process.env.STASH_BROWSER_UI;
const { chromium } = await import(
  process.env.PLAYWRIGHT_MODULE ?? "playwright"
);
const root = await mkdtemp(join(tmpdir(), "stashbooru-conversion-switch-"));
const artifacts =
  process.env.STASH_BROWSER_SCREENSHOTS ?? join(root, "artifacts");
await mkdir(artifacts, { recursive: true });
const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM_EXECUTABLE,
  args: ["--no-sandbox", "--disable-dev-shm-usage"],
});
let instance;
let passed = false;
async function call(page, url, query, variables = {}) {
  const payload = await (
    await page.request.post(url + "/graphql", { data: { query, variables } })
  ).json();
  assert.equal(payload.errors, undefined, JSON.stringify(payload.errors));
  return payload.data;
}

try {
  const directory = join(root, "library");
  const media = join(directory, "media");
  for (const folder of [
    media,
    ...["generated", "cache", "metadata"].map((part) => join(directory, part)),
  ])
    await mkdir(folder, { recursive: true });
  const page = await browser.newPage({
    viewport: { width: 1280, height: 900 },
  });
  const errors = [];
  page.on("pageerror", (error) => errors.push(String(error)));
  const png = await page.evaluate(() => {
    const canvas = document.createElement("canvas");
    canvas.width = 80;
    canvas.height = 60;
    const context = canvas.getContext("2d");
    context.fillStyle = "#25507a";
    context.fillRect(0, 0, 80, 60);
    return canvas.toDataURL("image/png").split(",")[1];
  });
  await writeFile(join(media, "picture.png"), Buffer.from(png, "base64"));
  await writeFile(
    join(directory, "config.yml"),
    JSON.stringify({
      stash: [{ path: media }],
      database: join(directory, "library.sqlite"),
      generated: join(directory, "generated"),
      cache: join(directory, "cache"),
      metadata: join(directory, "metadata"),
      blobs_path: join(directory, "blobs"),
    })
  );
  instance = await startIsolatedServer({
    binary,
    directory,
    artifacts,
    label: "conversion-switch",
    ui,
  });
  const url = instance.url;
  await call(
    page,
    url,
    'mutation { configureUI(input: {lastNoteSeen: 99999999, lastVersionSeen: "999.0.0"}) }'
  );
  await call(
    page,
    url,
    "mutation($path: String!) {metadataScan(input: {paths: [$path]})}",
    { path: media }
  );
  let images = [];
  for (let attempt = 0; attempt < 120 && images.length < 1; attempt++) {
    images = (await call(page, url, "{findImages {images {id}}}")).findImages
      .images;
    if (!images.length) await new Promise((done) => setTimeout(done, 250));
  }
  assert.equal(images.length, 1);
  const imageID = images[0].id;
  const converter = (action) =>
    page.request.post(url + "/image/converter", {
      data: { action, targets: [{ kind: "image", id: +imageID }] },
    });
  // Settings save the UI configuration after a short delay.
  const savedSwitch = async (want) => {
    for (let attempt = 0; attempt < 80; attempt++) {
      const { configuration } = await call(page, url, "{configuration {ui}}");
      if ((configuration.ui.conversionEnabled !== false) === want) return;
      await new Promise((done) => setTimeout(done, 250));
    }
    assert.fail(`conversion switch was not saved as ${want}`);
  };
  // Click the switch once the settings have loaded (the input is
  // disabled while they load), then wait for the new state.
  const setSwitch = async (want) => {
    await page.locator("#conversion-enabled:not([disabled])").waitFor({
      state: "attached",
    });
    // The switch draws itself from an empty label, so click the input.
    await page
      .locator("#conversion-enabled")
      .evaluate((input) => input.click());
    await page.waitForFunction(
      (checked) =>
        document.querySelector("#conversion-enabled")?.checked === checked,
      want
    );
  };
  const imageMenu = async () => {
    await page.goto(url + `/images/${imageID}`, { waitUntil: "networkidle" });
    await page.locator("#operation-menu").click();
    return page.locator(".dropdown-menu.show");
  };

  // On by default: the switch is checked and the format rules are shown.
  await page.goto(url + "/settings?tab=processing#media-converter", {
    waitUntil: "networkidle",
  });
  const toggle = page.locator("#conversion-enabled");
  await toggle.waitFor({ state: "attached" });
  assert.equal(await toggle.isChecked(), true);
  await page.locator(".setting-section#media-converter").waitFor();
  let menu = await imageMenu();
  await menu.getByText("Convert media…", { exact: true }).waitFor();

  // Off: rules hidden, the server refuses new conversions, the Image menu
  // offers reverting, and the dialog does not offer converting.
  await page.goto(url + "/settings?tab=processing#media-converter", {
    waitUntil: "networkidle",
  });
  // The rules load from the server; wait so the page is settled.
  await page.locator(".setting-section#media-converter .card").waitFor();
  await setSwitch(false);
  await savedSwitch(false);
  await page
    .getByText("Conversion is off. Booru downloads and uploads keep")
    .waitFor();
  assert.equal(
    await page.locator(".setting-section#media-converter").count(),
    0
  );
  await page.screenshot({ path: join(artifacts, "settings-off.png") });
  const refused = await converter("start");
  assert.equal((await converter("preview")).status(), 403);
  assert.equal(refused.status(), 403);
  assert.match(await refused.text(), /Settings › Processing › Media converter/);
  menu = await imageMenu();
  await menu.getByText("Revert converted media…", { exact: true }).click();
  const dialog = page.locator(".modal.show");
  await dialog.locator("#converter-turned-off").waitFor();
  await dialog
    .locator("#converter-primary-action")
    .getByText(/Conversion is turned off|Checking conversion state/)
    .waitFor();
  assert.equal(await dialog.locator("#converter-format").isVisible(), false);
  await page.waitForFunction(
    () =>
      document.querySelector("#converter-primary-action")?.textContent ===
      "Conversion is turned off"
  );
  assert.equal(
    await dialog.locator("#converter-primary-action").isDisabled(),
    true
  );
  await page.screenshot({ path: join(artifacts, "dialog-off.png") });
  await page.keyboard.press("Escape");

  // Back on: the rules and the convert action return, and the server no
  // longer refuses (a preview only reads the saved defaults).
  await page.goto(url + "/settings?tab=processing#media-converter", {
    waitUntil: "networkidle",
  });
  await setSwitch(true);
  await savedSwitch(true);
  await page.locator(".setting-section#media-converter").waitFor();
  assert.notEqual((await converter("preview")).status(), 403);
  menu = await imageMenu();
  await menu.getByText("Convert media…", { exact: true }).waitFor();

  assert.deepEqual(errors, []);
  await page.close();
  passed = true;
} finally {
  await instance?.stop();
  await browser.close();
  if (passed && !process.env.STASH_BROWSER_SCREENSHOTS)
    await rm(root, { recursive: true, force: true });
}
