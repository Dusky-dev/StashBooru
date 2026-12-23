# StashBooru 1.69.1

Fixes to the re-downloaded duplicates cleanup added in 1.69.0.

- A pair is not offered, and nothing is deleted from it, if the image being
  kept has changed on disk since it was converted.
- Download records moved to the kept image now name that image, so filename
  migration can still verify and rename it.
- The check reads the library in one pass.
