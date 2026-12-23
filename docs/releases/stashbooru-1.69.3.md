# StashBooru 1.69.3

Fixes for review findings that earlier versions had left open.

- The re-downloaded duplicates check runs once per session instead of on every
  visit to the Booru browser. After "Don't show again" it runs only from Booru
  Settings.
- If removing a duplicate fails, its download record goes back to how it was.
- On a laptop with a touchscreen, touching the wall shows its selection
  checkboxes.
- Account favorites and saved favorites show the current names of connected
  artists, characters and copyrights.
- Rejecting the record a site name is connected to also disconnects it, and
  suggestions match site names written with underscores.
- Tag suggestions no longer replace a whole filter such as `rating:safe` when
  the cursor is inside it.
- A search that was retried in tag format keeps working across pages when
  browser storage is full.
- A cancelled identity scan is no longer listed as finished.
- The job queue's buttons, statuses and messages can be translated.
