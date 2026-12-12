# StashBooru 1.41.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Changed

- **Identities starts from your own artists.** The page now lists the
  Artists (and Characters, Copyrights) already in your library, each with the
  sites linked to it. Pick **No link yet** to see the ones you still need to
  link, and **Link a site** to add one. Searching finds an artist by any of
  their linked site names.
- **Settings moved.** Trash options are now in a Trash group on Settings ›
  Tasks, and Upscaling is on Settings › Experimental. Old links to the
  previous places still open the right section. Each cache's size limit
  links to Settings › System › Cache sizes, and that table links Trash to its
  own limit.

## Removed

- The **To connect** list of names seen while browsing, which showed artists
  you don't have. The full list of site names is still under **More › Names
  seen while browsing**.
