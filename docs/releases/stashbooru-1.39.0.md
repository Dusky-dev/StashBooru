# StashBooru 1.39.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Added

- **Videos are kept in the trash.** Deleting a Video records its row, Tags,
  Characters, Artists, Copyrights, Galleries, Collections, URLs, StashIDs,
  play and O history, custom fields, stack membership, markers (with their
  Tags) and cover. Its files, and funscripts deleted with them, move into
  the trash entry. Restoring puts the files back, scans them, joins them into
  one Video (old primary file first) and reapplies everything; links to
  things deleted since are skipped and listed.
- Trash page: Video cards show their cover with a Video badge; the restored
  banner links to the Video.

## Changed

- Images or Videos larger than the trash size limit (or their cache-size
  share) are deleted without a copy instead of pushing everything else out
  of the trash. Delete dialogs name the files that are over the limit.
- Trash wording now covers Images and Videos.

## Not covered

- Videos inside zip archives, merges and missing-file cleanup still delete
  permanently, as for Images.
- Previews, sprites and phashes are deleted with a Video and are not kept;
  run Generate on a restored Video to rebuild them.
