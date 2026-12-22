# StashBooru 1.68.1

Web UI only. The server and native app are unchanged apart from their
version number. There is no database migration.

## Fixed

- **Selecting posts in Wall view on touch screens.** 1.63.3 hid every post
  overlay in the Booru browser's Wall view, including the selection
  checkbox, and touch screens can't hover to show it, so there was no way to
  start selecting. Touch screens now keep the small checkbox in each tile's
  corner. With a mouse it still appears on hover.
