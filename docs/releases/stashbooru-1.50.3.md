# StashBooru 1.50.3

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Improved

- **Faster first scan.** Still JPEG, PNG and WebP images no longer start a
  separate ffprobe process each. A first scan of a 10,000-image test library
  went from 171 s to 29 s, with identical stored sizes and formats.
- **Faster startup.** About 60% less JavaScript loads before the first page.
  Plugin icon packs, the video player and date formatting load when needed;
  plugins and custom JavaScript still get the full icon packs.
- **Lighter image grids.** Thumbnails and animated previews load as you
  scroll.
