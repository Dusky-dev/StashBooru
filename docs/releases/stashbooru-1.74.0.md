# StashBooru 1.74.0

- **Maintenance can be undone.** Verify files with removal turned on, and Purge missing,
  now save the entries they remove, with their tags, ratings, artists, galleries and
  other details. Put them back from Settings → Tasks → Backup. The last five runs are
  kept, and each only holds what was removed, so they are much smaller than a full
  backup. You can turn this off there.
- Putting entries back never overwrites newer changes. If you scanned the same files
  again in the meantime, the old details are added to the new entries.
- **Full database backups are now checked.** You are told if a new backup is
  damaged, and every saved run is tried against it to see if it can still be put back.

There is no database migration.

## Upgrading from 1.72.1

This release also includes 1.72.2, 1.73.0 and 1.73.1, which were not published
separately.

- **Renaming a file to another file's name no longer mixes up their details.** If you
  delete `1.png` and rename `2.png` to `1.png`, swap two names or renumber a folder,
  a scan now keeps each picture's own tags and ratings. The entry of a file that was
  replaced stays, with "(replaced …)" in its file name, until you remove missing files.
  Details that an earlier scan already mixed up are not repaired. (1.73.1)
- **Files you moved are no longer lost when you remove missing files.** Purge missing,
  and Verify files with removal turned on, now scan the whole library first, so a
  moved file keeps its entry, tags and ratings. If the scan fails or is cancelled,
  nothing is removed. These tasks take longer on a large library, and add new files
  they find. (1.73.0)
- **Drives that are not connected are left alone.** If a library folder cannot be
  reached or is empty, its entries stay. Before, they were removed. (1.73.0)
- **Downloading a Booru post again finds its file after you move or rename it**,
  instead of saving a second copy. Run a Scan after moving files, and keep them
  inside your Stash library. (1.72.2)

### Not tested

Putting entries back was not tested on Windows, network shares or very large
libraries.
