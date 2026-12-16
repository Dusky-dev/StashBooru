# StashBooru 1.59.0

Downloads are about a third of the size.

## Changed

- **Compressed downloads.** Each release now also has `stash-linux.tar.xz`,
  `stash-macos.tar.xz`, `stash-freebsd.tar.xz`, the ARM Linux builds as
  `.tar.xz`, and `stash-win.zip`. The Linux x86_64 download goes from about
  64 MB to 19 MB. Extract the archive and run the file inside; it is the
  same program with the same name.
- **The update notice links the compressed copy** when a release has one.
- **The uncompressed files are still published** under their old names, so
  older versions' update checks, scripts and Docker builds keep working.
