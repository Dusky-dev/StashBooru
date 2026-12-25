# StashBooru 1.73.1

- **Renaming a file to another file's name no longer mixes up their details.** If you
  delete `1.png` and rename `2.png` to `1.png`, swap two names or renumber a folder,
  a scan now keeps each picture's own tags and ratings. This also works for videos
  and ZIP galleries.
- The entry of a file that was replaced stays, with "(replaced …)" in its file name,
  until you remove missing files.
- If you rename an edited copy over the original, and a scan had already added the
  copy to your library, the picture now shows the copy's details. The original's
  tags stay on its "(replaced …)" entry, so copy them over before you clean.
- Files whose details were already mixed up by an earlier scan are not repaired.

There is no database migration.
