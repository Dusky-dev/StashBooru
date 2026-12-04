# StashBooru 1.27.1

Web UI and server: brings in the latest upstream Stash changes.
The native app is unchanged apart from its version number. There is no
database migration.

## Changed

- **Video player** updated from VideoJS 7 to 8.
- **Stash-Box:** requests respect its rate limit again, and MD5 fingerprints
  are no longer sent.
- **Built-in Freeones scraper removed** upstream. Install it from a scraper
  source if you still use it.
- The server now builds with Go 1.27.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Checked with Go integration tests, UI unit tests and the CI browser suites,
including the video player suites, on synthetic data. Real-media playback was
not tried.
