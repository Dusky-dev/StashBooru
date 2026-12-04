# StashBooru 1.28.0

Web UI and server: an experimental More like this section in Image details.
The native app is unchanged apart from its version number. There is no
database migration.

## Added

- **More like this (experimental).** An Image's details can show visually
  similar Images as thumbnails, closest first, using the embeddings from
  Settings › Processing › Similarity and AI tagging. Turn it on in
  Settings › Experimental: **Button** loads them when you click **Show more
  like this**; **Automatic** loads them when the details are shown. It is off
  by default, asks the server nothing while off, and never generates
  embeddings or downloads a model. An Image without an embedding says where
  to generate one.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Checked with Go tests, mounted browser tests on synthetic data and a real
server without embeddings. Results on a real embedded library were not tried.
