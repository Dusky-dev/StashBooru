# StashBooru 1.29.3

Web UI only. The native app is unchanged apart from its version number.
There is no database migration.

## Changed

- **Settings › Processing › Worker:** "Enable remote worker" and "Fall back
  to local processing" are switch rows like the rest of Settings. They still
  apply when you click **Save worker**.
- **Similarity and tagging** starts with the **Review similar images** link;
  the sentence that repeated the group description is gone.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Checked with UI unit tests and the Settings browser suites on synthetic data.
Conversion and Upscaling settings are unchanged.
