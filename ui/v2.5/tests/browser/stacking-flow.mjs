import assert from "node:assert/strict";
import { mkdtemp, mkdir, writeFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { startIsolatedServer } from "./helpers/isolated-server.mjs";

// Duplicates page Stacking tab on a real server and database: create a stack
// from two of three similar Images, see it offered on the next search, add
// the third, and the group is gone once all three share one stack.
assert.ok(process.env.STASH_BROWSER_BINARY, "Set STASH_BROWSER_BINARY");
const binary = resolve(process.env.STASH_BROWSER_BINARY);
const ui = process.env.STASH_BROWSER_UI;
const { chromium } = await import(
  process.env.PLAYWRIGHT_MODULE ?? "playwright"
);
const root = await mkdtemp(join(tmpdir(), "stashbooru-stacking-"));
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
  // Three different files (distinct checksums) of a similar picture.
  const pngs = await page.evaluate(() =>
    ["#3a2550", "#3b2550", "#3a2650"].map((colour) => {
      const canvas = document.createElement("canvas");
      canvas.width = 160;
      canvas.height = 120;
      const context = canvas.getContext("2d");
      context.fillStyle = colour;
      context.fillRect(0, 0, 160, 120);
      return canvas.toDataURL("image/png").split(",")[1];
    })
  );
  for (const [index, png] of pngs.entries())
    await writeFile(
      join(media, `similar-${index}.png`),
      Buffer.from(png, "base64")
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
    'mutation { configureUISetting(key: "stackingEnabled", value: true) }'
  );
  await call(
    page,
    url,
    "mutation($path: String!) {metadataScan(input: {paths: [$path]})}",
    { path: media }
  );
  let images = [];
  for (let attempt = 0; attempt < 120 && images.length < 3; attempt++) {
    images = (
      await call(
        page,
        url,
        '{findImages(filter: {per_page: -1, sort: "path"}) {images {id visual_files {... on ImageFile {id}}}}}'
      )
    ).findImages.images;
    if (images.length < 3) await new Promise((done) => setTimeout(done, 250));
  }
  assert.equal(images.length, 3);
  // The same pHash for all three primary files.
  for (const image of images)
    await call(
      page,
      url,
      "mutation($input:FileSetFingerprintsInput!){fileSetFingerprints(input:$input)}",
      {
        input: {
          id: image.visual_files[0].id,
          fingerprints: [{ type: "phash", value: "8000000000000000" }],
        },
      }
    );
  const [first, second, third] = images.map((image) => image.id);

  await page.goto(url + "/image-duplicates?view=stacking&method=phash", {
    waitUntil: "networkidle",
  });
  const group = page.locator(".stacking-review-group");
  await group.first().waitFor();
  assert.equal(await group.count(), 1);
  assert.equal(await group.locator(".duplicate-review-image").count(), 3);
  // Each Image has its own Delete (asks first); there is no group removal.
  assert.equal(await group.locator(".stacking-review-delete").count(), 3);
  assert.equal(await page.locator(".btn-danger").count(), 0);

  // Leave the third out and create a stack from the first two.
  await group.getByLabel("Include").nth(2).uncheck();
  await group
    .getByRole("button", { name: "Create stack from included" })
    .click();
  const dialog = page.locator(".modal");
  await dialog.getByRole("button", { name: "Create stack" }).click();
  await dialog.waitFor({ state: "detached" });
  // Stacked Images leave the group; one left is no group.
  await page.waitForFunction(
    () => document.querySelectorAll(".stacking-review-group").length === 0
  );

  // A new search offers the existing stack to the third Image, shown by
  // its one member closest to the third.
  await page.getByRole("button", { name: "Find similar images" }).click();
  await group.first().waitFor();
  assert.equal(await group.getByText(/^In stack /).count(), 1);
  assert.equal(await group.locator(".duplicate-review-image").count(), 2);
  await group
    .getByRole("button", { name: "Add included Images to this stack" })
    .click();
  const add = dialog.getByRole("button", { name: /^Add selection to stack / });
  await add.click();
  await dialog.getByRole("button", { name: "Save stack" }).waitFor();
  const stack = (
    await call(
      page,
      url,
      `{findImage(id: ${third}) {visual_stack {id member_count}}}`
    )
  ).findImage.visual_stack;
  assert.equal(stack?.member_count, 3, "the third Image joined the stack");
  const firstStack = (
    await call(page, url, `{findImage(id: ${first}) {visual_stack {id}}}`)
  ).findImage.visual_stack;
  assert.equal(firstStack.id, stack.id, "added, not a new stack");
  await page.keyboard.press("Escape");
  await dialog.waitFor({ state: "detached" });

  // All three in one stack: the group is no longer offered.
  await page.getByRole("button", { name: "Find similar images" }).click();
  await page.waitForLoadState("networkidle");
  await page.getByText("No duplicate groups found").waitFor();
  assert.equal(await group.count(), 0);
  assert.ok(second);
  assert.deepEqual(errors, []);
  await page.close();
  await instance.stop();
  instance = undefined;
  console.log(
    `Stacking ${label}: create from included, existing stack offered, add without merging, stacked group hidden passed.`
  );
}
try {
  await check({ width: 1440, height: 1000 }, "desktop");
  await check({ width: 390, height: 844 }, "mobile");
  passed = true;
} finally {
  await browser.close();
  await instance?.stop();
  if (passed && process.env.STASH_BROWSER_SCREENSHOTS)
    await rm(root, { recursive: true, force: true });
  else console.log("Isolated Stacking fixture: " + root);
}
