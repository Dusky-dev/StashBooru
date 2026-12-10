import assert from "node:assert/strict";
import test from "node:test";

import {
  availableBulkTaggingSources,
  bulkSelectedImageIDs,
  bulkTaggingRequest,
  bulkPixaiThreshold,
  defaultBulkTaggingCategories,
  defaultBulkTaggingSources,
  generateTaggingImageIDs,
  initialBulkTaggingSources,
  usableLookupSiteCount,
  taggingActionKind,
} from "../src/components/Tagging/bulkTaggingPolicy.ts";

test("bulk tagging is only offered for two or more selected Images", () => {
  assert.equal(
    bulkSelectedImageIDs([{ kind: "IMAGE", id: "1" }], "IMAGE"),
    undefined
  );
  assert.equal(
    bulkSelectedImageIDs(
      [
        { kind: "IMAGE", id: "1" },
        { kind: "VIDEO", id: "2" },
      ],
      "IMAGE"
    ),
    undefined
  );
  assert.deepEqual(
    bulkSelectedImageIDs(
      [
        { kind: "IMAGE", id: "1" },
        { kind: "IMAGE", id: "1200" },
      ],
      "IMAGE"
    ),
    [1, 1200]
  );
  assert.equal(
    bulkSelectedImageIDs(
      [
        { kind: "IMAGE", id: "123oops" },
        { kind: "IMAGE", id: "2" },
      ],
      "IMAGE"
    ),
    undefined
  );
  assert.equal(
    bulkSelectedImageIDs(
      [
        { kind: "IMAGE", id: "9007199254740992" },
        { kind: "IMAGE", id: "2" },
      ],
      "IMAGE"
    ),
    undefined
  );
});

test("bulk request is scoped to selected IDs and never replaces Artists", () => {
  assert.deepEqual(
    bulkTaggingRequest(
      [9, 10],
      {
        bulkTaggingEnabled: true,
        filenameEnabled: true,
        threshold: 0.492,
        eva02Threshold: 0.35,
        limit: 50,
        pixaiEnabled: true,
      },
      { ...defaultBulkTaggingCategories, applyArtist: false },
      {
        useFilename: true,
        useBooru: true,
        usePixai: true,
        useCamie: false,
        useEva02: true,
      }
    ),
    {
      imageIDs: [9, 10],
      all: false,
      confirmed: true,
      threshold: 0.492,
      eva02Threshold: 0.35,
      pixaiThreshold: bulkPixaiThreshold,
      useFilename: true,
      useBooru: true,
      usePixai: true,
      useCamie: false,
      useEva02: true,
      addPostLinks: true,
      limit: 50,
      applyCharacters: true,
      applyArtist: false,
      applyCopyright: true,
      applyTags: true,
      replaceArtist: false,
    }
  );
});

test("local filename metadata can tag a selection without the model opt-in", () => {
  const config = {
    bulkTaggingEnabled: false,
    filenameEnabled: true,
    threshold: 0.492,
    eva02Threshold: 0.35,
    limit: 50,
  };
  assert.deepEqual(availableBulkTaggingSources(config), {
    useFilename: true,
    useBooru: true,
    usePixai: false,
    useCamie: false,
    useEva02: false,
  });
  // A stale model choice is never sent while the model opt-in is off.
  const request = bulkTaggingRequest(
    [1, 2],
    config,
    defaultBulkTaggingCategories,
    {
      useFilename: true,
      useBooru: false,
      usePixai: true,
      useCamie: true,
      useEva02: true,
    }
  );
  assert.equal(request.useFilename, true);
  assert.equal(request.usePixai, false);
  assert.equal(request.useCamie, false);
  assert.equal(request.useEva02, false);
  assert.deepEqual(
    availableBulkTaggingSources({
      ...config,
      filenameEnabled: false,
      booruLookupSources: [],
    }),
    {
      useFilename: false,
      useBooru: false,
      usePixai: false,
      useCamie: false,
      useEva02: false,
    }
  );
});

test("PixAI is offered only with its Experimental switch on", () => {
  const config = {
    bulkTaggingEnabled: true,
    filenameEnabled: true,
    threshold: 0.492,
    eva02Threshold: 0.35,
    limit: 50,
  };
  assert.equal(availableBulkTaggingSources(config).usePixai, false);
  assert.equal(availableBulkTaggingSources(config).useCamie, true);
  assert.equal(
    availableBulkTaggingSources({ ...config, pixaiEnabled: true }).usePixai,
    true
  );
  const sources = {
    useFilename: false,
    useBooru: false,
    usePixai: true,
    useCamie: false,
    useEva02: false,
  };
  assert.equal(
    bulkTaggingRequest([1], config, defaultBulkTaggingCategories, sources)
      .usePixai,
    false
  );
  assert.equal(
    bulkTaggingRequest(
      [1],
      { ...config, pixaiEnabled: true },
      defaultBulkTaggingCategories,
      sources
    ).usePixai,
    true
  );
});

test("only filename metadata starts checked", () => {
  const config = {
    bulkTaggingEnabled: true,
    filenameEnabled: true,
    booruLookupSources: null,
  };
  assert.deepEqual(initialBulkTaggingSources(config), {
    useFilename: true,
    useBooru: false,
    usePixai: false,
    useCamie: false,
    useEva02: false,
  });
  assert.equal(
    initialBulkTaggingSources({ ...config, filenameEnabled: false })
      .useFilename,
    false
  );
});

test("post links are only requested with MD5 lookup", () => {
  const config = {
    bulkTaggingEnabled: false,
    filenameEnabled: true,
    threshold: 0.5,
    eva02Threshold: 0.35,
    limit: 50,
    booruLookupSources: [],
  };
  const request = bulkTaggingRequest(
    [1, 2],
    config,
    defaultBulkTaggingCategories,
    {
      useFilename: true,
      useBooru: true,
      usePixai: false,
      useCamie: false,
      useEva02: false,
    }
  );
  assert.equal(request.useBooru, false);
  assert.equal(request.addPostLinks, false);
});

test("the tagging action is named after the selected media", () => {
  const image = { kind: "IMAGE", id: "1" };
  const video = { kind: "VIDEO", id: "1" };
  assert.equal(taggingActionKind([image], "IMAGE"), "image");
  assert.equal(taggingActionKind([video], "IMAGE"), "video");
  assert.equal(taggingActionKind([image, video], "IMAGE"), "mixed");
});

test("Generate's tagging switch runs every source the settings turn on", () => {
  const none = { pixai: false, camie: false, eva02: false };
  const all = { pixai: true, camie: true, eva02: true };
  // Filename and MD5 lookup need no opt-in; the default sites count as on.
  assert.deepEqual(
    defaultBulkTaggingSources(
      { bulkTaggingEnabled: false, filenameEnabled: true },
      all,
      2
    ),
    {
      useFilename: true,
      useBooru: true,
      usePixai: false,
      useCamie: false,
      useEva02: false,
    }
  );
  // Models need bulk model tagging and an installed model; PixAI also its
  // Experimental switch.
  assert.deepEqual(
    defaultBulkTaggingSources(
      {
        bulkTaggingEnabled: true,
        filenameEnabled: false,
        booruLookupSources: [],
      },
      { pixai: true, camie: true, eva02: false },
      0
    ),
    {
      useFilename: false,
      useBooru: false,
      usePixai: false,
      useCamie: true,
      useEva02: false,
    }
  );
  assert.deepEqual(
    defaultBulkTaggingSources(
      {
        bulkTaggingEnabled: true,
        filenameEnabled: false,
        booruLookupSources: [],
        pixaiEnabled: true,
      },
      none,
      0
    ),
    {
      useFilename: false,
      useBooru: false,
      usePixai: false,
      useCamie: false,
      useEva02: false,
    }
  );
});

test("Generate tags any explicit Image selection, even one Image", () => {
  assert.deepEqual(generateTaggingImageIDs(["7"]), [7]);
  assert.deepEqual(generateTaggingImageIDs(["1", "1200"]), [1, 1200]);
  assert.equal(generateTaggingImageIDs([]), undefined);
  assert.equal(generateTaggingImageIDs(["0"]), undefined);
  assert.equal(generateTaggingImageIDs(["1", "x"]), undefined);
  assert.equal(generateTaggingImageIDs(["99999999999999999999"]), undefined);
});

test("MD5 lookup needs a chosen site the server can ask", () => {
  const source = (id: string, engine: string, url: string, key = false) => ({
    id,
    name: id,
    engine,
    url,
    credentialsConfigured: key,
  });
  const sources = [
    source("danbooru", "danbooru", "https://danbooru.donmai.us"),
    source("r34", "gelbooru", "https://api.rule34.xxx"),
    source("paheal", "shimmie", "https://rule34.paheal.net"),
  ];
  // null means the default sites; only those listed (enabled) count.
  assert.equal(usableLookupSiteCount(null, sources), 1);
  assert.equal(usableLookupSiteCount(["r34", "paheal"], sources), 0);
  assert.equal(
    usableLookupSiteCount(
      ["r34"],
      [source("r34", "gelbooru", "https://api.rule34.xxx", true)]
    ),
    1
  );
  assert.equal(usableLookupSiteCount(["gone"], sources), 0);
  // No usable site: the Generate switch leaves MD5 lookup off rather than
  // sending a request the server refuses.
  assert.equal(
    defaultBulkTaggingSources(
      { bulkTaggingEnabled: false, filenameEnabled: true },
      { pixai: false, camie: false, eva02: false },
      0
    ).useBooru,
    false
  );
});
