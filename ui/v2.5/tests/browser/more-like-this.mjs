import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { createServer } from "vite";

// Image details "More like this" (experimental): off asks nothing, Button
// asks on click, Automatic asks once the panel is shown; a late answer for a
// previous Image is never shown, and not-indexed/error states stay inline.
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
const settle = (page) => page.waitForTimeout(400);

async function open(viewport, mode, answer) {
  const page = await browser.newPage({ viewport });
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const asked = [];
  await page.route("**/image/*/more-like-this?*", async (route) => {
    const url = new URL(route.request().url());
    const id = url.pathname.split("/").at(-2);
    asked.push({ id, limit: url.searchParams.get("limit") });
    const reply = await answer(id);
    try {
      await route.fulfill(reply);
    } catch {
      // The component aborted this request (the Image changed).
    }
  });
  await page.goto(
    `${baseURL}/tests/browser/fixtures/more-like-this.html?mode=${mode}`
  );
  await page.getByRole("heading", { name: "More like this fixture" }).waitFor();
  return { page, errors, asked };
}

const titles = (page) =>
  page
    .locator(".more-like-this-item img")
    .evaluateAll((images) => images.map((image) => image.alt));

try {
  for (const [name, viewport] of [
    ["desktop", { width: 1440, height: 1000 }],
    ["mobile", { width: 390, height: 844 }],
  ]) {
    // Off: nothing rendered, nothing asked, even with the panel shown.
    {
      const { page, errors, asked } = await open(viewport, "off", () => ({
        json: { indexed: true, ids: [5] },
      }));
      await page.click("#show-panel");
      await settle(page);
      assert.equal(asked.length, 0, "off makes no request");
      assert.equal(await page.locator(".more-like-this").count(), 0);
      assert.deepEqual(errors, []);
      await page.close();
    }

    // Button: asks only on click; closest-first order kept, gone Images
    // dropped; another Image shows the button again.
    {
      const { page, errors, asked } = await open(viewport, "button", () => ({
        json: { indexed: true, ids: [5, 404, 3] },
      }));
      await page.click("#show-panel");
      const button = page.getByRole("button", { name: "Show more like this" });
      await button.waitFor();
      await settle(page);
      assert.equal(asked.length, 0, "button mode waits for the click");
      await button.click();
      await page.locator(".more-like-this-item").nth(1).waitFor();
      assert.deepEqual(asked, [{ id: "1", limit: "12" }]);
      assert.deepEqual(await titles(page), ["Image 5", "Image 3"]);
      assert.equal(
        await page.locator(".more-like-this-item").first().getAttribute("href"),
        "/images/5"
      );
      const box = await page.locator(".more-like-this-grid").boundingBox();
      assert.ok(box.x + box.width <= viewport.width, "grid fits the viewport");
      if (shots)
        await page.screenshot({ path: `${shots}/more-like-this-${name}.png` });
      await page.click("#next-image");
      await button.waitFor();
      await settle(page);
      assert.equal(asked.length, 1, "a new Image waits for its own click");
      assert.deepEqual(errors, []);
      await page.close();
    }

    // Automatic: nothing while hidden, one request when shown, none on
    // re-showing; a slow answer for Image 1 is dropped after moving to 2.
    {
      const { page, errors, asked } = await open(
        viewport,
        "auto",
        async (id) => {
          if (id === "1") await new Promise((r) => setTimeout(r, 900));
          return { json: { indexed: true, ids: id === "1" ? [7] : [8] } };
        }
      );
      await settle(page);
      assert.equal(asked.length, 0, "auto waits until the panel is shown");
      await page.click("#show-panel");
      for (let i = 0; i < 20 && asked.length < 1; i++)
        await page.waitForTimeout(50);
      assert.deepEqual(asked, [{ id: "1", limit: "12" }]);
      await page.click("#next-image");
      await page.locator(".more-like-this-item").first().waitFor();
      await page.waitForTimeout(1200);
      assert.deepEqual(await titles(page), ["Image 8"], "no stale answer");
      await page.click("#hide-panel");
      await page.click("#show-panel");
      await settle(page);
      assert.equal(asked.length, 2, "re-showing the panel does not ask again");
      assert.deepEqual(errors, []);
      await page.close();
    }

    // Not indexed and server error stay inline.
    {
      const { page, errors } = await open(viewport, "auto", () => ({
        json: { indexed: false, ids: [] },
      }));
      await page.click("#show-panel");
      const link = page.getByRole("link", {
        name: "Settings › Processing › Similarity and AI tagging",
      });
      await link.waitFor();
      assert.equal(
        await link.getAttribute("href"),
        "/settings?tab=processing#visual-similarity"
      );
      assert.deepEqual(errors, []);
      await page.close();
    }
    {
      const { page, errors } = await open(viewport, "auto", () => ({
        status: 500,
        body: "boom",
      }));
      await page.click("#show-panel");
      await page.getByText("Could not load similar Images").waitFor();
      assert.deepEqual(errors, []);
      await page.close();
    }
    console.log(
      `${name}: More like this modes, order, staleness and states passed`
    );
  }
} finally {
  await browser.close();
  await server.close();
}
