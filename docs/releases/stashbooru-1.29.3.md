# StashBooru 1.29.3

Web UI only. The native app is unchanged apart from its version number.
There is no database migration.

## Changed

- **Settings › Processing** uses the same row layout as the rest of
  Settings in all four groups (Worker, Similarity and tagging, Conversion,
  Upscaling): name and help on the left, control on the right, a divider
  between rows; fields stack on phones. On/off options are switch rows that
  also toggle from their name. Explanations open from a **?** button beside
  each name, as in Interface and System; status, warnings and errors stay
  visible. Lists (format rules, MD5 sites) stay full
  width. Each section still saves with its own Save button; Worker says so
  beside it.
- **Similarity and tagging** starts with the **Review similar images** link;
  the sentence that repeated the group description is gone.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Layout only: no setting, default or save behaviour changed. Checked with UI
unit tests and the Settings browser suites on synthetic data.
