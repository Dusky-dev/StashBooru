# StashBooru 1.27.0

Web UI and server: media uploads leave Experimental and the converter gains an
explicit Revert and convert choice.
The native app is unchanged apart from its version number. There is no
database migration.

## Changed

- **Media uploads are no longer experimental.** Their settings moved to
  Settings › Library › Media uploads, so Advanced mode is no longer needed to
  find them. If you had uploads turned on, they stay on; new installs start
  with them off.
- **Revert and convert.** When every selected file was converted before, the
  converter shows **Revert and convert** beside **Revert**: each file goes back
  to its original while that is still in the restore cache, then is converted
  with the chosen settings. For a mixed selection, use the **Also revert and
  convert files that were converted before** checkbox.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Checked with unit tests and mounted browser tests on synthetic data. Real
conversions were not tried.
