# StashBooru 1.71.3

- **The Booru browser remembers what you downloaded.** A post used to lose its
  mark an hour after the download, or as soon as its file was converted, because
  only the original file's MD5 was compared. It now reads the saved download
  records, so posts you downloaded in earlier versions are marked too.
- Posts with several files, such as Pawchive posts, show how many you have, for
  example 2/5. Each file and archive page shows its own mark.
- If you later delete the Image or Video, the post still says Downloaded and
  adds "no longer in your library".
- Files saved from inside an archive are no longer saved a second time after a
  server restart.

There is no database migration.
