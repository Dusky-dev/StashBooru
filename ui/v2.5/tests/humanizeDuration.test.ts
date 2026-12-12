import assert from "node:assert/strict";
import test from "node:test";

import { humanizeDuration } from "../src/utils/duration.ts";

test("humanizeDuration picks the largest sensible unit", () => {
  assert.equal(humanizeDuration(0, "en-US"), "1 second");
  assert.equal(humanizeDuration(30_000, "en-US"), "30 seconds");
  assert.equal(humanizeDuration(50_000, "en-US"), "1 minute");
  assert.equal(humanizeDuration(5 * 60_000, "en-US"), "5 minutes");
  assert.equal(humanizeDuration(50 * 60_000, "en-US"), "1 hour");
  assert.equal(humanizeDuration(3 * 3600_000, "en-US"), "3 hours");
  assert.equal(humanizeDuration(30 * 3600_000, "en-US"), "1 day");
});

test("humanizeDuration is localized", () => {
  assert.equal(humanizeDuration(5 * 60_000, "de-DE"), "5 Minuten");
});
