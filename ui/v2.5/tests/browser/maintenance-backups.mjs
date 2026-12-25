import assert from "node:assert/strict";
import { mkdtemp, mkdir, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { startIsolatedServer } from "./helpers/isolated-server.mjs";

// Maintenance backups on a real server: removing a missing Image saves it, a
// new full backup is checked against it, and Settings › Tasks puts it back.
assert.ok(process.env.STASH_BROWSER_BINARY, "Set STASH_BROWSER_BINARY");
const binary = resolve(process.env.STASH_BROWSER_BINARY);
const ui = process.env.STASH_BROWSER_UI;
const { chromium } = await import(
  process.env.PLAYWRIGHT_MODULE ?? "playwright"
);
const root = await mkdtemp(join(tmpdir(), "stashbooru-maintenance-backups-"));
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
  const picture = join(media, "picture.png");
  await writeFile(picture, Buffer.from(png, "base64"));
  await writeFile(
    join(media, "stays.txt"),
    "keeps the folder from being empty"
  );
  await writeFile(
    join(directory, "config.yml"),
    JSON.stringify({
      stash: [{ path: media }],
      database: join(directory, "library.sqlite"),
      generated: join(directory, "generated"),
      cache: join(directory, "cache"),
      metadata: join(directory, "metadata"),
      blobs_path: join(directory, "blobs"),
      backup_directory_path: join(directory, "backups"),
    })
  );
  instance = await startIsolatedServer({
    binary,
    directory,
    artifacts,
    label: "maintenance-backups",
    ui,
  });
  const url = instance.url;
  await call(
    page,
    url,
    'mutation { configureUI(input: {lastNoteSeen: 99999999, lastVersionSeen: "999.0.0"}) }'
  );
  const run = async (query, variables) => {
    await call(page, url, query, variables);
    for (let attempt = 0; attempt < 120; attempt++) {
      if (!(await call(page, url, "{jobQueue {id}}")).jobQueue?.length) return;
      await new Promise((done) => setTimeout(done, 250));
    }
    assert.fail("the job did not finish");
  };
  const images = async () =>
    (await call(page, url, "{findImages {images {id title rating100}}}"))
      .findImages.images;

  await run("mutation {metadataScan(input: {})}");
  const [{ id }] = await images();
  await call(
    page,
    url,
    `mutation {imageUpdate(input: {id: "${id}", title: "Kept title", rating100: 80}) {id}}`
  );
  const before = await images();

  await page.goto(url + "/settings?tab=tasks#backup-before-maintenance", {
    waitUntil: "networkidle",
  });
  const toggle = page.locator("#backup-before-maintenance");
  await toggle.waitFor({ state: "attached" });
  assert.equal(await toggle.isChecked(), true);
  const list = page.locator("#maintenance-backups");
  await list.getByText("Nothing saved yet.", { exact: true }).waitFor();

  // Purge the missing Image from the page; the list updates by itself.
  await rm(picture);
  await run("mutation {verifyPaths(input: {})}");
  await page
    .getByRole("button", { name: "Purge missing", exact: true })
    .first()
    .click();
  let dialog = page.locator(".modal.show");
  await dialog.getByText("The removed entries are saved first").waitFor();
  await dialog
    .getByRole("button", { name: "Purge missing", exact: true })
    .click();
  await list.getByText("1 image, 0 videos, 0 galleries").waitFor();
  await list.getByText("No full backup was made before it.").waitFor();
  assert.deepEqual(await images(), []);

  // A new full backup is checked against it.
  await page.locator("#backup").click();
  dialog = page.locator(".modal.show");
  await dialog.getByRole("button", { name: "Backup", exact: true }).click();
  await list
    .getByText(/Checked against the full backup .*can be put back/)
    .waitFor();
  await list.scrollIntoViewIfNeeded();
  await page.screenshot({ path: join(artifacts, "saved-run.png") });

  await list.getByRole("button", { name: "Put back…" }).click();
  dialog = page.locator(".modal.show");
  await dialog.getByRole("button", { name: "Put back", exact: true }).click();
  await list.getByText(/1 restored, 0 already in the library/).waitFor();
  assert.deepEqual(await images(), before);
  await page.screenshot({ path: join(artifacts, "put-back.png") });

  // The switch is saved, and the confirmation follows it.
  await toggle.evaluate((input) => input.click());
  for (let attempt = 0; ; attempt++) {
    const { configuration } = await call(
      page,
      url,
      "{configuration {general {backupBeforeMaintenance}}}"
    );
    if (!configuration.general.backupBeforeMaintenance) break;
    assert.ok(attempt < 40, "the switch was not saved");
    await new Promise((done) => setTimeout(done, 250));
  }
  await page
    .getByRole("button", { name: "Purge missing", exact: true })
    .first()
    .click();
  await page
    .locator(".modal.show")
    .getByText("Saving removed entries first is off")
    .waitFor();

  assert.deepEqual(errors, []);
  await page.close();
  passed = true;
} finally {
  await instance?.stop();
  await browser.close();
  if (passed && !process.env.STASH_BROWSER_SCREENSHOTS)
    await rm(root, { recursive: true, force: true });
}
