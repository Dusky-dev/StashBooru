# StashBooru 1.54.0

Image thumbnails take much less disk space.

## Changed

- **Small originals are their own thumbnail.** A JPEG, PNG or WebP image of
  640 px or smaller (and up to 256 KB) is now shown in grids as is, instead
  of being copied into the thumbnail cache. On the test library that was more
  than half of all thumbnails. Larger or heavier images still get one.
- **Thumbnails are WebP.** New still-image thumbnails are 640 px WebP instead
  of JPEG, about a third smaller at the same quality. If this server's FFmpeg
  can't write WebP, StashBooru falls back to JPEG on its own.
- **Old JPEG thumbnails are removed once.** The first start after updating
  runs a "Removing old JPEG thumbnails" task. Thumbnails are made again as
  WebP when a page shows them (or by Tasks → Generate), so the first visit to
  each page may be a little slower. Experimental and animated thumbnails are
  left alone.
- The experimental still-image thumbnail switch (Settings → Experimental →
  Opt-in thumbnail compression) still lets you pick JPEG, JPEG XL or AVIF and
  a size, and now also how large an original can be before it gets its own
  thumbnail (0 to always make one).

Going back to an older version is safe: it makes JPEG thumbnails again as
pages need them.
