# StashBooru 1.50.2

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Fixed

- **Opening some RAR archives crashed the Booru browser.** An archive with
  no supported images or videos now says so instead of crashing, and a
  password-protected RAR says it is password-protected so you can open the
  remote post.

## Added

- **MOV videos in archives.** QuickTime `.mov` files inside ZIP, 7z and RAR
  attachments now play in the post inspector and can be downloaded like
  MP4.
