# StashBooru 1.37.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Added

- **Settings › System › Cache sizes.** One main cache size is shared by the
  caches that already had limits: conversion restore copies, conversion
  trials, upscaling restore copies and the trash. Each can be given its own
  size (0 keeps nothing); caches left on Automatic split what is left
  equally. Sizes that do not fit are refused with "main cache too small".
- Saving a smaller limit lists the caches that are over it and asks before
  their oldest items are removed.
- While the main size is set, the older per-cache limit inputs (conversion
  and upscaling dialogs, conversion trial cache, trash size limit) are
  read-only and link to Cache sizes.

## Upgrading

Nothing changes until a main cache size is set: each cache keeps its own
limit. Clearing the main size returns to those limits.
