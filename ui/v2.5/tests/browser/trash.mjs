import assert from "node:assert/strict";
import { access, mkdtemp, mkdir, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { startIsolatedServer } from "./helpers/isolated-server.mjs";

// Trash on a real server and scanner: delete a tagged Image with its file,
// restore it from Settings › Tasks › Trash, and check the file and the Tag
// are back. A second item is deleted forever.
assert.ok(process.env.STASH_BROWSER_BINARY, "Set STASH_BROWSER_BINARY");
const binary = resolve(process.env.STASH_BROWSER_BINARY);
const ui = process.env.STASH_BROWSER_UI;
const { chromium } = await import(
  process.env.PLAYWRIGHT_MODULE ?? "playwright"
);
const root = await mkdtemp(join(tmpdir(), "stashbooru-trash-"));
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
const exists = (path) =>
  access(path).then(
    () => true,
    () => false
  );

async function check(viewport, label) {
  const directory = join(root, label);
  const media = join(directory, "media");
  for (const folder of [
    media,
    ...["generated", "cache", "metadata"].map((part) => join(directory, part)),
  ])
    await mkdir(folder, { recursive: true });
  const page = await browser.newPage({ viewport });
  const errors = [];
  page.on("pageerror", (error) => errors.push(String(error)));
  page.on("dialog", (dialog) => dialog.accept());
  const pngs = await page.evaluate(() =>
    ["#7a2550", "#25507a", "#507a25"].map((colour) => {
      const canvas = document.createElement("canvas");
      canvas.width = 80;
      canvas.height = 60;
      const context = canvas.getContext("2d");
      context.fillStyle = colour;
      context.fillRect(0, 0, 80, 60);
      return canvas.toDataURL("image/png").split(",")[1];
    })
  );
  const files = ["keep-me.png", "forget-me.png", "in-place.png"].map((name) =>
    join(media, name)
  );
  for (const [index, png] of pngs.entries())
    await writeFile(files[index], Buffer.from(png, "base64"));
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
    label,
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
  const findImages = async () =>
    (
      await call(
        page,
        url,
        '{findImages(filter: {per_page: -1, sort: "path"}) {images {id title tags {name} visual_files {... on ImageFile {path}}}}}'
      )
    ).findImages.images;
  let images = [];
  for (let attempt = 0; attempt < 120 && images.length < 3; attempt++) {
    images = await findImages();
    if (images.length < 3) await new Promise((done) => setTimeout(done, 250));
  }
  assert.equal(images.length, 3);
  const tag = (
    await call(
      page,
      url,
      'mutation {tagCreate(input: {name: "Kept tag"}) {id}}'
    )
  ).tagCreate;
  const byPath = (path) =>
    images.find((image) => image.visual_files[0].path === path);
  const kept = byPath(files[0]);
  const forgotten = byPath(files[1]);
  await call(
    page,
    url,
    'mutation($id: ID!, $tag: ID!) {imageUpdate(input: {id: $id, title: "Keep me", tag_ids: [$tag]}) {id}}',
    { id: kept.id, tag: tag.id }
  );
  for (const image of [kept, forgotten])
    await call(
      page,
      url,
      "mutation($ids: [ID!]!) {imagesDestroy(input: {ids: $ids, delete_file: true, delete_generated: true})}",
      { ids: [image.id] }
    );
  // Deleted without its file: only the details go to the trash.
  const inPlace = byPath(files[2]);
  await call(
    page,
    url,
    'mutation($id: ID!, $tag: ID!) {imageUpdate(input: {id: $id, title: "In place", tag_ids: [$tag]}) {id}}',
    { id: inPlace.id, tag: tag.id }
  );
  await call(
    page,
    url,
    "mutation($ids: [ID!]!) {imagesDestroy(input: {ids: $ids, delete_file: false})}",
    { ids: [inPlace.id] }
  );
  assert.equal(await exists(files[0]), false);
  assert.equal(await exists(files[2]), true);
  assert.equal((await findImages()).length, 0);

  // Settings › Tasks › Trash links to the Trash page; the old System link
  // still lands there.
  await page.goto(url + "/settings?tab=system#trash", {
    waitUntil: "networkidle",
  });
  await page.locator("#trash .trash-usage").getByText("3 items").waitFor();
  await page.locator("#trash .trash-open").click();
  await page.waitForURL(/\/trash$/, { waitUntil: "commit" });
  const section = page.locator("#trash-page");
  await section.locator(".trash-gallery").waitFor();
  assert.equal(await section.locator(".trash-card").count(), 3);
  // The deleted files show as previews; the kept file has no copy to show.
  await page.waitForFunction(
    () =>
      [...document.querySelectorAll("#trash-page .trash-card img")].filter(
        (img) => img.complete && img.naturalWidth > 0
      ).length >= 2
  );
  await section.scrollIntoViewIfNeeded();
  await page.screenshot({ path: join(artifacts, `${label}-trash.png`) });

  await section.getByRole("button", { name: "Restore Keep me" }).click();
  await section.locator(".trash-restored").waitFor({ timeout: 60000 });
  assert.equal(await exists(files[0]), true);
  const restored = (await findImages()).find(
    (image) => image.visual_files[0].path === files[0]
  );
  assert.ok(restored, "the restored Image is scanned again");
  assert.notEqual(restored.id, kept.id);
  assert.equal(restored.title, "Keep me");
  assert.deepEqual(
    restored.tags.map((t) => t.name),
    ["Kept tag"]
  );

  // The kept file gets its details back too.
  await section.getByRole("button", { name: "Restore In place" }).click();
  await section.locator(".trash-card").nth(1).waitFor({
    state: "detached",
    timeout: 60000,
  });
  const inPlaceRestored = (await findImages()).find(
    (image) => image.visual_files[0].path === files[2]
  );
  assert.ok(inPlaceRestored, "the kept file has an Image again");
  assert.equal(inPlaceRestored.title, "In place");
  assert.deepEqual(
    inPlaceRestored.tags.map((t) => t.name),
    ["Kept tag"]
  );

  if (label === "desktop") {
    // Turning the trash off with an item still in it asks first. Cancel
    // keeps both; "Empty trash & disable" deletes the item for good and the
    // navbar Trash icon disappears until the trash is on again.
    const navTrash = page.locator(".navbar-buttons .nav-trash");
    assert.equal(await navTrash.evaluate((node) => node.tagName), "A");
    await page.goto(url + "/settings?tab=tasks#trash", {
      waitUntil: "networkidle",
    });
    const settings = page.locator("#trash .trash-settings");
    await settings.locator(".trash-usage").getByText("1 item").waitFor();
    const confirm = page.locator(".trash-disable-confirm");
    await settings.locator("label[for=trash-enabled]").click();
    await settings.getByRole("button", { name: "Save" }).click();
    await confirm.getByText("1 item is still in the trash").waitFor();
    await page.waitForFunction(() => {
      const modal = document.querySelector(".modal.show");
      return modal && getComputedStyle(modal).opacity === "1";
    });
    await page.screenshot({ path: join(artifacts, `${label}-disable.png`) });
    await confirm.getByRole("button", { name: "Cancel" }).click();
    await confirm.waitFor({ state: "detached" });
    assert.equal(await navTrash.count(), 1);
    await settings.getByRole("button", { name: "Save" }).click();
    await confirm
      .getByRole("button", { name: "Empty trash & disable" })
      .click();
    await settings.locator(".trash-usage").getByText("0 items").waitFor();
    await navTrash.waitFor({ state: "detached" });
    assert.equal(await settings.locator("#trash-enabled").isChecked(), false);
    await page.reload({ waitUntil: "networkidle" });
    await settings.locator(".trash-usage").waitFor();
    assert.equal(await navTrash.count(), 0);
    // Turning it back on with an empty trash asks nothing.
    await settings.locator("label[for=trash-enabled]").click();
    await settings.getByRole("button", { name: "Save" }).click();
    await page.locator(".navbar-buttons a.nav-trash").waitFor();
    assert.equal(await confirm.count(), 0);
  } else {
    await section.getByRole("button", { name: "Delete forever" }).click();
    await section.locator(".trash-empty").waitFor();
    await page.screenshot({ path: join(artifacts, `${label}-restored.png`) });
  }
  assert.deepEqual(errors, []);
  await page.close();
  await instance.stop();
  instance = undefined;
}

try {
  await check({ width: 1280, height: 900 }, "desktop");
  await check({ width: 390, height: 844 }, "mobile");
  passed = true;
} finally {
  await instance?.stop();
  await browser.close();
  if (passed && !process.env.STASH_BROWSER_SCREENSHOTS)
    await rm(root, { recursive: true, force: true });
}
