# StashBooru 1.52.0

Less disk used by tag lists, logs, database backups and video previews.
Nothing visible changes.

## Changed

- **Booru tag lists take about a quarter of the space.** The Rule34 and
  Gelbooru lists the Booru browser downloads for tag colours are now saved
  with only the columns it reads (name, type, count, aliases), gzipped. The
  Rule34 list goes from 46 MB to 12.5 MB. Lists saved by earlier versions
  are converted the first time they load.
- **Logs rotate by default.** With no size set, the log file is compressed
  at 10 MB and only the three newest old logs are kept. Setting the size to
  0 in Settings → System still turns rotation off.
- **Old pre-migration database backups are cleaned up.** When an upgrade
  keeps a backup, only the two newest backups made by upgrades stay in that
  folder. Backups you make yourself, or with the backup task, are never
  removed.
- **The database's write-ahead log shrinks back** to at most 64 MB after
  large scans or imports instead of staying at its largest size.
- **Video previews are no longer enlarged.** Previews of videos narrower
  than 640 px keep the video's own width, roughly halving their size.
