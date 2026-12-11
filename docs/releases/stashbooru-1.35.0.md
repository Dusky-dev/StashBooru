# StashBooru 1.35.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Added

- **Trash for deleted Images.** Deleting an Image (on its own, several at
  once, or with a folder Gallery) keeps a snapshot of its details (title,
  rating, date, Tags, Characters, Artists, Copyrights, Galleries, URLs,
  custom fields and stack membership). When the file is deleted too, it moves
  into `<cache folder>/stashbooru-trash` once the delete has gone through.
- **Settings › System › Trash** lists deleted Images with **Restore** and
  **Delete forever**, an **Empty trash** button and the settings below.
  Restore moves the file back, scans it, and reapplies the saved details to
  the new Image (it gets a new ID). Details whose Tag, Character, Artist,
  Copyright, Gallery or stack no longer exists are listed as not restored.
- The Image delete dialog says how long deleted Images can be restored.

## Settings

- `trash_enabled` (on), `trash_retention_days` (30) and
  `trash_max_size_gib` (20). 0 means no limit. When over the size limit the
  oldest items are deleted first; the newest item is always kept.

## Limits

- Images only: Videos are still deleted as before.
- Deleted files keep using disk space until they leave the trash.
- Images inside zip archives, and files that another Image still uses, are
  not moved into the trash.
- Restore refuses to overwrite a file that is back at the original path, and
  never applies the details to an Image that exists now.
- Converter and upscale restore records of the old Image are not linked to
  the restored one.
