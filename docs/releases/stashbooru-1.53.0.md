# StashBooru 1.53.0

Caches and AI models can no longer quietly fill the disk.

## Changed

- **Restore copies and Trash share 20 GiB by default.** Until you save your
  own sizes in Settings → System → Cache sizes, conversion restore copies and
  upscaling restore copies get 5 GiB each and Trash gets the other 10 GiB.
  Before, each could grow to 20 GiB (60 GiB in all). The oldest restore
  copies and Trash items are removed first when a cache is full, the next
  time that cache is trimmed. Saving a main size of 0 turns the shared size
  off; each restore cache's own limit now defaults to 5 GiB.

## Added

- **Delete EVA02 model** (Settings → Processing → Related-content index →
  EVA02 model details) removes the 1.3 GB model and its tag list from this
  server. Saved embeddings stay. A duplicate copy of the model left in the
  older cache folder next to config.yml is removed automatically.
