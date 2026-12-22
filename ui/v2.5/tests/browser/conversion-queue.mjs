import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { createServer } from "vite";

// The Media converter and upscaling dialogs show their part of the live job
// queue inline instead of linking to Settings > Tasks.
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
const job = (id, description, status, progress = null) => ({
  __typename: "Job",
  id,
  status,
  description,
  addTime: `2026-12-22T12:00:${id.padStart(2, "0")}Z`,
  startTime:
    status === "RUNNING" ? new Date(Date.now() - 60000).toISOString() : null,
  endTime: null,
  subTasks: status === "RUNNING" ? ["Converting image #3"] : [],
  progress,
  error: status === "FAILED" ? `Failure ${id}` : null,
});
try {
  for (const [name, viewport] of [
    ["desktop", { width: 1440, height: 1000 }],
    ["mobile", { width: 390, height: 844 }],
  ]) {
    const page = await browser.newPage({ viewport });
    const errors = [];
    // Stop goes through the app's own GraphQL client, not the fixture's.
    const stopped = [];
    await page.route("**/graphql", async (route) => {
      const body = route.request().postDataJSON();
      if (body?.operationName === "StopJob") {
        stopped.push(String(body.variables.job_id));
        await route.fulfill({ json: { data: { stopJob: true } } });
      } else await route.fulfill({ json: { data: {} } });
    });
    page.on("pageerror", (error) => errors.push(error.message));
    await page.addInitScript(
      (jobs) => {
        window.initialQueue = jobs;
      },
      [
        job("7", "Media converter: start", "RUNNING", 0.4),
        // A retained failure from before a server restart reuses ID 7.
        {
          ...job("7", "Media converter: start", "FAILED"),
          addTime: "2026-12-21T09:00:00Z",
        },
        job("8", "Media converter: restore-targets", "READY"),
        job("9", "Scanning...", "RUNNING", 0.1),
        job("10", "Upscale images (create copies)", "READY"),
      ]
    );
    await page.goto(`${baseURL}/tests/browser/fixtures/conversion-queue.html`);
    const conversions = page.getByRole("region", { name: "Conversion queue" });
    const upscaling = page.getByRole("region", { name: "Upscaling queue" });
    await conversions
      .getByText("Convert media", { exact: true })
      .first()
      .waitFor();
    console.log(`${name}: conversion queue`);
    await conversions
      .getByRole("heading", { name: "Conversion queue (1 running, 1 queued)" })
      .waitFor();
    await conversions
      .getByText("Revert to originals", { exact: true })
      .waitFor();
    assert.equal(
      await conversions.getByText("Scanning...").count(),
      0,
      "Other jobs stay out of the conversion queue"
    );
    assert.equal(
      await conversions.getByText("Upscale images (create copies)").count(),
      0
    );
    await conversions.getByText("40%", { exact: true }).waitFor();
    await conversions.getByText("Converting image #3").waitFor();
    // The job this dialog started is marked.
    await conversions
      .locator('li.job-highlighted[data-job-key^="7@"]')
      .getByText("started here")
      .waitFor();
    assert.equal(
      await conversions.locator("li.job-highlighted").count(),
      1,
      "Only the newest job with the dialog's ID is marked"
    );
    await upscaling
      .getByText("Upscale images (create copies)", { exact: true })
      .waitFor();
    assert.equal(await upscaling.getByText("Convert media").count(), 0);
    if (shots)
      await page.screenshot({
        path: path.join(shots, `conversion-queue-${name}.png`),
        fullPage: true,
      });

    // Stop a queued conversion from inside the queue.
    await conversions
      .getByRole("button", { name: "Stop Revert to originals" })
      .click();
    await conversions
      .getByText("Stop requested; waiting for a job update.")
      .waitFor();
    assert.deepEqual(stopped, ["8"]);

    // A failed conversion stays until dismissed; dismissing all only clears
    // this queue's failures.
    await page.evaluate(
      ({ failed, other }) => {
        window.queueFixture.emitJob(failed, "UPDATE");
        window.queueFixture.emitJob(other, "UPDATE");
      },
      {
        failed: job("8", "Media converter: restore-targets", "FAILED"),
        other: job("10", "Upscale images (create copies)", "FAILED"),
      }
    );
    await conversions.getByText("Failure 8").waitFor();
    await conversions
      .getByRole("button", { name: "Dismiss all failures" })
      .click();
    await conversions.getByText("Failure 8").waitFor({ state: "detached" });
    await upscaling.getByText("Failure 10").waitFor();

    // Empty queue: one quiet line, no table.
    await page.evaluate(
      ({ a, b }) => {
        window.queueFixture.emitJob(a, "REMOVE");
        window.queueFixture.emitJob(b, "REMOVE");
      },
      {
        a: job("7", "Media converter: start", "FINISHED"),
        b: job("8", "Media converter: restore-targets", "FAILED"),
      }
    );
    await conversions
      .getByText("No conversions are queued or running.")
      .waitFor({ timeout: 15000 });
    assert.equal(await conversions.locator(".job-table").count(), 0);

    // The section can be collapsed.
    await conversions.getByRole("button", { name: "Hide" }).click();
    assert.equal(
      await conversions
        .getByText("No conversions are queued or running.")
        .count(),
      0
    );
    assert.deepEqual(errors, []);
    await page.close();
  }
  // A queue that can't be read must not claim that nothing is queued.
  const page = await browser.newPage();
  await page.addInitScript(() => {
    window.initialQueue = [];
    window.failQueue = true;
  });
  await page.goto(`${baseURL}/tests/browser/fixtures/conversion-queue.html`);
  const conversions = page.getByRole("region", { name: "Conversion queue" });
  await conversions.getByText(/Job updates are unavailable/).waitFor();
  await conversions.getByRole("button", { name: "Refresh jobs" }).waitFor();
  assert.equal(
    await conversions
      .getByText("No conversions are queued or running.")
      .count(),
    0
  );
  await page.close();
  console.log("conversion queue: ok");
} finally {
  await browser.close();
  await server.close();
}
