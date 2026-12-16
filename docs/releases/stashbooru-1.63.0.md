# StashBooru 1.63.0

The EVA02 and Camie tagger models can be installed at half size.

## Added

- **Half-size AI models (optional).** Settings > Processing > Similarity and
  AI tagging has a "Model size" choice for EVA02 and for Camie Tagger v2.
  Full-size stays the default. Half-size (fp16) uses about half the disk
  space and memory and gives practically the same results, but takes a
  little longer per image. Measured on 4 CPU cores:

  | Model  | Full-size | Half-size | Time per image (full → half) |
  |--------|-----------|-----------|------------------------------|
  | EVA02  | 1.26 GB   | 0.65 GB   | 1.38 s → 1.62 s              |
  | Camie  | 0.79 GB   | 0.39 GB   | 0.41 s → 0.53 s              |

  EVA02 embeddings from both sizes match, so saved Find similar results stay
  valid when you switch. Camie proposed 99.8% of the same tags.
- **Switching sizes.** Pick the other size and press "Switch to …". The new
  file downloads first; the old one is deleted only once the new one is
  verified, so a failed download leaves the working model in place.
- **Remote worker.** Camie's size is chosen from the settings page as above.
  For EVA02, start the worker with `--download-model --model-size half`.

Docker: local EVA02 and Camie still need the `-full` image.
