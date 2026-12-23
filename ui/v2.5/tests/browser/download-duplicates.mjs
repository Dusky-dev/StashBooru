import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { createServer } from "vite";

// The re-downloaded duplicates dialog against a browser-local API fixture.
const engines = await import(process.env.PLAYWRIGHT_MODULE ?? "playwright");
const server = await createServer({
  root: path.resolve(import.meta.dirname, "../.."),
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

const copy = (imageID, name, day) => ({
  imageID,
  path: `/library/pawchive/${name}`,
  convertedAt: `2026-12-${day}T12:00:00Z`,
});
const allGroups = [
  {
    originalMD5: "b32deecc1ad045a293957c72d84139d8",
    keep: copy(
      10,
      "[patreon_194961034](unknown).unknown_b32dee.converted-36ffd146.jxl",
      "01"
    ),
    remove: [
      copy(
        20,
        "[patreon_194961034](unknown).unknown_b32dee.converted-2eb18486.jxl",
        "22"
      ),
    ],
    suggested: true,
  },
  {
    originalMD5: "54daa09053afc84d1a5cbbc1dcf2abb4",
    keep: copy(30, "first.converted-11111111.jxl", "02"),
    remove: [copy(40, "showcase.converted-22222222.jxl", "03")],
    suggested: false,
  },
];

try {
  for (const viewport of [
    { width: 1280, height: 900 },
    { width: 390, height: 844 },
  ]) {
    const page = await browser.newPage({ viewport });
    let groups = structuredClone(allGroups);
    const posts = [];
    const reads = [];
    await page.route("**/image/*/thumbnail", (route) =>
      route.fulfill({
        contentType: "image/svg+xml",
        body: '<svg xmlns="http://www.w3.org/2000/svg" width="48" height="48"><rect width="48" height="48" fill="#20334d"/></svg>',
      })
    );
    await page.route("**/booru-browser/download-duplicates*", async (route) => {
      const request = route.request();
      if (request.method() === "GET") {
        reads.push(new URL(request.url()).search);
        await route.fulfill({
          json: { dismissed: false, truncated: false, groups },
        });
        return;
      }
      const body = JSON.parse(request.postData() ?? "{}");
      posts.push(body);
      if (body.action === "remove") {
        groups = groups.filter(
          (group) =>
            !group.remove.some((item) => body.remove.includes(item.imageID))
        );
        await route.fulfill({
          json: {
            results: body.remove.map((imageID) => ({
              imageID,
              keepImageID: 10,
              added: { characters: 0, artists: 1, copyrights: 0, tags: 2 },
              receipts: 1,
            })),
          },
        });
        return;
      }
      await route.fulfill({ json: { dismissed: true } });
    });
    await page.goto(
      `${baseURL}/tests/browser/fixtures/download-duplicates.html`
    );
    const dialog = page.getByRole("dialog");
    await dialog.getByText("Re-downloaded duplicates").waitFor();
    // The re-download is pre-selected; the same file from another post is not.
    const redownload = dialog.getByRole("checkbox", {
      name: /converted-2eb18486/,
    });
    const repost = dialog.getByRole("checkbox", { name: /showcase/ });
    assert.equal(await redownload.isChecked(), true);
    assert.equal(await repost.isChecked(), false);
    await dialog.getByText("1 pair is the same file").waitFor();
    if (shots) {
      // Let the modal finish fading in.
      await page.waitForTimeout(500);
      await page.screenshot({
        path: path.join(shots, `download-duplicates-${viewport.width}.png`),
      });
    }
    // Nothing is sent until the second confirmation.
    await dialog.getByRole("button", { name: "Remove 1 newer copy" }).click();
    await dialog.getByText("Delete 1 newer copy and its file?").waitFor();
    assert.equal(posts.length, 0, "removed before confirming");
    await dialog.getByRole("button", { name: "Delete 1" }).click();
    await dialog.getByText("Removed 1 newer copy.", { exact: false }).waitFor();
    assert.deepEqual(posts, [{ action: "remove", remove: [20] }]);
    // The repost is still listed after the refresh and still unselected.
    assert.equal(await repost.isChecked(), false);
    await dialog.getByRole("button", { name: "Don't show again" }).click();
    await dialog.waitFor({ state: "hidden" });
    assert.deepEqual(posts.at(-1), { action: "dismiss" });
    assert.ok(reads.every((search) => search === "?review=1"));
    // Outside Settings the check runs once per session, since the server
    // re-hashes paired files for it.
    reads.length = 0;
    const browsing = `${baseURL}/tests/browser/fixtures/download-duplicates.html?browsing`;
    await page.evaluate(() => sessionStorage.clear());
    await page.goto(browsing);
    await dialog.getByRole("button", { name: "Later" }).click();
    await dialog.waitFor({ state: "hidden" });
    assert.deepEqual(reads, [""]);
    await page.reload();
    await page
      .getByRole("heading", { name: "Download duplicates fixture" })
      .waitFor();
    await page.waitForTimeout(300);
    assert.deepEqual(reads, [""], "checked again in the same session");
    await page.close();
  }
  console.log(
    "Download duplicates dialog: pre-selection, two-step delete, refresh and dismiss passed."
  );
} finally {
  await browser.close();
  await server.close();
}
