import assert from "node:assert/strict";
import { mkdtemp, mkdir, writeFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { dragReorder } from "./helpers/dragReorder.mjs";
import { startIsolatedServer } from "./helpers/isolated-server.mjs";

// Image details panel: filename layout tokens, resizing, hiding and the
// remembered layout, on an isolated server and library.
assert.ok(process.env.STASH_BROWSER_BINARY, "Set STASH_BROWSER_BINARY");
const binary = resolve(process.env.STASH_BROWSER_BINARY);
const ui = process.env.STASH_BROWSER_UI;
const { chromium } = await import(
  process.env.PLAYWRIGHT_MODULE ?? "playwright"
);
const root = await mkdtemp(join(tmpdir(), "stashbooru-image-details-"));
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
const name =
  "[afrobull](hyrule_warriors+the_legend_of_zelda).link+linkle_0123456789abcdef0123456789abcdef.png";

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
  const [png, other] = await page.evaluate(() =>
    ["#3a2550", "#25503a"].map((colour) => {
      const canvas = document.createElement("canvas");
      canvas.width = 160;
      canvas.height = 120;
      const context = canvas.getContext("2d");
      context.fillStyle = colour;
      context.fillRect(0, 0, 160, 120);
      return canvas.toDataURL("image/png").split(",")[1];
    })
  );
  await writeFile(join(media, name), Buffer.from(png, "base64"));
  await writeFile(join(media, "holiday.png"), Buffer.from(other, "base64"));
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
  let images = [];
  for (let attempt = 0; attempt < 120 && images.length < 2; attempt++) {
    images = (
      await call(
        page,
        url,
        '{findImages(filter: {per_page: -1, sort: "path"}) {images {id files {path}}}}'
      )
    ).findImages.images;
    if (images.length < 2) await new Promise((done) => setTimeout(done, 250));
  }
  assert.equal(images.length, 2);
  const tagged = images.find((image) => image.files[0].path.endsWith(name));
  const plain = images.find((image) => image !== tagged);

  await page.goto(url + "/images/" + tagged.id, { waitUntil: "networkidle" });
  // The path leads the file details; filename tokens are off by default.
  await page.locator(".image-file-info dt").first().waitFor();
  assert.equal(
    (await page.locator(".image-file-info dt").first().innerText()).trim(),
    "Path:"
  );
  assert.ok(
    (await page.locator(".image-file-path").innerText()).endsWith(name),
    "the media path is shown"
  );
  assert.equal(await page.locator(".filename-token").count(), 0);
  await call(
    page,
    url,
    'mutation { configureUISetting(key: "showImageFilenameTokens", value: true) }'
  );
  await page.reload({ waitUntil: "networkidle" });
  // With the setting on: one row per token, one chip per name as the
  // filename tagging source reads it.
  const tokens = page.locator(".image-file-info .filename-token-name");
  await tokens.first().waitFor();
  assert.deepEqual(await tokens.allInnerTexts(), [
    "Artist",
    "Copyright",
    "Character",
    "MD5",
    "Type",
  ]);
  assert.deepEqual(
    await page
      .locator(".image-file-info .filename-token-value")
      .allInnerTexts(),
    [
      "afrobull",
      "hyrule warriors",
      "the legend of zelda",
      "link",
      "linkle",
      "0123456789abcdef0123456789abcdef",
      "PNG",
    ]
  );
  // Long values wrap instead of being cut off.
  const clipped = await page.evaluate(() =>
    [...document.querySelectorAll(".image-file-info dd, .image-file-info dd *")]
      .filter(
        (cell) =>
          cell.scrollWidth > cell.clientWidth + 1 ||
          cell.scrollHeight > cell.clientHeight + 1
      )
      .map((cell) => cell.textContent)
  );
  assert.deepEqual(clipped, [], "no details value is cut off");
  await page.screenshot({
    path: join(artifacts, `image-details-${label}.png`),
  });

  const tabs = page.locator(".image-tabs");
  const separator = page.getByRole("separator", {
    name: "Resize details panel",
  });
  const customize = page.getByRole("button", { name: "Customize details" });
  const done = page.locator(".image-details-customize-done");
  const md5Label = page.locator(".image-file-info dt", { hasText: "MD5" });
  // Resizing is only offered while customizing.
  assert.equal(await separator.count(), 0, "no resize outside customizing");
  // Any part can be removed while customizing, and brought back.
  await customize.click();
  await page.getByRole("button", { name: "Remove MD5" }).click();
  await page.screenshot({
    path: join(artifacts, `image-details-${label}-customizing.png`),
  });
  await done.click();
  assert.equal(await md5Label.count(), 0, "a removed part is gone");
  await page.reload({ waitUntil: "networkidle" });
  await page.locator(".image-file-info dt").first().waitFor();
  assert.equal(await md5Label.count(), 0, "removals are remembered");
  await customize.click();
  await page.getByRole("button", { name: "Bring back MD5" }).click();
  await done.click();
  assert.equal(await md5Label.count(), 1, "a removed part comes back");

  // Parts move with the arrow keys or by dragging, within their group, and the
  // order is remembered until reset.
  const order = (group) =>
    page.evaluate(
      (name) =>
        [...document.querySelectorAll(`[data-details-group="${name}"]`)]
          .filter((item) => item.offsetParent !== null)
          .map((item) => item.dataset.detailsItem),
      group
    );
  const firstLabel = async () =>
    (await page.locator(".image-file-info dt").first().innerText()).trim();
  const resetOrder = page.getByRole("button", {
    name: "Reset to default position",
  });
  await customize.click();
  assert.equal(await resetOrder.isDisabled(), true, "nothing moved yet");
  const defaultDetails = await order("details");
  assert.equal(defaultDetails.at(-1), "file_info");
  const grip = (name) =>
    page.getByRole("button", { name: `Drag ${name} to reorder`, exact: true });
  await grip("Path").press("ArrowDown");
  assert.equal(await firstLabel(), "MD5 Checksum:", "Path moved below MD5");
  await page.evaluate(() => window.scrollTo(0, 0));
  await dragReorder(
    page,
    grip("Rating and actions"),
    page.locator('[data-details-item="subheader"]'),
    {
      touch: label === "mobile",
      shot: join(artifacts, `image-details-${label}-carrying.png`),
    }
  );
  const header = await order("header");
  assert.ok(
    header.indexOf("toolbar") >= 0 &&
      header.indexOf("toolbar") < header.indexOf("subheader"),
    `Rating and actions dragged above the summary: ${header}`
  );
  await page.screenshot({
    path: join(artifacts, `image-details-${label}-moved.png`),
  });
  await done.click();
  assert.equal(
    await firstLabel(),
    "MD5 Checksum:",
    "the order applies after Done"
  );
  await page.reload({ waitUntil: "networkidle" });
  await page.locator(".image-file-info dt").first().waitFor();
  assert.equal(await firstLabel(), "MD5 Checksum:", "the order is remembered");
  await customize.click();
  assert.deepEqual(await order("header"), header);
  await resetOrder.click();
  assert.equal(await firstLabel(), "Path:", "reset puts Path back first");
  assert.deepEqual(await order("details"), defaultDetails);
  assert.equal(await resetOrder.isDisabled(), true, "nothing moved now");
  await done.click();

  // Details tab parts move among themselves: once a tag is added there is
  // more than File info to show.
  const { tagCreate } = await call(
    page,
    url,
    'mutation { tagCreate(input: {name: "blue sky"}) { id } }'
  );
  await call(
    page,
    url,
    "mutation($id: ID!, $tag: ID!) { imageUpdate(input: {id: $id, tag_ids: [$tag]}) { id } }",
    { id: tagged.id, tag: tagCreate.id }
  );
  await page.reload({ waitUntil: "networkidle" });
  await page.locator(".image-file-info dt").first().waitFor();
  await customize.click();
  const withTag = await order("details");
  assert.ok(withTag.includes("tags"), `${withTag}`);
  assert.equal(withTag.at(-1), "file_info");
  await grip("File info").press("ArrowUp");
  const upOne = await order("details");
  assert.deepEqual(upOne.slice(-2), ["file_info", withTag.at(-2)], `${upOne}`);
  // A mouse can drag the part itself, not only its handle.
  const fileRow = (text) =>
    page.locator(".image-details-item-row", {
      has: page.locator("dt", { hasText: text }),
    });
  await dragReorder(
    page,
    fileRow("MD5 Checksum").locator("> .image-details-item-content"),
    fileRow("Path:")
  );
  assert.equal(await firstLabel(), "MD5 Checksum:", "MD5 dragged above Path");
  await page.reload({ waitUntil: "networkidle" });
  await customize.click();
  assert.deepEqual(await order("details"), upOne, "remembered");
  await resetOrder.click();
  assert.deepEqual(await order("details"), withTag);
  await done.click();

  if (viewport.width >= 1200) {
    await customize.click();
    const before = (await tabs.boundingBox()).width;
    await separator.focus();
    await page.keyboard.press("ArrowRight");
    await page.keyboard.press("Shift+ArrowRight");
    const wider = (await tabs.boundingBox()).width;
    assert.ok(wider >= before + 95, `resized from ${before} to ${wider}`);
    await separator.blur();
    const box = await separator.boundingBox();
    await page.mouse.move(box.x + box.width / 2, box.y + 40);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width / 2 - 60, box.y + 40, {
      steps: 4,
    });
    // Dragging does not tint the strip or select text.
    assert.equal(
      await separator.evaluate(
        (node) => getComputedStyle(node).backgroundColor
      ),
      "rgba(0, 0, 0, 0)"
    );
    assert.equal(await page.evaluate(() => String(getSelection())), "");
    await page.screenshot({
      path: join(artifacts, `image-details-${label}-dragging.png`),
    });
    await page.mouse.up();
    const dragged = (await tabs.boundingBox()).width;
    assert.ok(
      Math.abs(dragged - (wider - 60)) <= 4,
      `dragged to ${dragged}, expected ${wider - 60}`
    );
    await page.reload({ waitUntil: "networkidle" });
    assert.ok(
      Math.abs((await tabs.boundingBox()).width - dragged) <= 2,
      "the width is remembered"
    );
    assert.equal(await separator.count(), 0, "customizing ends on reload");
    // Hide sits where Details appears once hidden: the Image's top-left.
    const hide = page.getByRole("button", { name: "Hide details" });
    const hideBox = await hide.boundingBox();
    const title = await page.locator(".image-tabs .image-header").boundingBox();
    assert.ok(hideBox.width >= 24 && hideBox.height >= 24, "a usable size");
    assert.ok(
      hideBox.y + hideBox.height <= title.y + 1,
      "above the title, not over it"
    );
    // Hiding while customizing ends customizing.
    await customize.click();
    await hide.click();
    await page.waitForFunction(() =>
      document.activeElement?.classList.contains("image-details-show")
    );
    const showBox = await page
      .getByRole("button", { name: "Show details" })
      .boundingBox();
    assert.ok(
      Math.abs(showBox.y - hideBox.y) <= 2 &&
        Math.abs(showBox.x - hideBox.x) <= 2,
      `Details appears where Hide was (${showBox.x},${showBox.y} vs ${hideBox.x},${hideBox.y})`
    );
  } else {
    await customize.click();
    assert.equal(await separator.isVisible(), false, "no resize on mobile");
    await page.locator(".image-details-toggle").click();
  }
  assert.equal(await tabs.isVisible(), false, "Hide details hides the panel");
  await page.screenshot({
    path: join(artifacts, `image-details-${label}-hidden.png`),
  });
  await page.reload({ waitUntil: "networkidle" });
  assert.equal(await tabs.isVisible(), false, "hidden stays hidden");
  const show = page.getByRole("button", { name: "Show details" });
  const showBox = await show.boundingBox();
  assert.ok(showBox.width >= 24 && showBox.height >= 24, "a usable size");
  if (viewport.width >= 1200) {
    // A compact button beside the Image, not a bar across the page.
    const image = await page.locator(".image-container").boundingBox();
    assert.ok(showBox.width <= 160, `Show details is ${showBox.width}px wide`);
    assert.ok(
      image.x >= showBox.x + showBox.width - 1,
      "the Image is beside it"
    );
    assert.ok(image.y <= showBox.y + 40, "the Image is not pushed below it");
  }
  await show.click();
  await tabs.waitFor();
  assert.equal(await separator.count(), 0, "shown again, not customizing");
  if (viewport.width >= 1200) {
    // One button for both states: keyboard focus stays on it.
    await page.waitForFunction(() =>
      document.activeElement?.classList.contains("image-details-hide")
    );
    await page.keyboard.press("Enter");
    await page.waitForFunction(() =>
      document.activeElement?.classList.contains("image-details-show")
    );
    await page.keyboard.press("Enter");
    await tabs.waitFor();
  }

  // A filename outside the layout shows no tokens.
  await page.goto(url + "/images/" + plain.id, { waitUntil: "networkidle" });
  await page.locator(".image-file-info").first().waitFor();
  assert.equal(
    await page.locator(".image-file-info .filename-token-name").count(),
    0
  );

  // Experimental Mask restoration: not in Operations by default; its
  // Experimental switch adds it.
  const restoration = page.getByRole("button", {
    name: "Mask restoration…",
    exact: true,
  });
  // Experimental Upscaling: a new library has it off, so Operations offers
  // no upscale until its switch is on.
  const upscale = page.getByRole("button", { name: "Upscale image…" });
  await page.locator("#operation-menu").click();
  await page.getByRole("button", { name: "Convert media…" }).waitFor();
  assert.equal(await upscale.count(), 0);
  assert.equal(await restoration.count(), 0);
  await page.keyboard.press("Escape");
  const refused = await page.request.post(url + "/image/upscale", {
    data: {},
  });
  assert.equal(refused.status(), 403);
  await call(
    page,
    url,
    'mutation { configureUISetting(key: "upscalingEnabled", value: true) }'
  );
  await page.reload({ waitUntil: "networkidle" });
  await page.locator("#operation-menu").click();
  await upscale.waitFor();
  assert.equal(await restoration.count(), 0);
  await page.keyboard.press("Escape");
  await call(
    page,
    url,
    'mutation { configureUISetting(key: "maskRestorationEnabled", value: true) }'
  );
  await page.reload({ waitUntil: "networkidle" });
  await page.locator("#operation-menu").click();
  await restoration.waitFor();
  await page.keyboard.press("Escape");

  // Experimental More like this, Automatic: one request when the details
  // show; a fresh library has no embeddings, so it explains where to make
  // them instead of failing.
  await call(
    page,
    url,
    'mutation { configureUISetting(key: "moreLikeThis", value: "auto") }'
  );
  const similar = page.waitForResponse((response) =>
    response.url().includes(`/image/${plain.id}/more-like-this`)
  );
  await page.reload({ waitUntil: "networkidle" });
  assert.equal((await similar).status(), 200);
  await page
    .locator(".more-like-this")
    .getByRole("link", {
      name: "Settings › Processing › Similarity and AI tagging",
    })
    .waitFor();
  // Stacking tab data: the clusters route accepts stacks=true on a real
  // server and database (this library has no pHashes, so no groups).
  const stacking = await page.request.get(
    url +
      "/image/visual-similarity/clusters?method=phash&distance=8&stacks=true"
  );
  assert.equal(stacking.status(), 200, await stacking.text());
  const stackingGroups = (await stacking.json()).clusters;
  assert.ok(Array.isArray(stackingGroups));
  for (const group of stackingGroups)
    assert.ok(group.members.every((member) => !member.stackID));
  // Sub-Copyrights are put in order by dragging, then saved.
  const create = (input) =>
    call(
      page,
      url,
      "mutation($input: CopyrightCreateInput!) { copyrightCreate(input: $input) { id } }",
      { input }
    ).then((data) => data.copyrightCreate.id);
  const parent = await create({ name: "Parent series" });
  for (const child of ["First arc", "Second arc", "Third arc"])
    await create({ name: child, parent_ids: [parent] });
  await page.goto(`${url}/copyrights/${parent}`, { waitUntil: "networkidle" });
  const arcs = page.locator(".copyright-child-order [data-reorder-id]");
  const arcNames = async () =>
    (await arcs.allInnerTexts()).map((text) => text.trim());
  await arcs.first().waitFor();
  const arcsBefore = await arcNames();
  await dragReorder(page, arcs.nth(0).locator(".reorder-handle"), arcs.nth(2), {
    touch: label === "mobile",
  });
  const arcsAfter = [arcsBefore[1], arcsBefore[2], arcsBefore[0]];
  assert.deepEqual(await arcNames(), arcsAfter);
  await page.screenshot({
    path: join(artifacts, `copyright-order-${label}.png`),
  });
  await page.getByRole("button", { name: "Save Sub-Copyright order" }).click();
  await page.waitForLoadState("networkidle");
  await page.reload({ waitUntil: "networkidle" });
  await arcs.first().waitFor();
  assert.deepEqual(await arcNames(), arcsAfter, "the saved order is kept");
  assert.deepEqual(errors, []);
  await page.close();
  await instance.stop();
  instance = undefined;
  console.log(
    `Image details ${label}: path first, filename tokens setting, no cut-off values, customize (remove, bring back, move, reset positions, resize only while customizing), hide in place, remembered layout, More like this (not indexed) and stacking clusters passed.`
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
  else console.log("Isolated Image details fixture: " + root);
}
