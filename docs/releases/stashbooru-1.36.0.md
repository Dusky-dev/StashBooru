# StashBooru 1.36.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Changed

- **Settings › System › Trash is a gallery.** Deleted Images are shown as
  cards (the shared grid card) with a thumbnail, path, deletion date, size,
  and Restore / Delete forever buttons. Clicking a picture opens it full size.
- Deleting an Image now saves a copy of its generated thumbnail in the trash
  entry. Items deleted with 1.35.0, or without a generated thumbnail, show
  the trashed file itself when it is an image of at most 25 MiB, else
  "No preview". Images deleted without their file have no preview.
- New `GET /image/trash/thumbnail?id=` serves only files inside the entry's
  own folder, as image types with `nosniff`.
