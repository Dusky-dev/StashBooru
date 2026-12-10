# StashBooru 1.31.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Changed

- **Image Tagging is a Generate switch.** Generate on an Image selection
  has an **Image Tagging** switch beside the other options instead of a
  separate button. Turned on, it queues one tagging job for the selected
  Images with the saved tagging settings: filename metadata when it is on,
  MD5 lookup when sites are chosen, and the installed models when bulk model
  tagging is on. The row lists the sources it will use, and is disabled with
  a link to tagging setup when none is on. It is off each time Generate
  opens and also works for a single Image. Per-Image review stays in the
  selection's Image Tagging action.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Checked with Go and UI unit tests and a mocked browser fixture on desktop
and mobile. No tagging job was run against a real library or model worker.
