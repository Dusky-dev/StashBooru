# StashBooru 1.69.1

Fixes to the re-downloaded duplicates cleanup added in 1.69.0.

- A pair is not offered, and nothing is deleted from it, if the image being
  kept has changed on disk since it was converted.
- Download records moved to the kept image now name that image, so filename
  migration can still verify and rename it.
- The check reads the library in one pass.

## Upgrading from 1.63.0

This is the first release since 1.63.0, so it also includes everything from
1.63.1 to 1.69.0. Each version's full notes are in `docs/releases/`. There is
no database migration.

### New

- **Search tabs** in the Booru browser, each with its own search, page,
  filters and scroll position. (1.67.0)
- **Artists page** for Pawchive and Kemono, a slop filter that hides artists
  with few favorites, and favorite counts on post cards. "Hide AI-generated
  posts" now covers these two sites as well. (1.68.0)
- **Retry in tag format.** An empty search typed with spaces or commas is
  tried again in the site's tag format. (1.65.0)
- **Turn conversion off** with a switch in Settings › Processing › Media
  converter. It is on by default. (1.66.0)
- The Media converter and Upscale images dialogs **show their job queue**
  inline. (1.64.0)
- **Remove re-downloaded duplicates**: a one-time review of downloads that
  were saved twice. Nothing is removed until you confirm. (1.69.0, 1.69.1)

### Changed

- MEGA file downloads no longer need `megatools`. (1.63.1)
- Wall view shows only the images; the post controls appear on hover, and
  touch screens keep the selection checkbox. (1.63.3, 1.68.1)

### Fixed

- Artists can be linked to Pawchive and Kemono creators by creator tag.
  (1.63.2)
- Pawchive posts you already downloaded are no longer downloaded again.
  (1.63.4)

### Known limits

- On a touchscreen laptop with a mouse, touch can't start a selection in
  Wall view. Hover a post with the mouse to get its checkbox.
- If removing a duplicate stops partway, that post's download record can
  point at the kept image while the newer copy stays. No files are lost.
