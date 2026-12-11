import assert from "node:assert/strict";
import test from "node:test";
import {
  foldedTabHash,
  legacySimilarityReviewDestination,
  resolveSettingsTab,
  settingsSearch,
  settingsTabs,
} from "../src/components/Settings/settingsNavigation.ts";

test("old processing and inheritance bookmarks follow their moved sections", () => {
  assert.equal(
    resolveSettingsTab("?tab=system", "#media-converter"),
    "processing"
  );
  assert.equal(resolveSettingsTab("", "#visual-similarity"), "processing");
  assert.equal(
    resolveSettingsTab("?tab=system", "#association-inheritance-settings"),
    "library"
  );
});

test("Trash options moved from System to Tasks", () => {
  assert.equal(resolveSettingsTab("?tab=system", "#trash"), "tasks");
  assert.equal(resolveSettingsTab("", "#trash"), "tasks");
  assert.equal(resolveSettingsTab("?tab=tasks", "#trash"), "tasks");
  assert.equal(resolveSettingsTab("?tab=system", "#cache-sizes"), "system");
});

test("Upscaling moved from Processing (and System before it) to Experimental", () => {
  assert.equal(
    resolveSettingsTab("?tab=processing", "#media-upscaling"),
    "experimental"
  );
  assert.equal(
    resolveSettingsTab("?tab=system", "#media-upscaling"),
    "experimental"
  );
  assert.equal(resolveSettingsTab("", "#media-upscaling"), "experimental");
  assert.equal(
    resolveSettingsTab("?tab=processing", "#processing-group-upscaling"),
    "experimental"
  );
  assert.equal(
    resolveSettingsTab("?tab=processing", "#processing-group-conversion"),
    "processing"
  );
  // An explicit tab the section never lived on keeps its destination.
  assert.equal(resolveSettingsTab("?tab=about", "#media-upscaling"), "about");
});

test("P12/P13 bookmarks move from Tasks to Experimental", () => {
  assert.equal(
    resolveSettingsTab("?tab=tasks", "#image-storage-estimate-task"),
    "experimental"
  );
  assert.equal(
    resolveSettingsTab("?tab=tasks", "#image-storage-shadow-title"),
    "experimental"
  );
  assert.equal(
    resolveSettingsTab("", "#image-storage-recovery-task"),
    "experimental"
  );
  assert.equal(
    resolveSettingsTab("?tab=experimental", "#experimental-storage-candidates"),
    "experimental"
  );
  assert.equal(resolveSettingsTab("?tab=tasks", "#job-queue"), "tasks");
  assert.equal(resolveSettingsTab("?tab=tasks", "#media-backup-task"), "tasks");
});

test("animation inspection stays with Tasks and legacy overlap bookmarks redirect", () => {
  assert.equal(
    resolveSettingsTab("?tab=tasks", "#animation-inspection-task"),
    "tasks"
  );
  assert.equal(
    resolveSettingsTab("?tab=tasks", "#video-overlap-task"),
    "experimental"
  );
  assert.equal(
    resolveSettingsTab("?tab=tasks", "#tasks-media"),
    "experimental"
  );
  assert.equal(
    resolveSettingsTab("?tab=experimental", "#experimental-video-overlap"),
    "experimental"
  );
});

test("ordinary settings routes and explicit tabs keep their destination", () => {
  assert.equal(resolveSettingsTab("?tab=system", "#transcoding"), "system");
  assert.equal(resolveSettingsTab("?tab=tasks", "#media-converter"), "tasks");
  assert.equal(resolveSettingsTab("?tab=processing", ""), "processing");
  assert.equal(resolveSettingsTab("?tab=experimental", ""), "experimental");
  assert.equal(resolveSettingsTab("?tab=invalid", ""), "tasks");
});

test("normalizing a settings URL preserves unrelated query parameters", () => {
  const params = new URLSearchParams(
    settingsSearch("?tab=system&return=images%2F42&hint=a&hint=b", "processing")
  );
  assert.equal(params.get("tab"), "processing");
  assert.equal(params.get("return"), "images/42");
  assert.deepEqual(params.getAll("hint"), ["a", "b"]);
});

test("Experimental is the last Settings section without changing its URLs", () => {
  assert.equal(settingsTabs[0], "tasks");
  assert.equal(settingsTabs[settingsTabs.length - 1], "experimental");
  assert.equal(new Set(settingsTabs).size, settingsTabs.length);
  assert.equal(resolveSettingsTab("?tab=experimental", ""), "experimental");
});

test("old Tools visual similarity bookmarks open consolidated image review", () => {
  assert.equal(
    legacySimilarityReviewDestination("?tab=tools", "#tools-similarity"),
    "/image-duplicates?method=embedding"
  );
  assert.equal(
    legacySimilarityReviewDestination(
      "?tab=tools&return=images%2F42",
      "#tools-similarity"
    ),
    "/image-duplicates?return=images%2F42&method=embedding"
  );
  assert.equal(
    legacySimilarityReviewDestination("?tab=tools", "#tools-health"),
    undefined
  );
  assert.equal(
    legacySimilarityReviewDestination("?tab=experimental", "#tools-similarity"),
    undefined
  );
});

test("old Tools, Logs, Changelog and Security links open their new sections", () => {
  for (const tab of ["tools", "logs", "changelog", "security"]) {
    assert.ok(!(settingsTabs as readonly string[]).includes(tab));
  }
  assert.equal(resolveSettingsTab("?tab=tools", ""), "tasks");
  assert.equal(foldedTabHash("?tab=tools", ""), "#tasks-tools");
  assert.equal(
    foldedTabHash("?tab=tools", "#tools-developer"),
    "#tools-developer"
  );
  assert.equal(resolveSettingsTab("?tab=logs", ""), "about");
  assert.equal(foldedTabHash("?tab=logs", ""), "#about-logs");
  assert.equal(resolveSettingsTab("?tab=changelog", ""), "about");
  assert.equal(foldedTabHash("?tab=changelog", ""), "#about-changelog");
  assert.equal(resolveSettingsTab("?tab=security", ""), "system");
  assert.equal(foldedTabHash("?tab=security", ""), "#system-group-security");
  assert.equal(foldedTabHash("?tab=security", "#apikey"), "#apikey");
  assert.equal(foldedTabHash("?tab=about", ""), "");
});
