# StashBooru 1.32.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Added

- **Twitter / X single posts without a token.** Searching `id:123`, or
  pasting a post's x.com or twitter.com link, reads that one post's images
  and videos from X's public post data (the data X's embeds use), with no
  bearer token. `@handle`, `user:123` and word searches still need a token
  with X API credits; without one the browser says so instead of failing.
- **Tag categories without a tag list.** Yande.re and Konachan send each
  page's tag types with the posts, so their tags arrive as Artists,
  Characters, Copyrights and general Tags with no list and no extra request.
  Gelbooru.com asks its tag API while browsing once its API key and user ID
  are saved (one request per page, at most 100 names, 5-second limit,
  cached), which makes a keyed page about a second slower. It also
  downloads the public DeepGHS Gelbooru tag list (about 0.7 MB) the first
  time a search leaves tags uncategorised, as Rule34 already did.

## Fixed

- **X errors say why.** A refused X request shows X's own reason: credits
  used up, developer app not allowed, protected account, missing post or
  rate limit. A rate limit waits for X's reset time even without a
  Retry-After header. `@handle` lookups are cached, so paging an account
  does not pay for the handle again.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Token-free X posts and Yande.re/Konachan categories were read live on
2026-12-10. X API errors and Gelbooru's live tag lookup are covered by
fixtures only: no X token or Gelbooru key was available. Safebooru.org tags
stay uncategorised: its tag API ignores name lists and no public list exists.
