# StashBooru 1.55.2

Two download errors are fixed.

## Fixed

- **Long file names no longer stop a download.** When a filename template
  produced a file or folder name over 200 bytes (for example a post with many
  character or copyright tags), the download failed with "rendered filename
  component exceeds 200 bytes; choose shorter tokens". The name is now
  shortened instead: the longest tag list loses tags from the end and ends in
  `+more`, other long text is cut at a character boundary, and the post id,
  MD5, extension and other fixed tokens are kept. Shortened file names stay
  at or under 190 bytes so a `_2` style suffix for duplicates still fits.
  Names that already fit are unchanged, so existing downloads and filename
  migration are not affected.
- **Very large images convert.** Converting an image over about 179
  megapixels failed with "could be decompression bomb DOS attack" (an image
  library's built-in limit). The converter now accepts images up to 256
  megapixels (16384 × 16384) and gives a clear error above that. Hosts with
  more memory can raise the limit with `STASH_CONVERTER_MAX_IMAGE_PIXELS`, up
  to 1 gigapixel; it cannot be turned off. Checking opaque images for
  transparency no longer makes a second full-size copy in memory.
