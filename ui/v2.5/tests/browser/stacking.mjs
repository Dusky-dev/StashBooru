import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { createServer } from "vite";

// Duplicates page Stacking tab (experimental): hidden while off, asks for
// stacks only on its tab, shows existing stacks, passes only the included
// members to the stack dialog, compares full size with zoom, and deletes one
// Image only through the native delete dialog.
const engines = await import(process.env.PLAYWRIGHT_MODULE ?? "playwright");
const root = path.resolve(import.meta.dirname, "../..");
const server = await createServer({
  root,
  server: { host: "127.0.0.1", port: 0 },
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

const member = (id, stackID) => ({
  id,
  width: 640,
  height: 480,
  fileSize: 1000 * id,
  preferred: id === 1 || id === 4,
  ...(stackID ? { stackID } : {}),
});
const stackingClusters = [
  {
    ids: [1, 2, 3],
    members: [member(1), member(2), member(3, 7)],
    preferredID: 1,
    stacks: [{ id: 7, title: "Pair", version: 2, memberCount: 2 }],
    score: 0.97,
  },
  { ids: [4, 5], members: [member(4), member(5)], preferredID: 4 },
];
const plainClusters = stackingClusters.map(({ ids, preferredID }) => ({
  ids,
  preferredID,
  members: ids.map((id) => member(id)),
}));

async function open(viewport, stacking, view) {
  const page = await browser.newPage({ viewport });
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const asked = [];
  await page.route("**/image/visual-similarity/clusters?*", (route) => {
    const params = new URL(route.request().url()).searchParams;
    asked.push(params);
    return route.fulfill({
      json: {
        method: "embedding",
        indexedImages: 5,
        totalImages: 5,
        clusters:
          params.get("stacks") === "true" ? stackingClusters : plainClusters,
      },
    });
  });
  await page.route("**/image/*/thumbnail", (route) =>
    route.fulfill({
      contentType: "image/svg+xml",
      body: '<svg xmlns="http://www.w3.org/2000/svg" width="64" height="48"><rect width="64" height="48" fill="#557"/></svg>',
    })
  );
  const query = new URLSearchParams({ stacking, method: "embedding" });
  if (view) query.set("view", view);
  await page.goto(`${baseURL}/tests/browser/fixtures/stacking.html?${query}`);
  await page.getByRole("heading", { name: "Review similar images" }).waitFor();
  for (let i = 0; i < 40 && asked.length < 1; i++)
    await page.waitForTimeout(50);
  return { page, errors, asked };
}

const dialogIDs = async (page) => {
  await page.waitForFunction(() => window.stackingFixture.requested.length > 0);
  await page.waitForTimeout(300);
  const ids = await page.evaluate(() =>
    window.stackingFixture.requested
      .filter((r) => r.operation === "FindImage")
      .map((r) => r.id)
  );
  await page.evaluate(() => {
    window.stackingFixture.requested.length = 0;
  });
  return ids.sort();
};

try {
  for (const [name, viewport] of [
    ["desktop", { width: 1440, height: 1000 }],
    ["mobile", { width: 390, height: 844 }],
  ]) {
    // Off: no tab, a ?view=stacking link shows Duplicates, no stack request.
    {
      const { page, errors, asked } = await open(viewport, "off", "stacking");
      await page
        .getByRole("button", { name: "Review removal" })
        .first()
        .waitFor();
      assert.equal(await page.locator("#duplicate-view-stacking").count(), 0);
      assert.equal(asked[0].get("stacks"), null, "off never asks for stacks");
      assert.deepEqual(errors, []);
      await page.close();
    }

    // On: the Stacking tab asks for stacks and shows existing ones.
    const { page, errors, asked } = await open(viewport, "on", "stacking");
    assert.equal(asked[0].get("stacks"), "true");
    const groups = page.locator(".stacking-review-group");
    await groups.first().waitFor();
    assert.equal(await groups.count(), 2);
    const first = groups.nth(0);
    await first.getByText("Pair").waitFor();
    await first.getByText("In stack 7").waitFor();
    await first.getByText("97% similar").waitFor();
    // No Duplicates removal review here; each Image has its own Delete.
    assert.equal(
      await page.getByRole("button", { name: "Review removal" }).count(),
      0
    );
    assert.equal(await first.locator(".stacking-review-delete").count(), 3);

    if (shots) await page.screenshot({ path: `${shots}/stacking-${name}.png` });

    // Leave Image 2 out, then add the rest to the existing stack: the dialog
    // gets one member of that stack plus the included unstacked Image.
    await first.getByLabel("Include").nth(1).uncheck();
    await first
      .getByRole("button", { name: "Add included Images to this stack" })
      .click();
    assert.deepEqual(await dialogIDs(page), ["1", "3"]);
    await page.keyboard.press("Escape");
    await page.locator(".modal").waitFor({ state: "detached" });

    // A group with no stacks creates one from its included Images.
    const second = groups.nth(1);
    await second
      .getByRole("button", { name: "Create stack from included" })
      .click();
    assert.deepEqual(await dialogIDs(page), ["4", "5"]);
    await page.keyboard.press("Escape");
    await page.locator(".modal").waitFor({ state: "detached" });

    // One included Image cannot make a stack.
    await second.getByLabel("Include").nth(0).uncheck();
    assert.ok(
      await second
        .getByRole("button", { name: "Create stack from included" })
        .isDisabled()
    );

    // Not a stack hides the group until the next search.
    await second
      .getByRole("button", { name: "Not a stack (hide until next search)" })
      .click();
    assert.equal(await groups.count(), 1);

    // Clicking an Image compares full size with zoom; its Include box is
    // the card's own pick.
    await first.getByRole("button", { name: "Compare Image 2" }).click();
    const compare = page.locator(".modal");
    await compare.getByText("Compare similar Images").waitFor();
    await compare.getByRole("button", { name: "Zoom in" }).click();
    await compare.getByText("150%").waitFor();
    assert.ok(await compare.getByRole("checkbox").first().isChecked());
    await compare.getByRole("button", { name: "Back to groups" }).click();
    await compare.waitFor({ state: "detached" });
    await page.evaluate(() => {
      window.stackingFixture.requested.length = 0;
    });
    // Delete asks first, then removes only that Image from its group.
    await first.getByRole("button", { name: "Delete Image 2" }).click();
    const confirm = page.locator(".modal");
    await confirm.getByRole("button", { name: "Delete" }).click();
    await confirm.waitFor({ state: "detached" });
    const destroyed = await page.evaluate(() =>
      window.stackingFixture.requested.filter(
        (r) => r.operation === "ImagesDestroy"
      )
    );
    assert.deepEqual(
      destroyed.map((r) => r.ids),
      [["2"]]
    );
    assert.equal(await first.getByText("Image 2", { exact: true }).count(), 0);
    assert.equal(await first.locator(".stacking-review-delete").count(), 2);

    // Duplicates tab: its own request, no stacks, its own keep/remove picks.
    await page.click("#duplicate-view-duplicates");
    await page
      .getByRole("button", { name: "Review removal" })
      .first()
      .waitFor();
    assert.equal(asked.at(-1).get("stacks"), null);
    assert.equal(await page.locator(".stacking-review-group").count(), 0);
    assert.equal(await page.locator(".duplicate-review-group").count(), 2);
    assert.deepEqual(errors, []);
    await page.close();
    console.log(
      `${name}: Stacking tab gating, stacks, picks, compare, delete passed`
    );
  }
} finally {
  await browser.close();
  await server.close();
}
