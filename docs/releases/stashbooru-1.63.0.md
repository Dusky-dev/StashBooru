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

## Upgrading from 1.50.7

This is the first release since 1.50.7, so it also includes everything from
1.51.0 to 1.62.0. Each version's full notes are in `docs/releases/`.

### Before you upgrade

- **Docker users of EVA02 or Camie: switch to a `-full` tag** (`latest-full`
  or `1.63.0-full`). Since 1.57.0 the default tags leave out numpy and
  onnxruntime, so the local related-content index and the Camie tagger
  don't work in them.
- **Docker users of CPU-only waifu2x upscaling** need `mesa-vulkan-swrast`
  added in a derived image (see `docker/production/README.md`). GPU waifu2x,
  SeedVR2 and the media converter are not affected. (1.51.0)
- **The database upgrades to schema 110** automatically on start, and
  existing EVA02 embeddings are converted to the smaller format during that
  upgrade. Nothing needs to be indexed again. (1.55.0, 1.61.0)
- **Cache limits changed.** Until you save your own sizes in Settings →
  System → Cache sizes, conversion restore copies, upscaling restore copies
  and Trash share 20 GiB in all instead of up to 60 GiB. (1.53.0)

### Smaller downloads and less disk

- Compressed downloads: `stash-linux.tar.xz`, `stash-win.zip` and the
  others are about a third of the size. (1.59.0)
- The program is about 40 MB smaller (scrapers that use `useSurf` keep
  working unchanged), and the Docker image is about 340 MB smaller
  unpacked. (1.51.0, 1.58.0)
- Booru tag lists, logs, database backups and video previews use less disk.
  (1.52.0)
- Image thumbnails are WebP, and small originals are their own thumbnail.
  (1.54.0)
- The related-content index takes a quarter of the space. (1.55.0)
- Lossless JPEG to JPEG XL conversions no longer keep a second copy in the
  restore cache. (1.60.0)

### New

- Downloads link new Artists, Characters and Copyrights to their site in
  Identities. (1.56.0)
- Scan and Generate can make visual embeddings for Find similar. (1.62.0)
- From upstream Stash: locked fields for Videos, a codec choice for
  generated videos, skipping transcodes for codecs the browser plays, and
  shared Stash-box rate limits. (1.61.0)

### Fixed

- Sorting images by resolution puts animated GIFs in their real place.
  (1.55.1)
- Downloads no longer fail when a filename template makes a name over 200
  bytes, and the converter accepts images up to 256 megapixels. (1.55.2)
