# StashBooru 1.60.0

Lossless JPEG to JPEG XL conversions take no restore cache space.

## Changed

- **No second copy for lossless JPEG conversions.** Converting a JPEG to
  JPEG XL losslessly (quality 100) stores the original JPEG inside the JXL
  file. StashBooru now checks that `djxl` rebuilds the exact original
  (same MD5) before it drops the copy from the restore cache. Restoring
  rebuilds the JPEG, checks its MD5 again, and then swaps it in.
- **These conversions stay restorable** even when the restore cache is full
  or set to zero, since they take no space in it.
- **Needs the JPEG XL tools.** The Docker image includes them. On other
  installs, a conversion keeps the copy as before when `djxl` is not
  installed, and a restore without `djxl` stops with a message and changes
  nothing. Existing conversions are unchanged.
