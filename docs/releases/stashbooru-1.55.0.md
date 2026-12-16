# StashBooru 1.55.0

The related-content index takes a quarter of the space and no longer grows
when images are indexed again.

## Changed

- **Smaller related-content index.** EVA02 embeddings are now stored as 8-bit
  numbers instead of 32-bit ones: about 1 KB per image instead of 4 KB
  (roughly 410 MB down to 108 MB for 100,000 images). Existing embeddings are
  converted during the database upgrade, so nothing needs to be indexed
  again. "More like this" and similarity sorting give practically the same
  results: in tests, 99.9% of each image's 10 closest matches stayed the same.

## Fixed

- **Re-indexing no longer grows the database.** Each time an image was
  indexed again, its old embedding stayed in the database as dead space. The
  index task now gives that space back when it finishes. The upgrade also
  removes space left by earlier re-indexing.

The database upgrade makes a backup first, as usual. The file itself only
gets smaller after Tasks → Optimise database; until then, SQLite reuses the
freed space for new data. Going back to an older version needs that backup.
