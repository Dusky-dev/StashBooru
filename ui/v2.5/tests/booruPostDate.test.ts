import assert from "node:assert/strict";
import { test } from "node:test";
import { postDateLabel } from "../src/components/BooruBrowser/presentation.ts";

test("Post dates show the upload time, a bare day, or an Updated time", () => {
  const posted = postDateLabel({ postedAt: "2024-01-05T12:34:56Z" }, "en-US");
  assert.ok(posted);
  assert.equal(posted.dateTime, "2024-01-05T12:34:56Z");
  assert.match(posted.text, /^Jan 5, 2024/);
  assert.match(posted.title, /^Posted /);

  // A day without a time keeps its calendar day in every time zone.
  const day = postDateLabel({ postedAt: "2024-01-05" }, "en-US");
  assert.equal(day?.text, "Jan 5, 2024");

  const updated = postDateLabel({ updatedAt: "2024-01-05T12:34:56Z" }, "en-US");
  assert.match(updated?.text ?? "", /^Updated Jan 5, 2024/);
  assert.match(updated?.title ?? "", /does not give the upload time/);

  assert.equal(postDateLabel({}), undefined);
  assert.equal(postDateLabel({ postedAt: "not a date" }), undefined);
  assert.ok(postDateLabel({ postedAt: "2024-01-05T12:34:56Z" }, "xx-invalid!"));
});
