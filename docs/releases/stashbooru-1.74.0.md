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
