import assert from "node:assert/strict";
import test from "node:test";

import { arrangeDetails } from "../src/components/Images/ImageDetails/detailsOrder.ts";

const defaults = ["tags", "galleries", "description", "file_info"];

test("nothing moved keeps the default order", () => {
  assert.deepEqual(arrangeDetails(undefined, defaults), defaults);
  assert.deepEqual(arrangeDetails([], defaults), defaults);
});

test("the stored order wins", () => {
  assert.deepEqual(
    arrangeDetails(["file_info", "description", "galleries", "tags"], defaults),
    ["file_info", "description", "galleries", "tags"]
  );
});

test("an unplaced part follows the part it follows by default", () => {
  assert.deepEqual(arrangeDetails(["description", "tags"], defaults), [
    "description",
    "file_info",
    "tags",
    "galleries",
  ]);
  assert.deepEqual(arrangeDetails(["file_info"], defaults), [
    "tags",
    "galleries",
    "description",
    "file_info",
  ]);
});

test("parts from an older version stay placed, duplicates collapse", () => {
  assert.deepEqual(
    arrangeDetails(["gone", "galleries", "galleries", "tags"], defaults),
    ["gone", "galleries", "description", "file_info", "tags"]
  );
});
