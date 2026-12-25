# StashBooru 1.73.0

- **Files you moved are no longer lost when you remove missing files.** Purge missing,
  and Verify files with removal turned on, now scan the whole library first, so a
  moved file keeps its entry, tags and ratings. If the scan fails or is cancelled,
  nothing is removed.
- **Drives that are not connected are left alone.** If a library folder cannot be
  reached or is empty, its entries stay. Before, they were removed.
- These tasks now take longer on a large library, and add new files they find.

There is no database migration.
