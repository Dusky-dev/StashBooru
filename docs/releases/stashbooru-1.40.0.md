# StashBooru 1.40.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Changed

- **Linked cache limits.** The restore cache limits in the converter and
  upscaler dialogs and the Trash size in Trash options now show the same
  number as the cache's row in Cache sizes. With the main cache size on,
  saving either one saves that cache's size (an empty box shares what is
  left); with it off, the Cache sizes rows show and save each cache's own
  limit. Turning the main size on starts from the own limits instead of
  silently replacing them with equal shares.
- Trash options moved to Settings › Tasks › Backup & maintenance.
- Upscaling settings moved to Settings › Experimental (shown in Advanced
  mode). Upscaling itself is unchanged. Old links to either section follow
  the move.

## Notes

- With the main size off, the Trash row is set in whole GiB and an empty
  Trash row means no limit.
