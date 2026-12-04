# StashBooru 1.29.1

Web UI and server: PixAI and Mask restoration move to Experimental, and the
X (Twitter) source is labelled experimental. The native app is unchanged
apart from its version number. There is no database migration.

## Changed

- **PixAI is experimental.** Settings › Experimental › PixAI Tagger (needs
  Advanced mode) now holds the install/delete row that was in Settings ›
  Processing, plus a **Use PixAI in Image tagging** switch, off by default.
  While it is off, **Analyze with PixAI**, the PixAI threshold and the bulk
  tagging PixAI option are hidden. **If you already use PixAI, turn the switch
  on once**; installing the model turns it on. The server routes are
  unchanged. PixAI's status is checked only when its section is opened (or
  with **Refresh PixAI status**), and "PixAI is not installed" errors say
  where to install it.
- **Mask restoration is experimental.** **Mask restoration…** appears in an
  Image's operations menu only after turning it on in Settings › Experimental
  › Mask restoration.
- **X (Twitter) source labelled experimental** in the Booru browser source
  settings. Saved X sources and their tokens are unchanged.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Checked with mounted browser tests (desktop and mobile), including a real
server for the operations menu. PixAI status was mocked; installing or
deleting PixAI on a real worker was not tried.
