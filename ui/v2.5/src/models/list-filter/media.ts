import { BooleanCriterionOption } from "./criteria/criterion";
import { ImageListFilterOptions } from "./images";
import { DurationCriterionOption } from "./scenes";
import { MediaKindCriterionOption } from "./criteria/media-types";
import { ListFilterOptions } from "./filter-options";
import { DisplayMode } from "./types";

export const CollapseStacksOption = new BooleanCriterionOption(
  "visual_stacks",
  "collapse_stacks"
);

const shared = new Set([
  "title",
  "details",
  "path",
  "rating100",
  "date",
  "created_at",
  "updated_at",
  "organized",
  "performer_favorite",
  "tags",
  "performers",
  "studios",
  "copyrights",
  "code",
  "url",
  "checksum",
  "o_counter",
  "resolution",
  "orientation",
  "file_count",
  "tag_count",
  "performer_count",
  "performer_age",
  "performer_tags",
  "galleries",
]);

// Sorts that mean the same thing for Images and Videos. The server ranks
// resolution by the shorter side of the primary file.
const sortByOptions = [
  "date",
  "title",
  "rating",
  "path",
  "file_mod_time",
  "resolution",
  "file_count",
  "tag_count",
  "performer_count",
  "random",
]
  .map(ListFilterOptions.createSortBy)
  .concat([
    { messageID: "files_size", value: "filesize" },
    { messageID: "o_count", value: "o_counter", sfwMessageID: "o_count_sfw" },
  ]);

export const MediaListFilterOptions = new ListFilterOptions(
  "date",
  sortByOptions,
  [DisplayMode.Grid, DisplayMode.Wall],
  [
    MediaKindCriterionOption,
    ...ImageListFilterOptions.criterionOptions.filter((c) =>
      shared.has(c.type)
    ),
    DurationCriterionOption,
    CollapseStacksOption,
  ]
);
