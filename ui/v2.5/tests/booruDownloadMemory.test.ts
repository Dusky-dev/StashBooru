import assert from "node:assert/strict";
import test from "node:test";
import type { BooruPost } from "../src/components/BooruBrowser/browser.ts";
import {
  anyLocalMedia,
  downloadSummary,
  downloadTint,
  localArchiveFiles,
  localLastResortURL,
  localMedia,
  localPictureURL,
  localThumbnailURL,
  motionSources,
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

test("a downloaded file's preview comes from the library", () => {
  const post = asset("1", { mediaKey: "a".repeat(48) });
  const local = localMedia(post, { id: "1", downloads: [saved("1")] });
  assert.deepEqual(local, { kind: "image", id: "7" });
  assert.equal(localThumbnailURL(local), "image/7/thumbnail?placeholder=false");
  assert.equal(localPictureURL(local, "png"), "image/7/image");
  assert.equal(
    localLastResortURL(local),
    "image/7/thumbnail?uploadPreview=jpeg"
  );
  // A clip kept as an Image is no picture; its thumbnail is.
  assert.equal(localPictureURL(local, "mp4"), localThumbnailURL(local));
  const video = localMedia(post, {
    id: "1",
    downloads: [saved("1", { kind: "scene" })],
  });
  assert.equal(
    localPictureURL(video, "mp4"),
    "scene/7/screenshot?placeholder=false"
  );
});

test("files that left the library keep the site's preview", () => {
  const library = {
    id: "1",
    downloads: [saved("1", { status: "removed" }), saved("1b")],
  };
  assert.equal(localMedia(asset("1"), library), undefined);
  assert.deepEqual(anyLocalMedia(library), { kind: "image", id: "7" });
  assert.equal(localMedia(asset("1"), undefined), undefined);
});

test("an MD5 match previews only the post's own file", () => {
  const library = { id: "1", matches: [{ kind: "scene" as const, id: "9" }] };
  assert.deepEqual(localMedia(asset("1"), library), { kind: "scene", id: "9" });
  assert.equal(localMedia(asset("1b"), library), undefined);
});

test("animations play from the library first, then the site", () => {
  const post = asset("1", { format: "mp4", mediaKey: "a".repeat(48) });
  const sources = motionSources(post, "remote", { kind: "scene", id: "9" });
  assert.deepEqual(sources[0], { url: "scene/9/stream", video: true });
  assert.deepEqual(sources[1], { url: "remote", video: true });
  // Too large for the site's preview, but the library has it.
  assert.equal(
    motionSources(post, undefined, { kind: "scene", id: "9" }).length,
    1
  );
  assert.deepEqual(
    motionSources(asset("1", { format: "gif" }), undefined, {
      kind: "image",
      id: "7",
    }),
    [
      { url: "image/7/image", video: false },
      { url: "image/7/image", video: true },
    ]
  );
  assert.deepEqual(
    motionSources(asset("1", { format: "png" }), undefined, {
      kind: "image",
      id: "7",
    }),
    []
  );
});

test("files saved from an archive are found without its list", () => {
  const assets = [asset("a1", { format: "zip" }), asset("1")];
  const page = saved("member", { filename: "01.png" });
  assert.deepEqual(
    localArchiveFiles(assets, [
      saved("1"),
      page,
      saved("gone", { status: "removed" }),
    ]),
    [page]
  );
  assert.deepEqual(localArchiveFiles(assets, undefined), []);
});

test("a post is greyed out when all or some of it was downloaded", () => {
  const post = [asset("1"), asset("1b")];
  assert.equal(downloadTint(post, undefined), undefined);
  assert.equal(downloadTint(post, { id: "1" }), undefined);
  assert.equal(
    downloadTint(post, { id: "1", downloads: [saved("1")] }),
    "partial"
  );
  assert.equal(
    downloadTint(post, { id: "1", downloads: [saved("1"), saved("1b")] }),
    "complete"
  );
  const match = [{ kind: "image" as const, id: "7" }];
  assert.equal(downloadTint(post, { id: "1", matches: match }), "partial");
  assert.equal(
    downloadTint([asset("1")], { id: "1", matches: match }),
    "complete"
  );
  assert.equal(
    downloadTint(post, { id: "1", downloadedAt: "2026-12-24T00:00:00Z" }),
    "complete"
  );
});
