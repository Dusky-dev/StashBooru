# StashBooru 1.46.1

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Changed

- **Trash icon hides when the trash is off.** Turning off "Keep deleted
  Images and Videos in the trash" now removes the Trash icon from the nav
  bar instead of greying it out.
- **Turning the trash off warns first.** If anything is still in the trash,
  Settings › Tasks › Trash asks before turning it off: **Empty trash &
  disable** deletes those items permanently, or **Cancel** keeps the trash
  on.
