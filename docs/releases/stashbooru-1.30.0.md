# StashBooru 1.30.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Changed

- **All in custom navbar menus.** A custom navbar menu saved before All
  existed now includes All. This happens once on the first start; if you had
  hidden All on purpose, untick it again in Settings › Interface and it stays
  hidden. An empty menu stays empty.
- **Lists refresh after a library scan.** When a scan finishes, open Image,
  Video, Gallery and All lists reload, so new and removed media show without
  reloading the page.
- **Tag button with only implied Tags.** Image and Video cards with
  Characters, an Artist or Copyrights but no Tags of their own show a Tag
  button with 0 that lists the Tags those profiles imply (or says there are
  none).

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Checked with Go and UI unit tests on synthetic data. The scan refresh and
the count-0 Tag button were not tried against a real library.
