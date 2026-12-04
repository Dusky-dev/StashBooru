# StashBooru 1.29.1

Web UI and server: PixAI setup moves to Experimental and the X (Twitter)
source is labelled experimental. The native app is unchanged apart from its
version number. There is no database migration.

## Changed

- **PixAI Tagger setup is in Settings › Experimental › PixAI Tagger.** The
  install/delete row left Settings › Processing. An installed model keeps
  working: the **Analyze with PixAI** button in Image tagging and the bulk
  tagging option are unchanged. Opening Processing no longer checks PixAI;
  its status is checked when the Experimental section is opened, or with
  **Refresh PixAI status**. "PixAI is not installed" errors now say where to
  install it. Experimental settings need Advanced mode.
- **X (Twitter) source labelled experimental** in the Booru browser source
  settings. Saved X sources and their tokens are unchanged.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Checked with mounted browser tests (desktop and mobile) against a mocked
worker status; installing or deleting PixAI on a real worker was not tried.
