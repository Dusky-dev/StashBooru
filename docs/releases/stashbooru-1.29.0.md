# StashBooru 1.29.0

Web UI and server: an experimental Stacking tab on the Duplicates page.
The native app is unchanged apart from its version number. There is no
database migration.

## Added

- **Stacking tab (experimental).** Turn it on in Settings › Experimental; a
  **Stacking** tab then appears beside Duplicates on the Duplicates page. It
  lists similar Images (by pHash or EVA02) as groups to stack:
  - Images already in a stack are marked, and each existing stack offers
    **Add included Images to this stack**. When a group touches several
    stacks you choose which one; stacks are never merged here.
  - **Create stack from included** opens the usual stack editor, where you
    pick the representative.
  - Groups whose Images are already one stack are not shown. EVA02 groups are
    sorted by similarity.
  - **Not a stack** hides a group until the next search.
  - The tab has no delete controls.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Checked with Go tests, mounted browser tests and a real server: creating a
stack, adding to an existing one and hiding a finished group, on synthetic
Images with set pHashes. EVA02 grouping on real photos was not tried.
