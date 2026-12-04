# StashBooru 1.27.0

Web UI and server: media uploads leave Experimental, the converter gains an
explicit Revert and convert choice, and Images get a More like this shortcut.
The native app is unchanged apart from its version number. There is no
database migration.

## Changed

- **Media uploads are no longer experimental.** Their settings moved to
  Settings › Library › Media uploads, so Advanced mode is no longer needed to
  find them. Uploads stay off until you turn them on.
- **Revert and convert.** When every selected file was converted before, the
  converter shows **Revert and convert** beside **Revert**: each file goes back
  to its original while that is still in the restore cache, then is converted
  with the chosen settings. For a mixed selection, use the **Also revert and
  convert files that were converted before** checkbox.
- **More like this.** An Image's **⋮** menu has **More like this**, which lists
  Images that look alike by their EVA02 embeddings. It uses only Images
  already indexed in Settings › Processing › Similarity and AI tagging and
  never downloads or runs the model on its own.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Checked with unit tests and mounted browser tests on synthetic data. Real
conversions and More like this on a real indexed library were not tried.
