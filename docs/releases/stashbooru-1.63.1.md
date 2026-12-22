# StashBooru 1.63.1

MEGA downloads no longer need megatools.

## Changed

- **Built-in MEGA downloader.** Download to Stash on a public MEGA file link
  (`mega.nz/file/…#key` or the older `mega.nz/#!…!key`) is now fetched and
  decrypted by StashBooru itself. You no longer need `megatools` on the
  server or in your Docker image, and the error "MEGA downloads require
  megatools installed on the Stash server" is gone.
- **Integrity check.** Each MEGA download is verified against the file's MEGA
  integrity code (MAC) before it is saved; a damaged transfer is discarded.
- **Clearer errors.** A wrong decryption key, a removed or taken-down file,
  and MEGA's transfer quota (with the wait time when MEGA gives one) each get
  their own message. Temporary MEGA API errors are retried a few times.

MEGA folder links are unchanged: they are detected and open on MEGA.

If you installed megatools only for StashBooru, you can remove it.
