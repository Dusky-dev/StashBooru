# StashBooru 1.63.4

One download fix.

## Fixed

- **Pawchive no longer downloads posts again.** In December 2026 Pawchive
  added a storage digit to its file paths (`/2f4/be/<hash>.png` instead of
  `/f4/be/<hash>.png`; the old address still redirects to the same file).
  StashBooru recognises an earlier download by the file's address and, for
  posts with several files, by an ID built from the path, so every old post
  looked new. Downloading it saved the original again under the same name and
  converted it again, leaving a second file such as
  `name.converted-2eb18486.jxl` next to the first
  `name.converted-36ffd146.jxl`. Pawchive file addresses are now compared in
  the old layout, so earlier downloads, and files downloaded while the bug was
  present, are recognised and not downloaded again. Duplicates that were
  already created stay in your library until you remove them.
