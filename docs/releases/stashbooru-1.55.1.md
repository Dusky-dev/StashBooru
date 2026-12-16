# StashBooru 1.55.1

GIFs sort by their real size.

## Fixed

- **Resolution sort.** Sorting images by resolution from smallest showed
  animated GIFs first, even large ones. StashBooru keeps GIFs (and other
  animated images it plays like a clip) as video files, and the sort only read
  the size of still images, so GIFs counted as having no size. They now sort
  by their real width and height in both directions. Images whose size is
  unknown go last either way.
- **Resolution and orientation filters** now include GIFs. Before, a filter
  such as "Resolution less than 480p" or "Orientation is landscape" left every
  GIF out.
- **Megapixel total** under the Images list now counts GIFs, and keeps
  decimals (it was rounded down to a whole number). Galleries' "Average
  resolution" filter also counts GIFs.

No rescan is needed: the sizes were already stored.
