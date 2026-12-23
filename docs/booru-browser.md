# Booru browser

Open **Booru** (globe) in the navbar, or `/booru`. This browser searches
remote posts and displays their previews and metadata.
[Downloads and autocomplete](booru-downloads-autocomplete.md) adds explicit file
downloads into Stash, optional saved converter defaults, and live tag completion with optional per-source CSV databases via upload or
server path. Native scan registers media; Artist/Character/
Copyright/tag metadata import remains separate reviewed work.
[B02 review state](booru-review-state.md) adds durable ignored/manual-download
marks and bounded current-file MD5 matches. Metadata entity review, batch downloads,
pHash comparison remain later [roadmap packages](booru-browser-roadmap.md).
[Following](booru-follows.md) supports on-demand checks for Danbooru,
Gelbooru, Rule34, Paheal and Pawchive creators. [Source-name connections](provider-identities.md)
link reviewed provider identifiers to native Artists, Characters and Copyrights;
they do not automatically apply post metadata to media.

## Rule34.xxx API access

Rule34.xxx requires an account **API key** and **User ID** for DAPI searches
(as of August 2025). In **Booru → Settings → Sources → Rule34**, enter the
separate values and save. Obtain them from the
[Rule34 account Options page](https://rule34.xxx/index.php?page=account&s=options)
under **API Access Credentials**. If the page has no API key, select
**Generate New Key** and save the account options first. In the displayed
`&api_key=...&user_id=...` string, paste only the value following each
parameter into its matching StashBooru field. Do not share the credentials.

Keep the source's website URL as `https://rule34.xxx`. StashBooru
routes its API searches and live autocomplete to `https://api.rule34.xxx`
automatically, while post links still open the public site. Existing site
settings and review identities are preserved. Credentials are kept server-side
and excluded from public source metadata and error messages.

Without both fields, StashBooru reports the missing credentials instead of
sending an anonymous request. An HTTP 401/403 **after configuring** credentials
may instead indicate an invalid key, account restriction, rate enforcement or
Cloudflare challenge. StashBooru does not bypass such provider restrictions;
try the official API from your network and check the account before retrying.

## Search and inspect

Choose one site from **Source**, enter a query (or leave it blank) and select **Search**.
Blank submission opens the default listing; Pixiv uses daily rankings. Each site
has an icon, with a local initial fallback if its favicon is unavailable. Changing
sites opens that site's listing for the current query. Archive creator expressions
are cleared when changing sites. Up/down icons reorder the source menu without
changing the selected site; order is saved in this browser. Pawchive accepts
ordinary text queries across its provider archive through the same `q=`
search used by its Posts page (for example, `/posts?q=meili`).
Switching to Pawchive preserves an ordinary typed query, but clears
creator-specific expressions from another source. Use `*` or a blank
search for recent posts.
Legacy multi-source links and saved filters use their first source.
A fresh browser without saved state does not search automatically. Refresh and
bare `/booru` visits restore the submitted page and unfinished search draft.
Previous/Next, cancellation and retry apply to the selected site. Inspect a
thumbnail to open the larger preview; **Open remote post** opens the source site.

On Pawchive and Kemono, **Find an artist** searches the provider's artist directory
by name. Select the matching artist/service to browse their posts; no numeric
creator expression needs to be typed. Matching names on different services remain
separate choices. Directory errors have a retry action. After selecting an artist,
append a space and at least three characters to the main search query,
for example `creator:patreon:42 blue sky`, to search **only that creator's posts**.
The provider's creator-post endpoint receives `q=blue+sky` while keeping
the creator ID and normal pagination. A bare `creator:patreon:42` still
lists all of the creator's posts. Provider-side search results and indexing
may vary; filters are not replaced by a local search of only the visible page.
Post-text search is available on **both Pawchive and Kemono**. For Pawchive,
StashBooru requests `/api/v1/posts?q=...` with native 50-record offset pagination
instead of scanning only 250 recent posts. The provider can return older
matches from across its archive. Pawchive has recently returned
HTTP 429 (rate limited) to API clients. To avoid adding pressure,
StashBooru no longer performs a second unfiltered request on each
search page, coalesces identical in-flight requests, and caches
successful public keyword-search pages for 90 seconds. Failed requests
are never cached or automatically retried. When Pawchive omits
`Retry-After`, the server pauses requests to that host for 60 seconds.
If the API is rate-limited, the browser links to the corresponding
search on Pawchive's website. Some older Pawchive API versions ignored
`q=`; without another API probe, StashBooru cannot verify all returned
matches. If any result lacks a visible title/body match, a notice warns that
the provider may instead have matched creator metadata or returned an
unfiltered feed. Check the website if results look unrelated.
Pawchive text searches require at least three characters. An isolated malformed post in an otherwise valid API page is omitted with a notice rather than failing the entire search; if all returned posts are malformed, the browser reports an error. Provider indexing, availability, rate limits and its maximum offset apply.

With the rating control at its default, the same query is sent unchanged
to the selected source. Other rating values append the selected engine's native filter
syntax; Philomena uses its native sort parameter and rating-tag expression. Space-separated tags and
underscores are common to the first four engines; Philomena uses its own syntax,
including tags with spaces and comma/AND combinations. Expand **Search help** in the sidebar for each selected source. Provider ratings, search limits, account filters and metatags
remain provider-specific. Unsupported/rejected queries are errors rather than
being silently simplified to a broader search.

The selected site and icon stay in Source inside Stash's list toolbar.
The toolbar contains Source, the editable native expression and removable term
chips, Search, rating/media/autocomplete icons, display operations, Favorites,
saved search filters, sorting, page size, Grid/Wall and thumbnail zoom.
Dropdown highlights clear when closed; keyboard focus stays visible. The sidebar retains
loaded-page tags and source help. Source is a single-choice menu. Suggestions
carry category/source labels. **Enter** searches the typed expression; use
**Down then Enter** to choose a suggestion. Tab accepts only an explicitly
highlighted suggestion. Exact tags and submitted searches do not leave a popup
open, including when a delayed response arrives. Editing starts a fresh completion.


Cards retain only the preview, number, rating, selection and named icon actions.
Artist, Copyright and Character icons search immediately: a single tag starts a
search; multiple tags open a chooser, then search the chosen tag. Sidebar tags behave
the same way. Disable **Search immediately when clicking tags** in Booru Settings
to only fill the draft. This preference is saved in this browser. Categories come from the provider or an exact canonical-name match in the
installed per-source CSV. Prefixes and aliases never guess categories for flat tags.
For **Rule34.xxx**, StashBooru attempts live post-tag classification
without requiring a CSV. The server first reads typed tag links from up to
three representative public post sidebars, accepting both wiki `search=` links
and post-list `tags=` links inside `#tag-sidebar`. It reads a bounded HTML
prefix so long comment threads after the sidebar do not invalidate otherwise
usable categories. The resulting tag names must exactly match tags on the
search page. No API credentials are sent to public post pages.

For tags still unresolved, StashBooru attempts exact `name` lookups on the
authenticated Rule34 tag DAPI (`s=tag&q=index&name=...`), rather than the
unsupported Gelbooru bulk `names` query. Rule34's published DAPI help
documents tag lookup by `id` and `limit`, **not** `name`; therefore
classification through the `name` parameter is not guaranteed. Parsed
numeric types are used only for exact returned names, and confirmed categories
are cached for 24 hours.

To avoid overwhelming Rule34, the live fallback makes at most six
single-name tag requests per search and shares an eight-second lookup
deadline with sidebar parsing. This is **best effort**: the first search may
leave some tags under **Tags — category not supplied**, and new results can
become classified as the positive cache fills across subsequent searches.
Valid but unmatched tag records are cached as unknown for five minutes,
preventing the same absent tags from consuming every subsequent request.
If Rule34 blocks the website or its HTML changes, and the tag API does
not provide exact typed matches, categories remain unknown rather than
guessed. This change is covered by provider-shaped regression tests; it
has **not** been verified end-to-end against the user's live Rule34 account.
Rule34/Gelbooru CSV exports sometimes contain a few malformed names
(empty, over 256 UTF-8 bytes, invalid UTF-8, or control characters).
For headerless CSV files, at least one earlier record must validate the
positional columns before any bad names can be skipped.
StashBooru skips at most 2,048 of **those name records only** while importing
the remaining valid tags, and shows a skipped-row count in the database
settings and successful upload message. Other providers still
reject malformed names; structurally invalid
CSV, unsupported categories/counts, and exports with excessive invalid
names still fail. The installed database remains unchanged if an import
fails. A malformed row is never entered into search or category lookups.

For Rule34, live-confirmed categories take precedence over installed
per-source CSV entries, including when the CSV already has a type for the
same tag. The live lookup queue gives **CSV-missing tags first priority**
within the provider's bounded 100-name discovery budget, then uses
remaining slots to refresh tags already covered by CSV. The CSV fills in
unresolved tags, then an optional historical auto-catalog covers any
remaining gaps. Live lookup is still attempted on each search for flat
Rule34 tags, subject to its bounded request budget, timeouts and
caching, even when the installed CSV covers all tags.
If live lookups fail or are unavailable, installed CSV categories remain
usable. If live Rule34 tags still lack categories, StashBooru
**automatically installs a Rule34-only
tag catalog** in `booru-tags/rule34-auto.csv` under its configuration
directory, without a manual CSV upload. The catalog is a 46.2 MB public
snapshot from [deepghs/site_tags on Hugging Face](https://huggingface.co/datasets/deepghs/site_tags/blob/main/rule34.xxx/tags.csv).
It was last updated for Rule34 on **August 2, 2025**, so newer tags may
still remain uncategorized and live classifications take precedence.
The first affected search starts a bounded, asynchronous install; the
browser shows a notice, and **search again after installation** to load
the categories. The file is downloaded once per installation and cached on
disk. No API credentials, tags, or search queries are sent to Hugging Face.
If the Stash server cannot access the dataset, search still works with
live and manually installed categories, without a repeated download-failure
banner. Automatic installation failures remain silent in the browser.
The download is limited
to 64 MiB and redirected only to allowed Hugging Face storage hosts.
Remove the cached `rule34-auto.csv` and restart the server to fetch a
replacement snapshot. Your installed source-specific CSV is never
overwritten.

Other sites need no list either. **Yande.re and Konachan** send each
page's tag types beside the posts (Moebooru `api_version=2&include_tags=1`),
so their tags arrive categorised with no extra request. Konachan's `style`
type has no StashBooru category and stays uncategorised. **Gelbooru.com**
refuses anonymous API use; once its API key and user ID are saved it asks
the tag API while browsing (one request per page for at most 100 names,
5-second limit, cached), not only for tag imports. Gelbooru also installs
its DeepGHS community list (`booru-tags/gelbooru-auto.csv`, about 0.7 MB,
about 20,000 of the most used tags) in the same way as Rule34. On a
sampled page the list knew about 90% of tags but few artists, so the live
lookup spends its 100 names on tags the list and any installed CSV lack.
The extra request makes a keyed Gelbooru page about a second slower.
**Safebooru.org** stays uncategorised:
its tag API ignores name lists and DeepGHS has no list for it.

The inspector groups and colors tags by category. Click a tag for **Add to search**
or **Replace search**; these update and submit the query and close the preview.
With immediate search disabled, they only update the draft and close the preview.
The same menu offers **Add to blacklist**, which appends the tag to the blacklist
of the booru that supplied the preview, saves it immediately, and refreshes
the current result page. This does not change another booru's blacklist, source
credentials, search expression or other settings. Repeated tags are ignored
(case-insensitively, with spaces and underscores treated as equivalent).
A failed save leaves the preview open and shows the error; choose **Add to
blacklist** again to retry. Source blacklists are server settings shared by
all users, including changes made from this menu.
Metadata uses the native resolution label, dimensions, file-size units and uppercase
format. The MD5 and local-match evidence share the bottom row. Download actions
retain the converter switch, without repeating the settings explanatory text.

**Hide AI-generated posts** is a two-state robot-icon button inside
`.booru-filter-icons`. The robot gets a diagonal slash when filtering is
enabled rather than using a highlighted button state. It is off by default,
and when pressed hides posts tagged `ai_generated`, `ai-generated` or an
equivalent case/spacing variant. The server applies the filter before filling
the result page, and toggling it returns to page one. The URL preserves
`ai=hide` across refresh, navigation and saved searches. The filter works with
**Media type** and does not classify images from pixels. Untagged or
incorrectly tagged posts are not recognized, and `ai_assisted` or
`ai_generated_background` alone do not count as fully AI-generated.

**Rating** offers All ratings, Safe / General, Sensitive, Questionable and Explicit.
Sensitive is separate on Danbooru and compatible Gelbooru sites; it is disabled on
engines without that rating. The menu entries and selected underline use matching
colors. Safe means General on current Danbooru/Gelbooru;
Philomena's Questionable also includes Suggestive. Leave All ratings selected for
native rating expressions. Pixiv, Shimmie and archive adapters currently require
All ratings and provider ordering. **Sort by** offers Provider default, Recent,
Oldest, Popular, Score high/low and Updated where supported. Popular uses provider
score ordering, not a computed time-window ranking. Use Provider default when
entering native order expressions.

**Grid** lays cards out in columns; **Wall** fits their aspect ratios into justified
rows. The native zoom slider resizes both preview height and column width in Grid,
and row height in Wall, in four steps. View and zoom are
remembered locally across refreshes. Previous/Next remain at the bottom. The
pagination index, redundant results header and always-visible review toolbar are
removed. Rating sits beside the post number in the card caption.

## Favorites and saved filters

The toolbar star opens the selected site's **account favorites**. Save its API key
and login (Danbooru/e621) or user ID (Gelbooru/DAPI) in Source settings, then choose
**Browse account favorites**. Credentials stay on the server. These are read-only
listings in provider order: inspection/download/review work as in search, while
query, rating and sort filters are cleared. **Media type** and **Hide
AI-generated posts** apply before filling pages of favorites as well.

Danbooru uses `ordfav:username` post search, e621 its authenticated favorites
endpoint, and Gelbooru its favorite-index API followed by bounded post detail
lookups. Gelbooru totals are advisory: a full page keeps Next available even when
its reported count is lower. All use the existing transport, rate gates and response limits. A Gelbooru
page may require one detail request per favorite; cancellation is supported.
Unsupported engines or missing credentials are explained in the menu. Some DAPI
clones do not expose the favorites API and return a provider error. Provider
privacy/content restrictions and removed posts still apply. Changing account or
source during a request rejects its response.

The local card favorite icon is removed. Previously saved StashBooru favorite data
is preserved in `booru-bookmarks.json`; the UI no longer displays or adds local post
favorites. Remote favorite creation/removal is not implemented.

The separate filter icon opens **Saved search filters**. Name and save the current
query/source/filter combination, select a saved name to apply it, or use its trash
icon to delete it. Saving an existing name replaces that filter. Empty queries
are saved as explicit `q=` submissions, preserving the provider's default listing
(including Pixiv daily rankings). Legacy blank filters are repaired when loaded.
Account favorites filters keep an empty query even when the text box has an
unsubmitted draft. Up to 100 named
filters and legacy local favorite snapshots are stored in private `booru-bookmarks.json`, with
an 8 MiB metadata bound and atomic updates. This is separate from ignored/manual
Downloaded history. No remote follow or automated download is created.

## Provider additions

| Source / engine | Search and authentication | Media limitations |
| --- | --- | --- |
| Paheal / Shimmie | Native tags through the anonymous Danbooru XML endpoint (`/api/danbooru/find_posts`) | Category information may be unavailable; no live completion endpoint. Originals on the hash-sharded `r34i.paheal-cdn.net` CDN are supported, including for older saved source settings. The inspector uses original resolution if there is no separate provider sample and the original fits the 24 MiB proxy limit; card thumbnails remain small. The legacy `/api/danbooru/find_posts/index.xml` URL can return HTML rather than XML. |
| Pixiv | OAuth **access token** in source API key; text search, `user:123` for artist works, `id:123` for a work | Static illustration/manga pages selectable in the inspector. Ugoira frame ZIPs are explicitly unavailable. No login/token refresh is implemented; replace expired tokens in Settings. |
| Pawchive | Post-text search using provider-wide `q=` and offset paging, `*` for recent posts, or artist-name directory; anonymous API. Older API releases may ignore `q=` and are detected before unrelated results are shown. | Optional API key is the `session` cookie value, sent only to `file.pawchive.pw`. Preview-only/deferred/unavailable originals cannot be downloaded. |
| Kemono | Artist-name directory search, `*` for recent posts, or text of at least three bytes; anonymous API | Supported image/video attachments and bounded ZIP/CBZ/7z/RAR/CBR previews; documents and unsupported archives are omitted. |
| Twitter / X | **Without a token:** `id:123` or a pasted `x.com`/`twitter.com` post link reads that one post from the public data X's embedded-post widget uses (`cdn.syndication.twimg.com`), then from FxTwitter (`api.fxtwitter.com`) when the widget data hides it; deleted and protected posts are not shown. **With your own X API v2 bearer token** in source API key (X charges per post and account read, from credits at console.x.com): `@handle` or `user:123` browse an account's posts (retweets and replies left out; a handle's account ID is remembered so X bills its lookup once), `id:123` one post, other text a recent search (X covers only the last 7 days; `has:media -is:retweet` is appended). X's own reason is shown when it refuses a request (token, credits, app access, IP allowlist, protected account), and its rate-limit pause is honoured. | Photos at original size and videos/GIFs as the highest-bitrate MP4 from `twimg.com`; a post's images are its media files. Posts without media are skipped. X pages by cursor: page numbers map to remembered cursors, and a page more than five past the last one opened is refused. No sort or rating filters; possibly-sensitive posts are rated explicit. The post-fields parameter is sent as `post.fields` (current docs) and retried once as `tweet.fields` on HTTP 400. Token searches verified with fixtures only; token-free single posts (photo and video) were also read live on 2026-12-10. |
| Nitter (experimental) | Offered in Source settings only while **Settings › Experimental › Nitter source** is on (saved Nitter sources keep working when it is off). Site URL is a Nitter server you run or trust, public HTTPS like every source, with RSS turned on; public Nitter servers shut down in 2026 after X's legal letters, and a Nitter server needs its own X accounts. No key. `@handle` reads `/<handle>/media/rss`, words read `/search/rss` with `filter:media`, `id:123` or a pasted X or Nitter post link reads one post as in the Twitter / X source (embed data, then FxTwitter). | Nitter's `/pic/` addresses (plain, `orig/` and base64 `enc/`) are rewritten to their `twimg.com` originals, so photos download at original size from X's image servers; GIFs come as their MP4. RSS shows only a video's thumbnail: the post says to search `id:123`, which loads the MP4. Pages by Nitter's `Min-Id` cursor like the X API source. No sort or rating filters; RSS has no sensitive flag, so posts are rated safe. Verified with fixtures only (no public Nitter server was reachable on 2026-12-12); FxTwitter single posts were read live. |
| X login cookies (experimental) | Offered in Source settings only while **Settings › Experimental › X login cookies source** is on, with a warning. Site URL `https://x.com`; API key holds the `auth_token` and `ct0` cookies of a signed-in X browser session (`auth_token=…; ct0=…`, a copied Cookie header, or the two values). Uses X's own web GraphQL requests (`UserByScreenName`, `UserMedia`, `SearchTimeline` with `filter:media`, Latest) with the web app's public bearer, the CSRF header and an `x-client-transaction-id` header built from the signed-in `x.com/home` page and its `ondemand.s` script (algorithm after XClientTransaction, MIT); those ingredients are cached for three hours per cookie set and refetched once on a 404. `id:123` reads one post as in the Twitter / X source. Unofficial: X may lock or suspend the account, and query IDs and feature flags in `pkg/booru/xweb.go` need updating when X changes its web app. Cookies go only to x.com and are never returned. | Same media mapping as the X API source: photos at original size, videos/GIFs as the highest-bitrate MP4; retweets and promoted posts are left out. Pages by X's bottom cursor. No sort or rating filters; possibly-sensitive posts are rated explicit. Verified with fixtures only (no X account was available on 2026-12-12); the signed-out x.com pages were confirmed to lack the `ondemand.s` map, which is why the signed-in page is fetched. |

Paheal may return old `rule34.paheal.net/_images/` links in its XML
even though its originals are served from `r34i.paheal-cdn.net`.
For the official Paheal source only, StashBooru converts those legacy
paths to the CDN's hash-sharded `/<first-2>/<next-2>/<full-md5>` layout,
without the old `/_images/` prefix or file extension. This requires an exact
32-hex-digit MD5 from the post's metadata or filename; if neither contains a
valid hash, StashBooru preserves the original URL instead of inventing a
CDN path. Thumbnail URLs and unrelated providers are unchanged. Only
the exact `r34i.paheal-cdn.net` host is implicitly trusted, not its
subdomains. The original remains separate from the grid thumbnail and
is used for downloads. When temporarily used as the inspector sample,
the original is fetched exclusively through the server's 24 MiB media
proxy, never as an unrestricted direct-browser fallback. Actual availability
depends on the provider: a deleted original or CDN rejection still errors.
Live Paheal CDN responses were not available to validate in the development
environment; the reported host migration and upstream Shimmie API source
inform the compatibility fix.

Custom sources can select these engines and configure their HTTPS API root/CDN
hosts in Settings. Preset hostnames can change; failures remain visible for retry
or source configuration. Media is validated through existing size, host, public
DNS and format checks. The adapters use the APIs independently; no Grabber source
code or login flow is embedded.

Pixiv/archive APIs use fixed upstream blocks of 30/50 posts. The browser slices
aligned blocks for the selected page size without skipping records. A gallery is
one card: choose **Media file** in inspection to preview/download a particular
attachment. Moving to another post resets the selector to its primary file while
keeping keyboard navigation active. Keyboard E downloads the selected attachment. Ignore applies
to the post; alternate files do not inherit first-file MD5 evidence. Up to 200
additional attachments per archive post are accepted, and pages containing
more than 256 total media files are no longer rejected. The preview inspector
renders large galleries incrementally. A bounded 16,384-key server snapshot
cache retains media access tokens for an entire maximum-sized provider page;
older tokens expire or are evicted first. Downloads remain one
explicitly chosen file at a time. No text/ZIP import or bulk gallery download is
added. Installed CSV completion remains available on these new engines.

## Remembered results and thumbnails

The server keeps successful provider pages of recent searches in memory (at
most 48 MB, before blacklist, Ignore and other local filters), so the next page
and pages of a filtered search do not ask the site for the same posts again.
Page 1 asks the site again once the search is two minutes old; later pages use
it until 15 minutes after its last use, at most an hour. **Refresh results**, submitting the same search again
and reloading the page always ask the site, although Pawchive's own 90-second
cache still applies. Credentials and other source settings are part of the
key. Errors, account favorites and follow checks are not remembered.

A filtered page (`fill=1`) reads at most 32 site pages or about 8 seconds per
request. If it is not full by then, the response has `scan` with the next site
page, the posts kept so far and the site requests used. Sending
`scan=<page>.<eligible>` returns the posts that follow. The browser continues
by itself for about 64 site requests (8 for X and Nitter), then shows **Keep looking**.

Media keys stay the same for the same post until the server restarts, and
thumbnails may be kept by the browser for an hour. Samples, animated previews
and originals are still never stored.

## Display, downloads and inspection

**Media type** selects All media, Images or Videos. Changing it returns to page
one. The server filters posts before filling the page, including when some
matching posts are on a later provider page. When `file_ext` is absent, an
adapter may read the original URL extension without downloading it. GIF and
APNG are Images; unknown formats appear under All media. **Show thumbnails**
controls grid image loading; inspecting a post remains an explicit preview
action.
These controls, per-source pages and inspection persist through refresh/back.
Autocomplete mode and thumbnail visibility are local browser preferences.
In **Booru settings**, enable **Pawchive: hide posts without previews** to
omit posts from the current Pawchive page when no thumbnail is listed or
all tried thumbnails fail to load. The browser tries available attachment
thumbnails before hiding a post. This preference is off by default and
does not change provider pagination. Use **Refresh previews** to retry or
turn the switch off to see previewless posts. A direct inspector link can
still open a hidden post.
The filter icons stay available on desktop and mobile. **Show thumbnails** and
**Show ignored posts** are grouped as native Stash switches. Changing **Show
ignored posts** returns to page one and closes inspection because the server
rebuilds the set of visible posts before paging. Sources and settings
checkboxes use the same switch style; card selection uses Stash's card checkbox.

**Posts per source page** defaults to 24 and supports up to 250 displayed
posts. Changing it resets source pages and closes inspection; its `limit` URL
parameter survives refresh and Back. The server fills the page from bounded
provider batches after applying media type, AI tag, blacklist and ignored
post filters. A page can contain fewer posts if the source runs out. If the
scan limit prevents reaching the page, try an earlier page or narrow the search.

Each card exposes a **Download** icon (saved default folder/converter preference)
and **Choose download folder** icon (choose an existing library folder). These use the same native Jobs,
checksums, import and converter flow as the inspector. Changes saved in download
settings refresh mounted card preferences, including when an older request ends
late. Cards and the inspector share newly queued job identity. Downloading remains
an explicit action, separate from manual review marks.

If native import fails after a single-file download is saved, retry can use
the saved original without fetching it again. The source, selected folder,
filename settings, and file checksum must still match. The download status
shows the retained path even if the scan needs another retry.

**Flash originals (.swf)** appear with an SWF label. Choose **Prepare SWF
download**, then **Download SWF original** when the job is ready. The original
goes to your computer without conversion or a library import. StashBooru
does not play Flash; open the downloaded file in a local emulator such as
[Ruffle](https://ruffle.rs/downloads). The same download size and provider
checks apply. An SWF without a still thumbnail can be hidden by the optional
Pawchive filter.

Inspect a post to use **Previous/Next preview** or the Left/Right arrow keys within
that source's currently loaded page. Ignored posts are skipped unless shown;
navigation stops at page boundaries. Up/Down move the highlighted media file
(Shift+Up/Down still work). **E** starts the same guarded default library
download for the highlighted file; **Q** marks the current post ignored and
moves straight to the next post (or the previous one, or closes at the end),
so ignored posts disappear at once. Keys do not repeat download/ignore writes
when held, and text fields, nested folder dialogs and native video controls
keep their normal keyboard behavior.

For MP4/WebM videos and GIF/APNG images, **Play animated preview** explicitly loads
the original through the protected preview route, up to 24 MiB. Video starts muted
with native playback/seek controls. Stop, navigate or close to release playback.
Large or unsupported formats retain their static preview and remote/download
options. Browsing thumbnails does not prefetch animated originals.

Query, selected sources, per-source page and inspected post identity are in the
URL, supporting refresh/back navigation. This is a live listing, not a persistent
snapshot: new/changed remote posts can shift page boundaries. Results are grouped
by source, de-duplicated by post ID within each returned page, and retain distinct
source/post identity across providers. There is no cross-source or cross-page
deduplication yet. Totals are unknown except for provider-reported Philomena
and Shimmie counts; these are not verified snapshot totals. Numbered browsing ends at page
750; narrow the query to continue.

### Archive-contained media (ZIP/CBZ/7z/RAR)

Pawchive/Kemono ZIP, CBZ, 7z, RAR and CBR attachments are included in the post inspector.
The server downloads the archive only when its media section is viewed, validates
its archive structure and source URL, then exposes supported image and video entries
as a lazy-scrolling gallery. QuickTime `.mov` members are offered as video (served as MP4 so browsers play them). Entries are streamed to the browser only after
media signature validation and are never extracted to the server filesystem.

**Limits:** 256 MiB per archive by default (configurable 16–512 MiB in Downloads and autocomplete), 512 entries examined, 128 eligible
media entries per archive, 256 MiB decompressed per entry by default (same configurable limit), bounded ZIP compression
ratio, total selectable 7z decoded bytes and total RAR decoded bytes of up to four times the configured limit, and at most four cached archives for five minutes. The 7z reader is pure Go (no external executable) and limits encoded headers to 2 MiB; encrypted, split-volume, invalid, or unsupported-codec archives fail without extracting to disk. The RAR reader (RAR 1.5 to 5, including solid archives) is also pure Go ([rardecode](https://github.com/nwaples/rardecode), BSD-2-Clause; no `unrar` executable) and caps a solid archive's dictionary at 64 MiB; password-protected entries are skipped (an archive with nothing else says it is password-protected), and archives with encrypted file names or split volumes fail. Unsafe paths, symlinks,
unsupported formats and nested archives are not opened; the inspector reports
skipped entries. If an archive is too large, corrupt or password-protected,
open the remote post instead. Archive contents
can be saved individually using **Download to Stash** or **Download to…**. Each extracted media file has its own download job, native scan and optional converter settings.

### Posts with multiple media files

The post inspector displays every supported file in a **vertical media stream**,
rather than the old `Media file` dropdown (`btn-secondary form-control`).
Each media entry has its own preview, format, resolution, hash when supplied,
and download controls. Only one entry is expanded at a time (the first when
the post opens); the others are one-line rows that mount no preview until
chosen, and moving the highlight expands the next one. The convert toggle is
the icon button beside **Download to…**. As you scroll the modal, more entries are mounted
three at a time; previews stay lazy and animated/video playback remains
on-demand. The stream stops at the supported media files the provider already
returned; it does not crawl additional posts or invent unavailable attachments.

**E** downloads the focused attachment even if focusing it scrolls
while part of the previous file remains visible. With focus elsewhere in the
preview, E uses the file nearest its top. The other existing post-navigation/
ignore shortcuts are unchanged. Switching posts
resets to the first media file and releases preview playback. The media list
uses the modal's scroll area on desktop and mobile, with metadata/tags below
the list. Missing or unsupported previews keep their individual fallback and
download/open options.

Preview bytes use a bounded same-origin media route backed by server-owned
search keys, validated provider/CDN hosts and public DNS. Missing, expired,
blocked or unsupported previews have a fallback message and remote link.
Originals are never substituted for missing thumbnails. See
[thumbnail limits](booru-downloads-autocomplete.md#refresh-and-preview-recovery).
Dimensions, byte size, rating and MD5 are provider metadata; unknown
fields stay unknown. A preview is not proof of full-file identity or quality.
Flat tag APIs are labelled **category not supplied**, rather than classifying
every tag as general or guessing Artist/Character/Copyright identity.

## Built-in sources and engine support

All engines except the token and X login ones also accept site cookies.

| Engine | Presets | Credentials supported by this browser |
| --- | --- | --- |
| Danbooru | Danbooru, Safebooru (Danbooru) | Optional login + API key using HTTP Basic. |
| Gelbooru JSON DAPI | Gelbooru, Safebooru, Rule34 | API key + user ID in the server's API request. A provider can require these even for searches. |
| Moebooru | Yande.re, Konachan | Anonymous search only; legacy password-hash login is not implemented. |
| e621 | e621, e926 | Optional login + API key using HTTP Basic; current v2 and legacy response layouts are understood. |
| Philomena | Derpibooru | Optional API key; the source's content filters still apply. |
| Shimmie XML | Paheal | Anonymous API. |
| Pixiv App API | Pixiv | OAuth access token; no automatic refresh/login. |
| Pawchive | Pawchive | Anonymous API; optional file-host session cookie value. |
| Kemono | Kemono | Anonymous API. |
| X API v2 | Twitter / X | Single posts need nothing; accounts and searches need your own bearer token with X API credits; no sign-in to X. |
| Nitter RSS (experimental) | Your Nitter server | No key; the Nitter server needs its own X accounts. |
| X web GraphQL (experimental) | Twitter / X with your login cookies | `auth_token` and `ct0` cookies in API key; unofficial, account-lock risk. |

These are API adapters and presets, not a claim of complete Grabber site/login
parity. Szurubooru, Sankaku, HTML scraping, executable source plugins and
password login are not implemented. Compatible instances of
the engines above can be added in **Settings**. More engines
need their own documented adapter and the same acceptance checks.

## Source settings

Open **Settings** in the browser header (`/booru/settings`). The browser Back
button returns to the posts/query/page that opened settings, including after a
settings refresh. **Back to posts** also works when settings was opened directly.
The existing application entry is **Settings → Metadata Providers
→ Booru sources**. This settings page combines source/API credentials, downloads, converter preferences
and optional CSV autocomplete databases. Saved server settings apply to everyone
using this server.

- **Edit** a preset to add credentials, change its CDN hosts or disable it. Use the
  username + API key for Danbooru/e621, user ID + API key for Gelbooru JSON DAPI,
  or API key alone for Philomena. Moebooru remains anonymous.
- **Add custom booru**: choose a stable source ID, display name, supported API
  engine and public HTTPS site URL. Include an installation path if needed. Add
  separate image/CDN hostnames when previews live outside the site host. Choosing
  an engine means the site must implement that engine's supported API.
- A blank API key keeps the saved key. **Remove saved credentials on save** clears
  the key and account fields. Saved keys never return to the browser. When the URL
  or engine changes, re-enter or explicitly remove the existing key so it cannot
  silently move to another host.
- **Site cookies** are available for every engine except Pixiv, the X API and
  X login cookies. Paste a `Cookie` header or a `cookies.txt` export (only
  current cookies for the site are kept; 8 KiB at most). They are saved as
  `cookies` in `booru-browser.json` and sent over HTTPS to the source's exact
  host only (for Rule34: `rule34.xxx` and its `www` and `api` hosts), never to
  image servers on a subdomain or in `mediaHosts`. Leaving the box blank keeps the
  saved cookies, **Remove saved cookies on save** deletes them, and changing
  the URL or engine requires one or the other. They are never returned. An
  expired session can look like signed-out results instead of an error, and
  `cf_clearance` usually does not work. Versions before 1.70.0 reject a file
  that contains `cookies`.
- **Tag blacklist for this booru** accepts space-separated tags such as
  `tag1 tag2 tag3` (up to 256 entries, each at most 256 UTF-8 bytes).
  Use underscores for multiword tags (`long_hair`). Saved legacy tag names
  containing spaces display with underscores. Matches ignore case and treat
  spaces and underscores as equivalent. Matching posts, including posts with matching
  tags on their attachments, are omitted from searches and account favorites
  for that source only. The server filters before issuing preview keys, so the
  blocked posts do not appear in the grid, preview navigation or page tags.
  The server assembles visible result pages after applying the blacklist.
  The skip count describes posts excluded while loading the results; those
  posts may come from several provider pages. Source settings and the
  blacklist are shared by all users of the server. The **Hide blacklisted
  posts** icon is enabled by default. Click it to temporarily show
  blacklisted posts in searches or account favorites, and click again to
  hide them. Changing it returns to page one and closes inspection. This
  state is stored in the search URL (`blacklist=show`) and does not change
  the saved tag list.
- **Enable this source** controls availability in searches. Disabled definitions
  remain editable. Custom sources can be removed; presets can be reset, removing
  their overrides and saved credentials. IDs cannot be renamed in the editor.
- **Save source** persists immediately without restarting StashBooru. The browser's
  source list and current searches refresh after a save. **Reload saved sources**
  discards the current editor draft. A stale editor gets a conflict error rather
  than overwriting another tab or an external file edit.

Search and source selection stay in the top toolbar; categorized page tags
and source help remain in the left sidebar, with thumbnails on the right. On narrow screens controls stack above
a two-column grid and page tags expand with **Show page tags**. Category labels
accompany category colors. Counts cover only the selected source's loaded page,
with up to 20 tags per category; these are not provider-wide related-tag counts.
Selecting a tag prepares a query; press **Search** to run it. Independent source
paging, inspection URLs and raw provider syntax retain their previous behavior.
These definitions configure the remote browser; the existing local-media MD5
lookup provider list is unchanged.

## Server configuration file

The optional **`booru-browser.json` beside `config.yml`** contains an array of
source overrides/additions. Missing file means the fourteen presets. A complete entry
with an existing ID replaces that preset; an ID-only disabled entry removes it.
Custom source IDs are stable lowercase letters/digits/underscores/hyphens, up to
64 characters. Keep IDs stable for bookmarks and future review/follow records.
Use a new ID when switching to a different provider instance; do not repurpose
another site's identity.

Example (replace placeholders with your own values):

```json
[
  {
    "id": "gelbooru",
    "name": "Gelbooru",
    "engine": "gelbooru",
    "url": "https://gelbooru.com",
    "apiKey": "YOUR_API_KEY",
    "userID": "YOUR_USER_ID",
    "blacklistTags": ["unwanted_tag", "another tag"]
  },
  { "id": "rule34", "disabled": true },
  {
    "id": "my-board",
    "name": "My compatible Danbooru",
    "engine": "danbooru",
    "url": "https://board.example.org",
    "mediaHosts": ["cdn.example.org"],
    "login": "YOUR_LOGIN",
    "apiKey": "YOUR_API_KEY"
  }
]
```

The settings UI writes this same file with atomic replacement and owner-only
permissions (`0600` on Unix). Keys remain plaintext server configuration. Protect
its filesystem and backups like other server secrets; do not commit live keys.
Manual file edits remain supported.
Source/configuration errors are redacted in HTTP responses. The source-list API
returns only public fields and whether credentials are configured. API keys are
never returned to the web UI or put into its search/remote-post URLs. Newly
entered keys travel only in the JSON settings request body. Configuration
is re-read for new requests; replace the file atomically to avoid partial reads.
Invalid configuration fails visibly rather than silently enabling a different
source; repair malformed files on the server before editing in the UI. Settings
are limited to 1 MiB and 64 overrides, with up to 64 image hosts per source. A definition is configuration, not arbitrary executable Grabber code.

Sources must use public HTTPS and port 443, without URL credentials, query or
fragment. Optional path prefixes are preserved. Preview hosts are restricted to
the source hostname/subdomains and explicit `mediaHosts`/their subdomains.
Built-ins declare their required shared CDNs. Private/loopback/link-local/reserved
API destinations and mixed public/private DNS responses are rejected; validated
public addresses are pinned when connecting. Redirects are not followed and
credentials are not forwarded to another host. **Local/private booru instances
and environment HTTP proxies are not supported by this first transport.**

Each API request has a 20-second overall budget, a 15-second HTTP timeout and an
8 MiB response bound. Shared limits permit four active requests globally and one
request at a time per host, spaced by at least a second. A valid `Retry-After`
pauses requests to that host for up to an hour. There are no automatic retries;
the UI reports the failure/pause. Individual provider batches are capped at
50 posts and bounded tag counts/lengths; a provider may impose stricter
limits. A filled browser result can contain up to 250 posts, assembled from
at most 32 provider batches. API requests without filled paging retain the
1–50 post limit.

## Validation and references

Adapter tests cover all five families, numeric/string IDs, current/legacy e621,
unknown tags/metadata, paging, hostile URLs, DNS destinations, credentials,
redirects, throttling, cancellation and response bounds. Route tests cover public
source configuration/redaction, credential retention/removal, preset/custom
lifecycle, concurrent stale edits, atomic write failure and cross-site writes.
The browser fixture covers desktop/mobile settings, custom sources, credential
clearing, conflict recovery, disabling/removal, page tags, search, partial failure/retry, independent paging, URL inspection,
refresh/back, stale requests, cancellation, cleanup and page overflow with
synthetic media and mocked transports.

Run the mounted fixture from `ui/v2.5` with an installed Playwright module:

```sh
PLAYWRIGHT_MODULE=/path/to/playwright/index.mjs \
CHROMIUM_EXECUTABLE=/path/to/chromium \
node tests/browser/booru-browser.mjs
```

The dedicated **Booru browser** PR workflow runs it on Ubuntu with isolated,
pinned Playwright tooling. No provider credentials or live remote images are used
in CI. See the [progress ledger](implementation-progress.md) for actual checks and
live-provider limitations; fixtures alone do not prove current provider access.

Primary references checked for this package:

- [Grabber site definitions](https://www.bionus.org/imgbrd-grabber/docs/sites/index.html)
  and [engine/source contracts](https://www.bionus.org/imgbrd-grabber/docs/sites/source.html):
  the architectural reference; no Grabber engine implementation is bundled.
- [Gelbooru API wiki](https://gelbooru.com/index.php?page=wiki&s=view&id=18780):
  JSON DAPI search, paging and possible authentication/throttling.
- [Danbooru posts controller](https://github.com/danbooru/danbooru/blob/master/app/controllers/posts_controller.rb),
  [Moebooru post controller](https://github.com/moebooru/moebooru/blob/master/app/controllers/post_controller.rb),
  [e621 posts controller](https://github.com/e621ng/e621ng/blob/master/app/controllers/posts_controller.rb)
  and [Philomena OpenAPI](https://github.com/philomena-dev/philomena/blob/master/openapi.yaml).
- [Grabber's maintained API adapter definitions](https://github.com/Bionus/imgbrd-grabber/tree/master/src/sites)
  provide additional current wire-format compatibility evidence where public
  provider documentation is incomplete. Compatibility is independently implemented
  and tested here; it does not establish support for all their login mechanisms.

Settings use the normal application authentication. `GET /booru-browser/settings`
returns redacted definitions and a revision; `POST` to the same route requires
JSON, that revision, `action` (`save`, `remove`, `reset`) and a `source` definition.
`clearAPIKey` deliberately removes credentials. Stale revisions return 409;
cross-origin browser writes are rejected.

## Design reference

The integrated sidebar, search chips, card actions and live completion approach
use [Codename-11/Stash-Downloader's Stash Browser](https://github.com/Codename-11/Stash-Downloader)
as a reference, adapted to native StashBooru React/Go components. Its copyright
and [MIT license notice](third-party/stash-browser-MIT.txt) are retained. A separate
plugin installation or Python proxy is not required for this browser.

### Artist directory API

`GET /booru-browser/creators?source=<id>&instance=<instance>&q=<name>&page=1`
returns up to 50 matching name/service/ID records per page for a configured Pawchive
or Kemono source. It rechecks source identity after the request. The public provider
directory is bounded to 64 MiB / 500,000 rows, with two indexes cached for ten minutes;
concurrent loads of the same source share a request. Normal public-DNS, redirect,
rate-limit and cancellation rules apply. Invalid records are omitted. No account
favorites or automatic downloads are created by artist lookup.


## Pawchive posts containing external shared media

When a Pawchive search returns a post with a public Dropbox or MEGA URL in
its `content` or `description`, StashBooru detects it automatically. A
link icon/count appears on the post card; open the existing post inspector to
see **Linked media** alongside its ordinary Pawchive attachments.

- Public Dropbox individual image/video shares (`/s/` and `/scl/fi/`)
  may be previewed and imported with **Download to Stash**.
- Public Dropbox folder shares (`/sh/` and `/scl/fo/`) are handled as
  bounded ZIP archives; choose individual supported media entries using the
  existing archive viewer. Oversized folders cannot be inspected.
- Public MEGA single-file shares (`/file/ID#key` or `/#!ID!key`) appear
  as linked media without an automatic preview. An explicit download is
  fetched and decrypted by StashBooru itself (since 1.63.1; nothing extra to
  install), and is checked against MEGA's file MAC. MEGA folder links are **detected but not downloaded or
  enumerated** yet, and are identified as unsupported in the inspector.

Discovery scans only the existing bounded public Pawchive API response: no
extra crawler, provider lookups, or background transfers. At most 16 recognized
shared media links are exposed per post, and no more than 200 attachments are
ever returned. Shared-file keys and Dropbox access parameters remain solely
in short-lived server-owned download snapshots, not in saved search URLs,
bookmarks, or public JSON. Each shared-file transfer is subject to the
existing MIME/content verification, maximum file size, job cancellation and
native import/optional conversion. There is no automatic download or bulk
import, and passwords/private shares are not bypassed.

The URL must be included in the post's API-visible text; links hidden inside
scripts, link shorteners, or third-party web pages are not followed.


## Pawchive post-detail shared media discovery (November 2026)

Pawchive search-result pages sometimes omit a post's HTML content or embedded
links. The Booru Browser now fetches the **full public post detail** only when
the post inspector opens, using the server-validated identity already associated
with that result. No arbitrary external URLs or new per-search crawler requests
are accepted. When full detail is unavailable, the original search result and
its existing media remain visible with a warning.

Linked Dropbox images/videos use the existing preview and Download to Stash
controls. Dropbox shared folders use the bounded ZIP archive inspector. MEGA
single-file shares are downloaded and decrypted by StashBooru itself (since
1.63.1; before that they needed `megatools` on the server). MEGA
folder links are now visible as explicit **Linked media** items with an
**Open on MEGA** action for provider thumbnails and downloads; StashBooru
cannot enumerate/decrypt or natively download individual files inside a
MEGA folder yet. An existing Pawchive cover thumbnail is labeled as a
cover, not misrepresented as a preview of folder contents.

External shares are opened with a click on a short-lived server-issued link
token; the full MEGA decryption key and Dropbox access parameters never appear
in normal post/search JSON. The user sees the actual share URL only after
choosing to navigate to the external provider.

Regression fixture: a search-list entry with identity
`patreon/3295915/post/174460964` and no links becomes a detail response
with public share links. This is a synthetic response to test missing-list
content; it is not a claim that the live Pawchive page has been fetched or
that the real link's files are available. Pawchive Cloudflare restrictions
may prevent this server-side detail fetch on some installations.
