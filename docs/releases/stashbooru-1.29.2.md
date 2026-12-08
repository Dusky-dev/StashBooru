# StashBooru 1.29.2

Web UI and server: brings in the latest upstream Stash changes.
The native app is unchanged apart from its version number. The database is
upgraded to schema 106 on first start; a backup is made first as usual.

## Changed

- **Stash-Box fingerprint submission:** fingerprints queued in the Video
  tagger are kept in the database instead of the UI settings, and are
  submitted as a background task that appears in the task queue. An existing
  queue is moved over during the upgrade (the config file is backed up first).
- **Job progress bars** add up correctly again.
- **Stash-Box rate limit** is shared by all requests to the same endpoint.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Checked with Go integration tests (including upgrades to schema 106) and UI
unit tests on synthetic data. Submitting fingerprints to a real Stash-Box was
not tried.
