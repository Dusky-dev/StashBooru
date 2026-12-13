# StashBooru 1.48.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Added

- **RAR archives in the Booru browser.** Pawchive and Kemono posts with RAR
  or CBR attachments now open in the post inspector like ZIP, CBZ and 7z:
  supported images and videos inside are shown as a gallery and can be
  downloaded one by one. Solid archives work.

## Not covered

- Password-protected entries are skipped. Archives with hidden file names or
  split into parts are refused with a message to open the remote post.
