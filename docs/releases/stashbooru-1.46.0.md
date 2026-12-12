# StashBooru 1.46.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Added

- **Turn upscaling off.** Upscaling now has an on/off switch in
  **Settings › Experimental › Upscaling** (Advanced mode). While it is off,
  the upscale actions on Images and in the Images and Media lists are
  hidden, along with the upscaler paths, and new upscales are refused.
  Running upscales finish.

## Upgrading

- Libraries that already used upscaling keep it on after updating; new
  libraries start with it off.
- Upscaled copies and saved paths are kept, and originals of earlier
  replacement upscales can still be restored from the same section while
  upscaling is off.
