# StashBooru 1.69.0

A one-time cleanup for downloads that were saved twice.

## New

- **Remove re-downloaded duplicates.** Before 1.63.4, a change on Pawchive
  made posts you had already downloaded look new, so they were saved,
  imported and converted a second time (for example
  `name.converted-2eb18486.jxl` next to `name.converted-36ffd146.jxl`). The
  Booru browser now finds these pairs from the conversion history: Booru
  downloads converted from the same original file on the same site. It opens
  a review dialog once while pairs exist (or use "Review re-downloaded
  duplicates" in the Booru browser settings).

  For each pair the older image is kept, since ratings, galleries and edits
  are most likely on it. Tags, characters, artists, copyrights, galleries and
  links that only the newer copy has are added to it, along with its rating,
  title, details, date, studio, photographer, code and custom fields where
  the kept image has none, and the higher O count. A copy whose file was
  changed on disk since it was converted is never offered or removed. The download record moves to the kept image, so the post stays
  marked as downloaded. The newer image and its file are then deleted the
  same way as deleting an image in Stash, so they go to the Trash when it is
  on. Nothing is removed until you confirm.

  The same file saved from two different posts is listed too, but not
  selected. Manual conversions, upscales and videos are never included.
