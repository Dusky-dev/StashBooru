# StashBooru 1.38.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Added

- **Trash page** (`/trash`, Trash in the top bar beside Duplicates). Deleted
  Images are shown as cards with the Images page's card sizes and zoom
  slider, 40 per page. Select cards (Shift-click selects a range) to restore
  or delete them together; each card keeps its own Restore and Delete forever.
- Clicking a card opens the deleted file at full size
  (`GET /image/trash/thumbnail?id=&full=1`, image types only).

## Changed

- Settings › System › Trash keeps the options and links to the page. Saving
  a shorter retention or a smaller size limit asks first when the trash has
  items.
- The delete dialogs read only the trash settings (`GET /image/trash?settings=1`).
