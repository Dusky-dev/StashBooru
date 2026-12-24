import assert from "node:assert/strict";
import test from "node:test";
import type { BooruPost } from "../src/components/BooruBrowser/browser.ts";
import {
  downloadSummary,
  savedArchiveFile,
  savedAsset,
  type SavedDownload,
} from "../src/components/BooruBrowser/downloadMemory.ts";

const asset = (id: string, extra: Partial<BooruPost> = {}): BooruPost => ({
  id,
  sourceID: "pawchive",
  postURL: "https://pawchive.pw/patreon/user/1/post/2",
  downloadAvailable: true,
  format: "png",
  tags: [],
  ...extra,
});
const saved = (
  id: string,
  extra: Partial<SavedDownload> = {}
): SavedDownload => ({
  id,
  kind: "image",
  libraryID: "7",
  status: "library",
  ...extra,
});

test("a post with one file is downloaded or not", () => {
  assert.equal(downloadSummary([asset("1")], []), undefined);
  assert.equal(downloadSummary([asset("1")], undefined), undefined);
  const summary = downloadSummary([asset("1")], [saved("1")]);
  assert.equal(summary?.complete, true);
  assert.equal(summary?.library?.libraryID, "7");
});

test("a post with several files says how many are saved", () => {
  const post = asset("a1", {
    attachments: [asset("a2", { previousIDs: ["a2-old"] }), asset("a3")],
  });
  const partial = downloadSummary(
    [post, ...(post.attachments ?? [])],
    [saved("a2-old"), saved("a1")]
  );
  assert.deepEqual(
    [partial?.saved, partial?.total, partial?.complete],
    [2, 3, false]
  );
  assert.equal(
    savedAsset(post.attachments![0], [saved("a2-old")])?.id,
    "a2-old"
  );
  // A file the post no longer lists does not make it complete.
  assert.equal(
    downloadSummary(
      [post, ...(post.attachments ?? [])],
      [saved("a1"), saved("a2"), saved("gone")]
    )?.complete,
    false
  );
  assert.equal(
    downloadSummary(
      [post, ...(post.attachments ?? [])],
      [saved("a1"), saved("a2"), saved("a3")]
    )?.complete,
    true
  );
});

test("a post with a linked folder is never shown as complete", () => {
  for (const extra of [{ format: "folder" }, { downloadAvailable: false }]) {
    const summary = downloadSummary(
      [asset("a1"), asset("a2", extra)],
      [saved("a1")]
    );
    assert.deepEqual(
      [summary?.saved, summary?.total, summary?.complete],
      [1, undefined, false]
    );
  }
});

test("archive files are recognised by name and size", () => {
  const post = asset("a1", { format: "zip" });
  const member = saved("abc", { filename: "01.png", bytes: 10 });
  assert.equal(
    savedArchiveFile({ name: "set/01.png", bytes: 10 }, [member]),
    member
  );
  assert.equal(
    savedArchiveFile({ name: "set/01.png", bytes: 11 }, [member]),
    undefined
  );
  const summary = downloadSummary(
    [post, ...(post.attachments ?? [])],
    [member]
  );
  assert.deepEqual(
    [summary?.saved, summary?.total, summary?.complete],
    [1, undefined, false]
  );
});

test("a copy still in the library is preferred to a deleted one", () => {
  const found = savedAsset(asset("a2", { previousIDs: ["old"] }), [
    saved("a2", { status: "removed" }),
    saved("old", { libraryID: "9" }),
  ]);
  assert.equal(found?.libraryID, "9");
});
