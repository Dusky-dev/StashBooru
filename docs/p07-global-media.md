# P07 native global media

The top-level All navigation entry opens `/media`. Images and Videos keep their
existing `/images` and `/scenes` pages beside it in the navbar. All has no second
media-type tab row. Legacy `/media/images` and `/media/videos` links redirect to
the native pages and retain their query parameters and history state.

All is included in the backend's default navigation. A customized menu can enable it in
Settings → Interface → Menu items.

## Query and identity

`findMedia(media_filter, filter)` returns a total, Image/Video counts and an
ordered page of `MediaItem` records. Each item has one native Image or Scene and
a typed key such as `image:123` or `scene:123`. Selection retains that key until
an action dispatches the native numeric ID to the appropriate API.

Both native filters select matching IDs in the same read transaction. One SQL
`UNION ALL` applies a shared sort and page boundary. Hydration reads only the
selected native records. The count query projects only identities; path/file
lookups run only when required by the requested sort.

Supported sorts are date, title, rating, path, file size, file modification
time, resolution (shorter side of the primary file), file/tag/Character counts,
O count, seeded random (`random_<seed>`, stable across pages), and created and
updated timestamps. The page defaults to date descending; an API request without a sort
uses created ascending, consistent with native `FindFilterType` defaults. All
sorts end with kind ascending (`IMAGE` before `VIDEO`) then numeric ID ascending.
Missing values sort last in both directions; empty titles/dates are missing.
Titles and paths use native natural, case-insensitive collation. File size/path
refer to the native primary file; records without one have missing values.

Page sizes range from 1 to 500 (API default 25). Unbounded pages and unsupported
sort names are rejected. Counts describe all matches, including past-end pages.
Each catalogue entry remains one row, including animated Images. These typed
identities remain suitable for future P08 stack members.

## Filters and view state

Text search, title, details, path, rating, dates/timestamps, organized status,
favorite Characters, Tags, Characters, Artists, Copyrights, code, URL, MD5
checksum, O count, resolution, orientation, file/tag/Character counts, Character
age, Character Tags and Galleries use their existing native predicates. Hierarchy depth and P06 inheritance retain native semantics.
The **Media type** sidebar filter and the full Filter dialog can select Images,
Videos, or both via the native `media_types` GraphQL field. The All filter editor
persists these criteria in the URL alongside shared metadata filters. Removing
one selected type keeps the other type selected.
Any duration criterion, including
`IS_NULL`, excludes Images; the page shows that rule while the criterion is active.
The filter dialog uses the user-facing names Video, Character and Artist instead
of upstream Scene, Performer and Studio for related count and metadata criteria.

Shared criteria, sort, page size, Grid/Wall mode and zoom are preserved in the
URL/native filter state. Saved All filters store shared criteria. Selection carries
across pages. Eight in-memory history snapshots retain selection and scroll for
back navigation during the browser session; reloading clears those snapshots.
Shift-selection is local to the visible page. If its previous anchor is no
longer visible after paging or filtering, the range begins at the first visible
item and includes the clicked item. Existing selections on other pages remain.
A stale clicked item that is no longer in the results adds nothing.

The page renders at most 500 native cards/wall items at once. Image previews and
Video queues follow native behavior using the current page's respective kinds.
Animation badges are native shared components; they do not classify a preview
video as a separate Scene.

## Selection actions

| Action | Supported selection |
| --- | --- |
| Edit metadata | Images and Videos: title, details, date, rating, organized status, primary Artist, Character links and Tags. |
| Convert | Images and Videos, dispatched as native `image`/`scene` targets. |
| Upscale | Images; selected Videos are excluded, counted in the action explanation and shown inside the dialog. Disabled if no Images are selected. |

Mixed edits use two native transactions with the existing hooks and validation.
Apply becomes available when you choose a change. Replacing Tags or Characters
with an empty list shows that it will clear those associations. If Stash
confirms only some items, the editor retains the submitted fields and retries
only the unconfirmed items. Closing after partial success refreshes the list
and keeps those items selected; confirmed Images and Videos are deselected.

## Verification

Fresh SQLite integration tests check alternating dates across page boundaries,
both directions, ties/nulls, natural text/path sorting, file-size sorting,
type counts, shared filters, inherited profile Tags/hierarchies, favorites,
duration semantics, typed GraphQL payloads, native bulk writers and query bounds.
UI tests check equal-ID selection, deduplication, conversion target identity,
native mutation dispatch, empty selections and partial failures.

The full backend/UI checks and production builds passed. A running isolated
application also passed the actual UI query/fragments, filtered counts, native
metadata writes and new/existing list-route HTTP smoke checks.

P07 was merged in [PR #119](https://github.com/Dusky-dev/StashBooru/pull/119);
its Build and Go lint workflows passed. Navigation corrections were merged in
[PR #120](https://github.com/Dusky-dev/StashBooru/pull/120).
The native All list rework was merged in
[PR #121](https://github.com/Dusky-dev/StashBooru/pull/121).
Character edit cleanup and restored Video previews were merged in
[PR #122](https://github.com/Dusky-dev/StashBooru/pull/122).

The All list now follows the native Images/Videos structure: saved filter sidebar,
toolbar and operations menu, cached pagination, loaded list body and native
cards. Lightbox synchronization mounts inside the loaded body. Previously it
mounted while a query was loading, and fresh empty arrays caused React's update
depth limit to fail. Wall uses the native Video styling and preview source
selection, safe dimensions, bounded row height and native Video queue links.

The optional mounted-browser regression suite covers delayed, empty, Video-only
and failed queries, mixed Grid selection, Wall navigation/back and absence of
duplicate type tabs. Run it against an isolated instance containing Images and
Videos with Playwright available:

```sh
STASH_BROWSER_URL=http://127.0.0.1:9999 node ui/v2.5/tests/browser/all-media.mjs
```

`PLAYWRIGHT_MODULE` can specify an absolute Playwright module path and
`CHROMIUM_EXECUTABLE` a browser executable. This suite injects delayed/error
responses only inside its own browser; it does not modify library records.
Unit regressions also cover missing/failed preview sources and invalid dimensions.

### Cross-page selection acceptance (E07/E12, 2026-10-23)

The shared selector previously passed a missing anchor's `-1` index to
`Array.slice`. Selecting one item on page 1, then Shift-clicking the second item
on page 2, skipped page 2's first item. The selector now falls back to the start
of the visible page, as it already did when no anchor existed. Ordinary ranges,
reverse selection, deduplication and typed IDs retain their existing behavior.
Five unit cases cover the range boundaries and missing/typed identities.

The Video preview wrapper also inherited the generic full-card `.preview-button`
size. Its invisible hit area sat above the selection checkbox, preventing a
Video from starting selection. Scope the built-in Video wrapper to its compact
button at the bottom right, clear of the Artist link. Pass pointer events through
the wrapper and keep the icon visible inside the existing hover/focus affordance.
Image preview styling is unchanged.

Run the read-only mounted regression against an isolated, scanned fixture with
four PNG Images (`image-0` through `image-3`) and two short MP4 Videos (`video-0`
and `video-1`), so Images sort first by title. At least one Image and Video must
share a numeric ID, as they naturally do in a fresh database. The suite does not
seed or change media records; it changes only browser filters/selections.

```sh
STASH_BROWSER_URL=http://127.0.0.1:9999 \
STASH_BROWSER_SCREENSHOTS=/absolute/path/to/output \
node ui/v2.5/tests/browser/selection-ranges.mjs
```

It uses the same Playwright/Chromium environment overrides as the suite above.
At desktop 1440 × 1000 and mobile 390 × 844 it checks All and native Images:
selection across page boundaries, both visible range endpoints, retained
selections when returning to page 1, URL retention and transient-selection reset
on reload, and Image viewer Back/Escape/reopening. It also checks equal numeric
Image/Video IDs independently and card clicks selecting rather than opening a
viewer once selection is active. Starting selection with a Video is checked in
both All and native Videos; the compact preview still opens the native player and
Escape removes it. Mobile keyboard checks use Chromium's keyboard input with a
narrow viewport, not a physical touch device. Unit cases run in the ordinary UI CI
gate; this optional suite requires the isolated seeded server.

Local real-server acceptance used four generated geometric PNGs and two short
H.264 Videos. A separate one-off native bulk-edit check seeded two Artists, one
Character, one Copyright and one general Tag on both `image:1` and `scene:1`.
Cancelling a title draft preserved the two selections and all metadata. Applying
a title dispatched both native writers; a fresh GraphQL read after reload
retained both ordered Artist IDs and every Character/Copyright/Tag ID on both
items. This establishes the tested title-only preservation case; relationship
replacement/removal, hierarchy/inheritance editing and production data still need
separate acceptance. No relationship/backend behavior changed in this pass.


### Gallery and Collection list context (E12, 2026-10-24)

Switching a Gallery between **Images** and **Add** previously dropped its list
query, replacing the chosen sort, direction, page size and page with defaults.
Both tabs use native Image filters; changing between their membership scopes now
preserves those URL options. Their native include/exclude Gallery constraints
still determine which Images are candidates or members.

The shared details-page redirect that resolves a default media tab now preserves
the current location's query, hash and state while changing its pathname. For
example, `/groups/1?sortby=group_scene_number&sortdir=desc&perPage=1&p=2` resolves
to `/groups/1/scenes` with the same options. The previous redirect could drop
search terms and restore a different page/order. Explicit switches between
different media tabs retain their existing filter-reset behavior.

The optional real-server suite requires an explicitly identified isolated
Gallery and Collection. Seed at least two Gallery member Images, two outside
Images, two Collection member Videos with distinct scene numbers, and one
outside Video. The member Videos can use short synthetic H.264 files; a metadata-
only outside Video is enough to check exclusion. Other direct Artist, Character,
Copyright and Tag relationships make preservation checks more useful.

```sh
STASH_BROWSER_URL=http://127.0.0.1:9999 \
STASH_BROWSER_GALLERY_ID=1 \
STASH_BROWSER_COLLECTION_ID=1 \
STASH_BROWSER_SCREENSHOTS=/absolute/path/to/output \
node ui/v2.5/tests/browser/library-membership.mjs
```

Use the Playwright/browser environment options documented above. The suite checks
desktop/mobile Gallery tab scope and query retention, native Image viewer →
detail → Back, Collection order/page and Video → Back, refresh, an empty search
through default-tab resolution, and the existing reset on an explicit Character
tab switch. It adds one previously outside Image through the native Gallery
button, verifies that it leaves Add candidates, removes it through the member
toolbar and compares its native ID/title/relationships with the original read.
Other Gallery members must remain unchanged. The temporary membership is also
removed in `finally` if a check fails.

Gallery Add uses the same native Gallery image-view configuration as Images,
including its inline list layout and view preferences. It no longer mounts the
general Images sidebar over Gallery details. Successful Add/Remove membership
actions clear their completed selection; rejected actions retain it for retry.
Other Image operations and ordinary cross-page selection retain their behavior.
The list operation contract offers an optional selection-clear callback, which
these two Gallery actions invoke after a successful server mutation.

The suite also checks the Add layout, cleared selection after success and retained
selection after failure. Failure coverage changes only the outbound mutation's
Gallery ID to an invalid test value; the actual server rejects it and its real
error response reaches the normal client error/toast path. It verifies unchanged
membership before retrying the original request. No response data is mocked.

These are actual library writes: use an isolated fixture, without concurrent
edits. The suite does not seed a catalogue, mock API responses or run in ordinary
UI CI. Tiny synthetic media and narrow-viewport mouse/keyboard checks do not
establish production-library, physical touch-device, all display modes, chapter/
sub-Collection reordering, playback or file-deletion acceptance.

## Character editing, relation cards and Video previews

The existing Character/Artist/Tag All enhancement now deactivates its inline
pane when editing removes the native tab navigation. Its media contents unmount;
cancelling restores the native tabs with All inactive.

Copyrights and Variants sit together at their content width with a one-rem gap.
Copyright card images now use landscape (16:9) frames; Character/Variant frames
are portrait, and Artist frames are square. Copyright and relation images use
`object-fit: contain` so sources with different proportions are not stretched
or cropped. Native Character cards retain their existing portrait layout.
Copyright and Variant image frames share one height. The height retains the
existing Variant bounds (11 rem or 30% of viewport height, converted from its
portrait width), and shrinks when necessary to fit a landscape Copyright within
the available row. Width derives from the shared height at 16:9 or 3:4, allowing
for card borders and a vertical scrollbar. Frames stay within 40% of viewport
height even on short windows.
The desktop row reserves up to 65% for Copyrights and 35% for Variants; mobile
sections can use the full row width and wrap. Names wrap.
Each relation list grows with its contents up to the smaller of 24 rem and half the viewport
height, then scrolls internally; no records are hidden by line clamping.

Video cards again show the magnifying-glass preview button outside selection
mode. Scoped All uses its existing mixed preview carousel; global All and Videos
use the shared native ScenePlayer preview host and current mounted Video cards.
An Image preview in global All explicitly restores its Image list after a Video
preview closes. The player's queued marker setup exits if navigation already
disposed the player.

The Chromium suite checks Video previews and carousel navigation on global All
and native Videos, then opens an Image after closing a Video. The Character
suite also checks scoped All previews, editing while All is selected, portrait
and landscape card dimensions, 18-item relation lists and mobile overflow:

```sh
STASH_BROWSER_URL=http://127.0.0.1:9999 STASH_BROWSER_CHARACTER_ID=123 \
  node ui/v2.5/tests/browser/character-media.mjs
```

Use an isolated Character linked to an Image, Video, Copyright and direct
Variant. This suite substitutes relation images/counts only in its own browser
and makes no metadata writes. `STASH_BROWSER_SCREENSHOT_PREFIX` optionally saves
desktop and mobile captures. All 28 UI tests, TypeScript, lint, formatting, the
built-in checksum/syntax checks and production build passed with these changes.
Real-file playback and external processing services remain outside these
synthetic-fixture browser checks.

## Navbar order and stable Video previews

The navbar's DOM and keyboard order is All, Images, Videos, Characters, Artists,
Copyrights, Tags, Galleries, Collections. All has its own capitalized message
instead of using the lowercase inline `all` translation. Existing enabled-menu
preferences still determine which entries appear.

A mounted-browser regression reproduced an unrelated lightbox caller's live
Image refresh replacing an open Video preview. Each `useLightbox` caller now
claims the viewer when opening; only that caller can synchronize its active
contents. Opens read the caller's latest data and reset inherited callbacks and
slideshow state. The opener's identity remains stable across renders.

The global Video bridge keeps opener functions in refs, rejects duplicate open
requests and invalidates queued work when closing. Video previews disable
slideshow/autostart; next/previous remain explicit native controls. The ScenePlayer
still plays the selected Video automatically.

Additional read-only Chromium suites:

```sh
STASH_BROWSER_URL=http://127.0.0.1:9999 node ui/v2.5/tests/browser/preview-stability.mjs
STASH_BROWSER_URL=http://127.0.0.1:9999 node ui/v2.5/tests/browser/navigation-card-shapes.mjs
```

Use an isolated instance with multiple Videos plus Character, Artist and Copyright
records. The stability fixture refreshes a second lightbox caller and Apollo's
local resume cache, samples the active preview beyond the default slideshow
interval, then checks double-click/repeated opens and dismissals through Escape,
browser Back and the close button. The shape suite verifies desktop/mobile menu
order and native card ratios using opposite-shape source images. The Character
suite also checks relation ratios on a short viewport. These suites make no
metadata writes; synthetic fixtures do not verify real-file decoding or playback.

## Preview identity during metadata refreshes

Refreshing native Video card metadata previously removed/re-added its registry
entry and moved it to the end of the preview list. The native player used the
updated list's numeric index while the DOM observer still used the list from
opening. A regression reproduced four different Videos mounting behind one
unchanged footer link, so checking the footer alone did not detect the cycling.

Card metadata now updates an existing registration. Each open preview captures
its media identities and order; the native Lightbox and player share that
sequence until dismissal. Current metadata still updates by typed
identity, without replacing the media at an index. Closing releases the queue,
and reopening captures the current list, including its visible sort order. This
applies to global All, Videos and
the existing Character/Artist/Tag mixed All preview path. Explicit next/previous
controls remain available; Video completion does not advance the preview.

The read-only queue regression instruments the actual native ScenePlayer ID,
refreshes every Video's local Apollo metadata, reorders the Character All list,
waits beyond the slideshow interval, navigates explicitly, and closes/reopens:

```sh
STASH_BROWSER_URL=http://127.0.0.1:9999 STASH_BROWSER_CHARACTER_ID=123 \
  node ui/v2.5/tests/browser/preview-queue-stability.mjs
```

Use an isolated fixture containing multiple Videos and a Character associated
with at least two of them. Optional `STASH_BROWSER_VIDEO_FILE=/path/to/clip.webm`
supplies a four-second VP8 clip. The suite substitutes browser-local VideoFile
metadata/stream responses and intercepts playback-activity writes, verifies
decoding/playback to completion in the native player, and checks the selected
identity throughout. Create a matching fixture with:

```sh
ffmpeg -f lavfi -i testsrc2=size=320x180:rate=12 -t 4 -c:v libvpx \
  -b:v 160k -an preview-test.webm
```

This clip check establishes VP8 playback in headless Chromium; other production
files/codecs, browser engines and physical devices require separate checks.

The relation width comparison uses the same opposite-shape source images in
both captures. The before capture temporarily applies the previous sizing CSS
in the browser fixture; the after capture uses the current production CSS.

| Previous sizing | Wider landscape sizing |
| --- | --- |
| ![Previous Copyright relation width](images/preview-relations-before.png) | ![Wider Copyright relation width](images/preview-relations-after.png) |

## Declarative Video preview opening — 2026-10-02

Video previews now use the native Lightbox's selected-media renderer. The old
carousel-position MutationObserver, SVG placeholder, fixed-position portal and
footer DOM rewrite are removed. Only the selected Video mounts a ScenePlayer;
neighbouring slides contain no player. Custom-media navigation is immediate,
so an outgoing player is not animated through the next Video's opening frame.

The selected typed ID controls the data query, native player and footer link.
The native fit/zoom/pan wrapper measures before painting; fitted player controls
retain their normal size. Video completion does not advance the queue. The
Video footer navigates directly to its detail route and disposes the preview.
Thumbnail requests abort on source changes/disposal, and late responses cannot
attach UI to another or disposed player. Cancelled autoplay promises are handled.

The opening regression starts recording before the magnifying-glass click. It
checks cold/warm first, middle and last Videos on global All, mobile Videos and
Character All, actual native-player render/mount IDs, every sampled frame's
footer and geometry, fitted control size, zoom/reset, delayed thumbnail responses,
explicit next/previous navigation and dismissal/footer cleanup:

```sh
STASH_BROWSER_URL=http://127.0.0.1:9999 STASH_BROWSER_CHARACTER_ID=123 \
  node ui/v2.5/tests/browser/preview-opening.mjs
```

Use an isolated fixture with multiple Videos and a Character associated with
at least two. The suite changes VideoFile dimensions to 1920×1080 only in its
browser to exercise fit geometry, and intercepts playback-activity mutations.
Production files/codecs, other browser engines and physical devices need
separate validation; the exact reported production flash is not established by
a synthetic fixture.

The mounted opening suite passed all 12 opens on 2026-10-02, together with
`character-media.mjs`, `preview-queue-stability.mjs` (native VP8 playback),
`preview-stability.mjs`, `all-media.mjs` and `navigation-card-shapes.mjs`.
The progress ledger records the implementation commit and observed dimensions.

Copyright and Variant image-height comparison uses the same browser-local
opposite-shape sources. The before capture applies PR #125's independent
width rules; the after capture uses the current production CSS.

| Independent frame heights | Shared frame height |
| --- | --- |
| ![Copyright shorter than Variant](images/preview-relation-heights-before.png) | ![Equal Copyright and Variant image height](images/preview-relation-heights-after.png) |

Against the previous PR #125 production UI, `preview-opening.mjs` failed its
first-opening assertion for a transient incorrect footer. The replacement passed
that check and the player-identity/geometry checks across all three contexts.

## Video input and foreground playback — 2026-10-02

PR #126 removed the observer/portal bridge, but custom players still inherited
the Image lightbox's input handling. With vertical-scroll (`PAN_Y`) enabled,
a wheel burst over a fitted Video advanced through all four fixture Videos.
Native player arrow keys also sought within a Video and bubbled into carousel
navigation. Custom players now clamp vertical panning to the selected Video;
wheel events over native controls do not zoom/pan the wrapper. Preview Left/Right
arrows navigate previous/next, including when the player or its buttons have
focus. They are captured before VideoJS can seek, and held-key repeats do not
rapidly cycle the queue. Form inputs and modified keys retain their control
behavior. The full Video detail player retains its normal seek shortcuts.

Native grid hover clips, native Video/All walls and scoped mixed walls share
`usePreviewPlayback`. A clip plays only while its page area is visible, its
preview is enabled, the document is visible and the foreground viewer is closed.
Opening the viewer pauses background clips; closing releases eligible clips.
Grid hover remains stable between the thumbnail, overlay buttons and card text.
Screenshots stay visible until a decoded clip frame is ready, and remain the
fallback for a failed clip. Volume updates also work after a zero-volume state.

A preview opened over a Video detail page previously reused `VideoJsPlayer`,
creating duplicate DOM IDs and overwriting VideoJS's global player registration.
Preview players now use a separate ID; the detail player pauses while covered
and resumes if it was playing. Media Session metadata/handlers belong to the
active native player, restore on preview disposal and clear when no player
remains. Closing a preview does not leave system media keys targeting it.

Read-only regressions use native decoded VP8 media over HTTP:

```sh
STASH_BROWSER_URL=http://127.0.0.1:9999 STASH_BROWSER_CHARACTER_ID=123 \
  STASH_BROWSER_VIDEO_FILE=/path/to/preview-test.webm \
  node ui/v2.5/tests/browser/preview-input-playback.mjs
STASH_BROWSER_URL=http://127.0.0.1:9999 \
  STASH_BROWSER_VIDEO_FILE=/path/to/preview-test.webm \
  node ui/v2.5/tests/browser/preview-player-overlap.mjs
```

Use an isolated fixture with Videos `1` and `2`, at least two Videos linked to
the specified Character and an Image. Stream/preview URLs, configuration and
activity responses are substituted only within the browser; these suites make
no metadata writes. `STASH_BROWSER_ENGINE=firefox` selects Firefox; the default
is Chromium. `CHROMIUM_EXECUTABLE`/`FIREFOX_EXECUTABLE` optionally select a binary.
The optional `STASH_BROWSER_FIREFOX_SINGLE_PROCESS=1` is for execution
environments that cannot start Firefox's normal content sandbox.

These regressions establish the reproduced input/ownership failures and native
VP8 playback. Production codecs/files, third-party browser extensions and the
exact trigger behind an individual production log remain separate checks.

## Video opening state and asynchronous thumbnails — 2026-10-02

The owner reports build `7f96a32`, which includes #128, and describes other
Videos or thumbnails appearing before the requested Video, including on its
detail page. Checks against that exact source reproduced three failures:

- While the next detail query was pending, the new route still displayed the
  previous Video's stream and screenshot. Cached transitions also reused one
  native player across different Videos.
- An autostart preference change disposed the active player and loaded its
  source again, even though the autostart plugin supports updating in place.
- An old VTT fetch could finish after the new VTT and replace the current
  thumbnails. The detail scrubber also kept previously calculated sprite items
  when the new source was missing, loading or empty.

The detail page now derives its Video from the route's matching query result,
shows the native loading indicator during a different Video's query, and keys
its player by Video ID. Autostart sync updates the existing plugin. Sprite reads
are cancelled on source changes/disposal; results belong to their requested
source, old thumbnails clear during render, and failed reads resolve to the
existing missing-thumbnail state. The detail scrubber derives its items from
the current result instead of retaining a previous list. Rapid disposal also
exposed a persisted-volume callback using a disposed player; its storage reads
now check the owning player before applying values.

`ui/v2.5/tests/browser/player-opening-state.mjs` checks slow and cached detail
transitions on desktop/mobile, autostart updates in both detail and preview
players, out-of-order/cleared/failed VTT results and actual detail-scrubber
clearing on a same-ID metadata refresh. It uses browser-only GraphQL, poster,
range-stream and VTT substitutions with synthetic VP8 media. No server metadata
or configuration is modified by the suite.

```sh
STASH_BROWSER_URL=http://127.0.0.1:9999 \
  STASH_BROWSER_VIDEO_FILE=/path/to/preview-test.webm \
  node ui/v2.5/tests/browser/player-opening-state.mjs
```

These checks isolate actual stale-source/thumbnail failures. They do not prove
that every production flash has the same cause; the owner's real files, codecs,
browser extensions and GPU are outside the synthetic fixture.

## Automatic Video startup without poster flashes — 2026-10-02

Video autoplay and native Video previews now open on the video surface while
their first frame loads. The screenshot poster is cleared before stream setup
and remains unset on automatic playback's metadata refreshes. This applies to
the full Video player and previews on All, Videos and scoped All panes.
Media Session artwork still uses the Video's screenshot.

Manual playback keeps its normal screenshot and Play button. If the browser
rejects automatic playback with `NotAllowedError`, the current Video's poster
returns and the user can start playback manually. Expected cancellation during
navigation and media/source errors do not restore an automatic-start poster.

The existing `player-opening-state.mjs` suite now holds stream responses and
samples poster visibility from navigation/opening through pause/resume on
desktop and mobile. It also requires the automatic player's poster URL to be
empty, so a short flash cannot evade the frame sampler. A simulated browser
policy rejection checks poster restoration, a metadata refresh and subsequent
manual playback. Select just these cases with
`STASH_BROWSER_OPENING_CASE=poster` or `STASH_BROWSER_OPENING_CASE=blocked`;
omitting it runs the existing route, configuration and sprite checks too.

The synthetic VP8 checks passed in Chromium 135 and Firefox 153. The managed
Firefox fixture used `STASH_BROWSER_FIREFOX_SINGLE_PROCESS=1`, disabled content
and decoder sandboxing, and software decoding; these settings affect the test
browser only. Production files/codecs, extensions and physical GPU rendering
remain separate runtime checks.

## Capturing a production preview flash

If flashing remains after the opening-state correction, a console recorder is
provided at
`ui/v2.5/scripts/record-preview-debug.js`; it works with an already-installed
build and does not require this follow-up to be merged first.

1. Navigate to the page where the flash occurs, with its viewer closed.
2. In Firefox/Firedragon press Ctrl+Shift+K to open the Web Console. Copy the
   entire recorder file into the console and execute it.
3. Open one preview. First leave the pointer still and press no keys; if that
   does not trigger it, perform the usual triggering action. Stop after one
   brief reproduction. Do not reload during capture. For detail transitions,
   start on a Video detail page and use its queue controls to switch Videos;
   this keeps the recorder active across native route navigation.
4. Execute `stashPreviewDebug.download()` in the same console. It stops the
   recorder and downloads `stashbooru-preview-debug.json`. Attach that file
   to the bug report, along with the installed version/build hash from Settings
   → About, and whether the
   flash was a card hover clip, Wall clip, or opened viewer. Report whether
   every Video is affected or only particular IDs. A short screen recording
   with the pointer visible is useful if convenient.

The trace records stable DOM node numbers, selected Video IDs, player IDs,
playback/seek/loading/error events, native/logical time, opaque source revisions,
ready/network state, native frame counts,
geometry/visibility, footer/transform changes and recent arrows/clicks/wheel/
pointer events. Browser version, viewport and loaded JavaScript asset filenames
identify the actual UI. Completed native preview/stream requests are recorded
with timing/status when the browser exposes them.

It also records route changes and native poster/scrubber source revisions,
visibility, dimensions and sprite positions. Unchanged visual samples are
deduplicated. This distinguishes a previous screenshot/sprite appearing from
a decoded Video source being restarted or replaced, without exporting images.

It sends no requests, changes no playback/settings/metadata, omits media titles
and server addresses, and strips source query strings (including signatures and
API keys). It stops automatically after 60 seconds, caps the trace at 2,000
events, and reports dropped entries. `stashPreviewDebug.stop()` also stops it
without downloading; `copy(JSON.stringify(stashPreviewDebug.stop()))` is the
clipboard alternative. Re-executing the script releases the previous recorder.
This is a passive DOM/media trace, not a decoded-frame video or GPU profiler;
the capture should establish which switching/restart path to reproduce next.

### Reviewed metadata entry points (2026-10-22)

From the repository root, after the usual locked UI install, GraphQL generation
and built-in preparation, run `node ui/v2.5/tests/browser/metadata-review.mjs`.
Use `PLAYWRIGHT_MODULE` for an isolated Playwright module, `CHROMIUM_EXECUTABLE`
for a local browser binary and `STASH_BROWSER_SCREENSHOTS` for optional captures.
The Metadata review CI job supplies these tools and uploads the captures.

The fixture mounts native list operations, Image/Video dialogs and a
two-Image bulk chooser. At 1440 × 1000 and 390 × 844 it checks typed mixed selections,
a prop reorder during review, explicit plans, failed and successful saves, Skip,
Close, retained selection/URL, provider errors and repeated single-item opens.
HTTP metadata and writes are intercepted; this is not a populated-library,
production-provider, physical-device or model-inference acceptance test.

## Gallery chapter failure and retry acceptance

In **Galleries → a Gallery → Chapters**, use **Create Chapter** or **Edit** to
set its title and starting Image number. Save and Delete close the editor only
after success. A rejected request keeps the current draft available for correction
or retry and shows the existing error toast. While a request is pending, fields,
Save, Cancel and Delete are disabled to prevent overlapping actions or losing
the in-flight draft. Chapter changes do not change Image membership or metadata.

The real-server suite
[`gallery-chapters.mjs`](../ui/v2.5/tests/browser/gallery-chapters.mjs) owns fresh
configuration/database/media folders and a loopback server for each of desktop
1440 × 1000 and mobile 390 × 844. It generates two neutral PNGs, scans them,
creates a Gallery, then checks rejected create/update, retained drafts, successful
retry, saved native chapter ID/title/index after reload and rejected/valid delete.
Create/update rejection uses an out-of-range Image number. Delete rejection
changes only the outgoing chapter ID to an invalid fixture value; the actual
server supplies the error response. No GraphQL response is mocked. Requests are
held briefly to check the pending controls before reaching the server.

```sh
STASH_BROWSER_BINARY=/absolute/path/to/stash-linux \
PLAYWRIGHT_MODULE=/absolute/path/to/playwright/index.mjs \
STASH_BROWSER_SCREENSHOTS=/absolute/path/to/output \
node ui/v2.5/tests/browser/gallery-chapters.mjs
```

Use the locked build/tooling described in [first-library acceptance](first-library-acceptance.md).
Optional `STASH_BROWSER_UI` serves a separate production UI build for local
validation; otherwise the binary's embedded UI is used. `CHROMIUM_EXECUTABLE`
selects a separately installed Chromium. The suite never accepts an existing
server or library. Successful temporary libraries are removed when an artifact
output path is supplied; failures retain their printed isolated path for diagnosis.
The Build workflow reuses its Linux artifact and first-library browser tools for
this check, with screenshots/server logs in the existing artifact.

These are synthetic Chromium/SQLite acceptance checks, not physical-device,
owner-library, chapter playback or ordered Collection/hierarchy acceptance.
Those remain separate E12 checks.

## Collection hierarchy and membership acceptance

In a Collection's **Sub-Groups** tab, **Add Sub-Groups** links existing
Collections with optional relationship descriptions. Fields and actions lock
while saving. A rejected hierarchy change leaves the dialog draft available
for correction/retry; the backend rejects cycles, including an edit that became
cyclic after the dialog opened. Membership changes refresh Collection details
and counts immediately.

Choose **Sub-Group Order** and use a card's drag handle to reorder children.
Descriptions remain attached to the same relationship. **Remove from Group**
unlinks the selection from this parent. Successful removal clears the completed
selection; a rejected request keeps it available for retry. The child Collection,
its native metadata and its membership in other parents remain intact.

The real-server suite
[`collection-editing.mjs`](../ui/v2.5/tests/browser/collection-editing.mjs) owns
fresh configuration/database/media folders and a loopback server for each of
desktop 1440 × 1000 and mobile 390 × 844. It checks Add with a concurrent
hierarchy edit causing a real cycle rejection, retained draft/description and
valid retry; disabled pending inputs; child order/descriptions and counts;
mouse drag reordering; Back/reload; rejected unlink retaining selection; valid
unlink clearing selection; and exact queried child metadata/other-parent
relationships after removal. Server responses are not fabricated: rejected
unlink changes only the outgoing parent ID to an invalid fixture value.

```sh
STASH_BROWSER_BINARY=/absolute/path/to/stash-linux \
PLAYWRIGHT_MODULE=/absolute/path/to/playwright/index.mjs \
STASH_BROWSER_SCREENSHOTS=/absolute/path/to/output \
node ui/v2.5/tests/browser/collection-editing.mjs
```

The optional `STASH_BROWSER_UI` and `CHROMIUM_EXECUTABLE` overrides work as in
the chapter suite above. Both suites share the isolated server launcher; they
never accept an existing library or server URL. Build CI reuses its Linux
artifact/browser tools and uploads Collection captures/logs alongside the
existing first-library artifacts. No API response is mocked.

These checks use a tiny synthetic hierarchy and Chromium mouse input at both
viewport sizes. They do not establish physical touch drag behavior, large
hierarchy performance, Collection Video-number editing/playback, owner-library
usability or recovery/upgrade/plugin compatibility.

## Collection Video numbering acceptance

In a Video's **Edit → Collections** rows, the number belongs to that specific
Collection relationship. Clearing it removes the number while keeping membership.
Zero is an assigned number and is shown as **#0** on both the Video card in its
Collection and the Collection card on the Video. Signed whole numbers retain the
existing contract. Fractional entries stay invalid under the native whole-number
validation rather than silently changing to another value. Complete HTML numeric
inputs such as `1e2` are interpreted as 100 instead of a partial integer prefix.

Repeated Video saves keep plain custom-field values in the form; the existing
create/update envelope is applied only at the request boundary. A rejected save
keeps the draft available for retry, including the number for each Collection.
Editing one number preserves the other Collection's number and the Video's
queried native metadata and custom fields.

[`collection-video-numbers.mjs`](../ui/v2.5/tests/browser/collection-video-numbers.mjs)
uses the isolated launcher above, fresh configuration/databases and metadata-only
Videos at 1440 × 1000 and 390 × 844. It checks fractional validation/no mutation,
whole-value parsing, zero captions in both views, clearing a number, signed values,
real server rejection/retry, repeated saves, reload and Collection sort order
after Back. Another Collection retains its independent number. Seeded
Artist/Character/Copyright/Tag/Gallery fields, title/code/details/URLs/file IDs
and custom fields are compared after each successful edit. The fixture includes
a legitimate custom field named `full` to distinguish user values from transport
formatting.

```sh
STASH_BROWSER_BINARY=/absolute/path/to/stash-linux \
PLAYWRIGHT_MODULE=/absolute/path/to/playwright/index.mjs \
STASH_BROWSER_SCREENSHOTS=/absolute/path/to/output \
node ui/v2.5/tests/browser/collection-video-numbers.mjs
```

Optional production-UI and Chromium overrides work as in the preceding suites.
Build CI reuses the Linux artifact and browser tools, writing captures/logs under
the existing artifact's video-numbers directory. No response is mocked: rejection
changes only the outgoing Video ID to an invalid fixture value and the actual
server rejects it. Successful temporary instances are cleaned up.

These are synthetic native-editor/order checks. They do not establish Video
codec/playback support, Save & New interaction, physical touch behavior,
owner-library usability, large-library performance or recovery/upgrade/plugin
compatibility. Other entity editors' repeated-save contracts remain separate
acceptance work.


## Global All versus entity All

The main navigation **All** (`/media`) shows the entire Image and Video
library. After opening a specific **Copyright**, **Character** (`/performers`),
**Artist** (`/studios`) or **Tag**, that profile's **All** tab shows only
Images and Videos associated with that selected entity. Copyright profile
All includes descendants by default; Artist and Tag have the same
include-child-content switch used by their native Images and Videos tabs.
Each entity type has a separate `View` key for layout, zoom and sidebar
preferences. The global All view and the four entity views reuse the same
`FilteredMediaList` (native `findMedia`) rather than synthetic UI tabs.
The profile's Images/Videos and other entity-relation tabs remain separate.

The bundled Unified Media extension no longer injects or portals synthetic
entity All tabs. Its app-wide Scene preview/GIF enhancements remain active.



## Shared pagination and empty filtered results

All uses the same pagination state as native Images, Videos, Characters,
Artists, Tags and Copyrights. Invalid URL page numbers and page sizes
(e.g. `p=-3`, `p=abc`, `perPage=0`) fall back to safe defaults instead
of producing invalid pagination or native query arguments. A completed query
with no matching items normalizes any deep-link page to page 1, so users can
change filters and recover without being stranded on a non-existent page.
A smaller completed result set clamps to its final real page.

Page correction waits for the **current** completed GraphQL result, rather
than using a count cached during page/sort/filter transitions. Errors and
loading states do not cause page resets. Pure unit tests cover the numeric
and range rules; the All browser suite checks an empty-result deep link.


## Mixed-media preview navigation

Images, Videos, and All with URL-based filters keep the list's scroll position
when Back returns from a media detail. New list visits use their own position.

The main **All** and each selected Copyright/Character/Artist/Tag **All** tab
open one shared Lightbox sequence in the exact `findMedia.items` order.
The next/previous controls traverse Images **and** Videos without skipping
either kind. A Video is rendered via the existing lazy native ScenePlayer in
the Lightbox, not by navigating to the Video detail page or opening the
independent Videos-only preview queue. Selecting a Video from All's Grid or Wall
opens the same mixed preview as selecting an Image. At phone widths, a
multi-item preview that has no thumbnail strip shows Previous and Next buttons
below the media.

The reusable Image and Video detail links keep their native URLs and typed
identities. Video cards in the native Videos-only lists continue using their
existing Video-only previews; entity Images/Videos tabs remain unchanged.
Video players mount only for the selected preview item and dispose when the
user moves back to an Image or closes the Lightbox.

The [first-library browser suite](first-library-acceptance.md) checks global and
profile grids against a scanned Image and Video, plus an unrelated fileless
Video. It covers Copyright descendant scope, both preview navigation directions,
type tab switches, Back and refresh on desktop and mobile.
The separate `tests/browser/all-media.mjs` suite covers broader filters, Grid
and Wall modes and mixed result order on an isolated populated library.
