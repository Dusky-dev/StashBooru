# Metadata and tagging

This guide covers StashBooru's metadata additions and reviewed tagging workflows.
For browsing and processing tools, see the [feature guide](features.md).

## Native entities and relationships

| Entity | Behavior |
| --- | --- |
| Copyright | A series, franchise or source work with its own ID, artwork, aliases, details, favorites, profile Tags and Main/Sub hierarchy. Assign it directly to Images, Videos and Characters. |
| Character | A native Performer with its own profile, Copyright associations, optional base Character and optional linked disambiguation context. |
| Artist | A native Studio; Images and Videos support several Artists. The first Artist is mirrored to the legacy primary Studio where required. Existing Artist parent links remain available. |
| Tag | An ordinary descriptive/rating Tag with native hierarchy links; it does not become a Copyright because the names happen to match. |

Copyright Edit can assign Characters in bulk. Main/Sub selectors edit the native
Copyright relationships, with multiple parents supported and cycles rejected.
Main and Sub detail tabs appear for the corresponding relationships. Sub ordering
belongs to the parent/child relationship. **Hierarchy** is the Copyright
directory's default sort; flat name/sort-name, count and date sorts remain
available. The optional sort name changes alphabetical placement without changing
the displayed name.

Media filters can target one Copyright or include descendants. Counts de-duplicate
media that belongs through more than one branch. Image/Video details present
Copyrights in separate hierarchy branches with their shared path. Current UI uses
native Grid/List controls and Main/Sub navigation; there is no separate taxonomy
tree editor. The retained `structural_role` and `primary_copyright` API fields are
compatibility fields, not active category/grouping controls.

Character variants remain separate searchable Characters, each with its own ID,
aliases, artwork and media. Set the base or select child variants in the Character
editor. The parent and Variants cards link to the related records; variant media
is available through descendant-aware Character searches. Reparenting does not
merge profiles.

The Character **Disambiguation** selector supports Copyright, Artist or Custom.
A linked context follows the target's displayed name and links to its page;
Custom remains text. Two same-name Characters can have different contexts.
An Artist used as disambiguation does not automatically become the Artist of
every media item. Ambiguous name/alias matches require resolution instead of
silently picking the first record.

## Ignored Tags, Characters, Artists and Copyrights

Tick **Ignored** on a Tag, Character, Artist or Copyright (its edit page, or
the bulk edit dialog for Tags, Characters and Artists) for metadata you don't
care about, such as `highres`:

- It is hidden from lists and selectors. Add the **Ignored** filter to a list
  to see ignored records again and untick them.
- Downloads, Image and Video Tagging and bulk tagging never add it to media
  again, and never create it again under the same name or alias. Tagging
  review does not show it.
- Media that already has it keeps it; nothing is removed.

## Direct and calculated associations

In **Settings → Library**, four independent switches control Character, Artist,
Copyright and Tag ancestors. Direct selections remain editable native links.
Ancestors and profile Tags are calculated from the current relationships rather
than copied into the direct-link tables. Direct profile Tags still apply when
that entity's ancestor switch is off; Tag ancestor inclusion has its own switch.

For example, selecting a Character variant can supply its base Character and the
enabled profile Tags. Removing that variant removes only unsupported calculated
memberships. An explicitly selected base, or a Tag still supplied by another
profile, remains. Hierarchy/profile edits affect subsequent reads and supported
hierarchical searches without rewriting every media record.

On Image and Video cards, the Tag and Copyright buttons keep the direct count;
their popovers list the direct entries, then **Implied** ones (parent Tags and
profile Tags, parent Copyrights), read fresh each time a popover opens. Use **Why these are attached** on Image/Video details to inspect where a membership
came from. Calculated parents are never inserted as permanent direct links.
Exact-set/null and some maintenance
filters keep direct-link semantics; see the [full contract](p06-effective-associations.md).

<a id="image-tagging"></a>

## Image and Video Tagging

Choose **Image Tagging…** or **Video Tagging…** from an Image or Video's
operations, or select items in **All**, **Images** or **Videos** and choose the
same action from the operations menu (a mixed selection shows **Image & Video
Tagging…**). The dialog identifies the current native Image or Video and its position
in the selection. A snapshot preserves the review order across list refreshes.

Each item requires a reviewed change plan. Apply continues through the selection;
**Skip item** writes nothing. **Close** ends the review and retains the list
selection, filters and page. A failed save keeps the current item open with its ID
and error. Closing does not undo items already applied. **Tagging setup (new tab)**
opens the existing Processing settings while keeping the review open.

Only local filename metadata loads on opening. Provider lookup, inference and
library suggestions are separate explicit actions. Missing provider/model
resources do not prevent local review.

Image Tagging warns, following the same settings, when the selection holds the
same Character with the name in the other order, or several different
Characters while the selected tags say the Image shows one person. Both are
warnings only; nothing is merged or deleted.

### Image sources

| Source | What it supplies | Requirement |
| --- | --- | --- |
| Local | Parsed filename identities and provenance. | Enable filename metadata and configure its layout. No model required. |
| Booru | Metadata for a matching post MD5, with source/post link and categorized tags where supplied/resolved. | Network access to a supported provider. No model required. |
| PixAI | High-resolution Character, Copyright, general/style predictions using an optimized inference runtime; optional model and isolated runtime installed on demand. |
| Camie | Character, Artist, Copyright, general/meta predictions. | Explicitly installed Camie v2 ONNX model and metadata on the selected worker. |
| EVA02 | Additional tag predictions from the installed EVA02 tagging data. | Compatible model/tag data on the selected worker; independent threshold. |
| Library | Suggestions drawn from visually similar indexed local Images. | Existing visual index and local catalogue metadata. Suggestions need review. |

The displayed merge priority is **Local → Booru → PixAI → Camie → EVA02 → Library**.
**Look up by MD5** asks the sites chosen in **Settings → Processing →
Similarity and tagging → Sites for MD5 lookup**, all at once; the first site in
that list with a match wins. The choices are the Booru browser sources that can
search by MD5 (Danbooru, Gelbooru-family, Moebooru and e621 engines), and they use
the API keys saved in Booru settings (Rule34 needs one). Until you change it, the
list is Danbooru, Gelbooru, Yande.re, Konachan and Safebooru. A match must have
exactly the same MD5. A site that fails does not hide a "no match" from the
others. The returned provider badge/post link identifies the actual source.

When a match has a post link, **Add the post link to this Image's URLs** (or
Video's) is ticked; Apply adds it to the media's URLs, keeping existing links.
The Video batch tagging job adds the link when it auto-applies Booru metadata.
This action looks up metadata for an existing local file; it is not a
remote-post search or downloader.

Predictions retain their source badges even when several sources agree. Earlier
sources retain the displayed value/score for overlapping predictions. Local
filename Character/Artist/Copyright values are authoritative within their populated
identity categories; conflicting inferred identities are suppressed. Scores are
source-specific signals, not interchangeable probabilities of correctness.

Select what to apply, resolve ambiguous identities, then inspect the change plan:
reuse existing records, create missing records, unresolved review items and
suppressed items. Unresolved items block apply. The explicit Artist replacement
option is separate from add-only association changes. Calculated Tags are shown
with origins and remain inherited rather than being written as direct Tags.
Applying metadata preserves the media's native ID and file bytes.

**Generate** on an Image selection has an **Image Tagging** switch, off each
time the dialog opens. Turned on, it queues the one-job tagging below for the
selected Images (one or more) with the saved tagging settings: filename
metadata when it is on, MD5 lookup when sites are chosen, and the installed
models when bulk model tagging is on. The row lists the sources it will use.

### Tagging several Images in one job

Selecting two or more Images (and no Videos) opens a chooser with the exact
count. Choose the sources and the Character, Artist, Copyright and Tag
categories, then **Tag N Images** to queue one cancellable job for those
explicit Image IDs with no per-image review. **Review individually** keeps the
thumbnail-assisted review of each Image, and **Cancel** starts no job.

- **Local filename metadata** is available whenever **Read metadata from
  filenames** is on. It needs no other opt-in, so a selection can be tagged
  from its filenames in one confirmed job. Images whose filename does not match
  the layout are left unchanged.
- A Character name that matches several existing Characters is skipped and
  logged, because a job cannot ask which one you mean; review those Images
  individually.
- **Duplicate Character detection** (tagging setup → **Detect duplicate
  Characters**, on by default) has two modes, each with its own checkbox:
  - **Reversed names:** a two-part Character name matches in either order
    ("Miku Hatsune" finds an existing "Hatsune Miku") when exactly one
    existing Character has the reversed name, and sources that disagree on
    the order count as one Character.
  - **Several Characters on a solo Image:** when the tags say `solo`, with no
    group count such as `2girls` and no tag that lets one person carry
    several Characters (`cosplay`, `solo_focus`, `multiple_views`,
    `multiple_persona` and similar), and the models still suggest two or more
    different Characters, a job skips those model Characters and logs it.
    Names that resolve to the same existing Character count once. A count
    tag such as `1girl` alone is not enough. Characters from the filename or
    an MD5 match are always kept. Automatic tagging after a Booru download
    follows the same rule. This is a heuristic, and an untagged second
    person can still trip it; turn the mode off if it skips real Characters.
- Only **Local filename metadata** starts checked. Every other source is an
  explicit choice for each job.
- **MD5 lookup** asks the sites chosen in **Sites for MD5 lookup** (see
  above) and needs no model opt-in. To spare those sites, a job asks one site
  at a time in their order, stops at the first exact match, spaces requests to
  each site to about one a second, reuses results for repeated hashes and tag
  categories it already resolved, and skips Images that already link to a
  chosen site. A site that rate limits, rejects the saved credentials or
  fails three times in a row is skipped for the rest of the job; Images it
  could not check are counted as not checked, not as not found. Tags the site
  gives no category for are not applied, so a Character or Artist name is
  never written as an ordinary Tag; review such Images individually. The
  counts are written to the log.
  **Add each matched post's link** (on by default) adds the post to the
  Image's URLs.
- **PixAI**, **Camie v2** and **EVA02** stay opt-in: in **Settings →
  Processing → Similarity and tagging → Tagging defaults**, turn on **Allow
  PixAI, Camie and EVA02 to tag several selected Images in one job** and save.
  It is off by default. PixAI also needs **Settings → Experimental → PixAI
  Tagger → Use PixAI in Image tagging**; while that is off, PixAI is not
  offered here or in single-Image tagging.

When no source is available the chooser says so and offers individual review.

A single Image or mixed Image/Video selection always uses normal per-item
review. The selected Image's thumbnail appears at the left of its metadata
review so users can verify which media receives each proposed tag set.

Sources are merged in Image Tagging's order: filename, MD5 match, PixAI, Camie
and EVA02. Filename and MD5-match identities are authoritative over
conflicting inferred identities, and duplicate predictions keep the earlier
source's choice. Models use their configured thresholds (PixAI uses 0.35) and
the per-category limit; only general/rating/Character predictions supported by
EVA02's tagging model are applied. Similar-library suggestions remain
manual-only. The chosen worker(s) must have the selected model(s) installed.
Existing Artist links are not replaced; categories can be disabled before
confirming. Cancelled jobs cannot roll back previously applied Images. Failed
Image IDs and the MD5 lookup counts are recorded in logs.

### Filename layout and MD5 provenance

Configure filename metadata in **Settings → Processing → Similarity and tagging**.
The default layout is:

```text
[%artist%](%copyright%).%character%_%md5%.%ext%
```

For example:

```text
[artist_a](series_one).character_a_0123456789abcdef0123456789abcdef.jpg
```

Supported identity tokens include `%artist%`, `%copyright%` and `%character%`;
`%md5%` and `%ext%` describe the naming layout. Copyright values separated by `+`
can supply several series; literal repeated/trailing plus signs such as `C++`
are preserved. A Character suffix such as `Name (Series)` can disambiguate the
native Character rather than collapsing it into an unrelated same-name record.

Booru lookup can use a filename MD5, the actual file MD5 or retained conversion
source identity. The response labels the hash source. A historical MD5 can find
the original post after conversion; it does not mean the current bytes are still
identical to the remote original. Source pHash also remains lineage evidence.

### Model setup

Camie requires both `camie-tagger-v2.onnx` and
`camie-tagger-v2-metadata.json`. The standard Docker local cache is
`/cache/visual-embeddings/camie/`; the status panel reports the paths actually used.
Remote paths belong to the worker machine. The defaults are Camie threshold
`0.492`, EVA02 threshold `0.35` and a per-category result limit of `50`; change
them deliberately for new analyses. These controls do not tune pHash distance.
Camie weights are not bundled or downloaded silently. See [worker setup](../scripts/remote_worker_server.md).

<a id="video-tagging-and-native-auto-tag"></a>

## Video sources and native Auto Tag

**Advanced filename patterns** are now available inside a Video's **Video Tagging…** dialog. The normal **Filename layout** in Processing continues to supply local Artist/Character/Copyright predictions for both Images and Videos. Choose **Advanced filename patterns…** for legacy-style patterns containing title, date, rating, Character (`{performer}`), Artist (`{studio}`) or Tag (`{tag}`) fields. This opens a library-wide search; review the suggested edits and apply only the current page's selected fields. Changes that would remove existing Characters or Tags require an explicit replacement confirmation. The former standalone Tools button was removed; old `/sceneFilenameParser` bookmarks redirect to Videos. The legacy GraphQL parser remains available for compatibility.

**Video Tagging** loads Local metadata on opening. Booru lookup and frame analysis
are explicit actions, with **Local → Booru → Frames** priority. Frame analysis
samples timestamps and aggregates model results with frame support; it does not
prove that a Character appears throughout a Video. Single and batch review show
the intended native relationships before apply. Batch scope respects the selected
or filtered Videos. The same source-priority and ambiguity rules protect identity
assignments.

Native **Auto Tag** is a separate path/name matching task, without model inference.
In **Settings → Tasks → Advanced mode → Auto Tag (paths and filenames)**, Copyrights can be enabled for
all or selected native Copyrights. **Selective Auto Tag** restricts paths. Copyright
matching applies to Images/Videos; Galleries have no native Copyright relationship.
Existing saved options leave Copyright matching off until enabled. Character
canonical identities, disambiguation and aliases use strict matching; alias
collisions are not resolved by selecting the first candidate.

The separate filename layout in Processing supplies local predictions for
reviewed tagging. Native Auto Tag matches existing names against file/folder
paths; it does not look up a provider.

Videos' **Batch tagging job…** remains the existing advanced job workflow,
separate from per-item **Video Tagging…**. Inspect its own apply options before
starting the batch job.

## Profile artwork and cleanup

**Set image → From gallery…** picks catalogue artwork using the current
Character/Artist/Tag/Copyright context, paged search and previews. The editor
offers crop proportions, rotation, drag panning and pointer-centred zoom before
applying the profile image. This edits profile artwork, not the source media file.
Where no explicit artwork exists, supported entity image routes can use a related
Image as a fallback; setting artwork gives a stable user-selected result.

**Settings → Tasks → Tools** offers:

- **Metadata Health:** read-only findings for duplicate/same-name identities,
  legacy Copyright Tags, Artist-link drift, orphaned links and ambiguous legacy
  Tag migrations. A finding does not itself repair or merge data.
- **Visual Similarity Triage:** EVA02 clusters and preferred-copy suggestions.
  Explicitly selecting targets can add missing Characters, Artists, Copyrights
  and Tags from the preferred Image while preserving existing target metadata.
  These are embedding clusters, not pHash groups or verified duplicate sets;
  connected membership does not establish equality between every pair.

**Settings → Tasks → Merge duplicate Characters** is the separate reviewed,
cancellable merge workflow. It requires identical direct Copyright sets, skips
ambiguous/context-free/variant/conflicting cases, and revalidates before applying.
See [Character cleanup rules](character-dedup.md). It does not turn the diagnostic
tools or similarity suggestions into automatic deletion.
