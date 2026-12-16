# StashBooru 1.62.0

Scan and Generate can make visual embeddings for Find similar.

## Added

- **Generate visual embeddings during Scan.** Settings > Tasks > Scan has a
  "Generate visual embeddings" option right after "Generate image
  perceptual hashes". New and changed Images get an embedding as they are
  scanned.
- **Visual embeddings in Generate.** The Generate task and the Generate
  dialog have the same option next to "Image perceptual hashes". It embeds
  every Image whose embedding is missing or out of date; "Overwrite
  existing files" embeds them all again.
- **Same model as Find similar.** Both use the EVA02 model or the remote
  worker set up in Settings > Processing > Similarity and AI tagging. If
  the model isn't installed, the remote worker is down, or the slim Docker
  image has no AI runtime, the task logs one warning saying why, skips the
  embeddings and does everything else.

