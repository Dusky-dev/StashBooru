# StashBooru 1.40.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Removed

- **Conversion trials.** The media converter's saved trials (Verified trial,
  the Trials tab with comparison, Apply and Discard) and their cache are
  removed. Settings › Processing no longer has trial cache and expiry fields,
  and Settings › System › Cache sizes no longer lists Conversion trials, so
  the automatic share is split between the remaining caches.
- Saved trial outputs in `media-conversions/trials` are deleted the next time
  conversions are recovered (at startup, before scans and at the start of
  each converter job). They were copies; no source file lived there.

## Unchanged

- **Convert**, **Revert** and the conversion restore cache.
- **Estimate savings** still encodes up to 24 samples and deletes them; its
  results now show under the button on the Convert tab.
