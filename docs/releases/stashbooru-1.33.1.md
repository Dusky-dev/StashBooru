# StashBooru 1.33.1

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Fixed

- **Copyrights can be hidden from the navbar on its own.** Settings ›
  Interface › Menu items has a Copyrights switch. Before, Copyrights had no
  switch and showed whenever Tags did. On first start, a menu saved before
  this version gains Copyrights if it shows Tags, so nothing disappears;
  after that, switching Copyrights off is kept. The desktop tray menu, which
  lists the same items, gains a Copyrights entry too.

## Changed

- **Settings › Tasks** text for Merge duplicate Characters and Original
  media backup now goes through the translation files like the rest of
  Settings. The English wording is unchanged.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

The one-time menu upgrade is covered by config unit tests, and the Settings
switch and Tasks text by the Settings, Tasks and Character merge browser
suites on synthetic data. The navbar itself
and the desktop tray were not checked in a browser or on a desktop.
