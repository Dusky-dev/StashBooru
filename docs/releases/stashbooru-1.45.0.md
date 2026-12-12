# StashBooru 1.45.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Changed

- **Cache limits are linked.** A cache's limit in its own menu (converter
  and upscaler restore copies, Trash) is now the same number as its row in
  Settings › System › Cache sizes. With the main cache size on, editing
  either changes both; with it off, the rows edit each menu's own limit, and
  clearing the main size shows those limits again.

## Fixed

- When a deleted file can't be saved in the trash folder, the error now
  points to Settings › Tasks › Trash, where the trash options moved in
  1.41.0.
