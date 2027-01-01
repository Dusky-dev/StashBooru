# StashBooru 1.75.0

- Includes the latest changes from upstream Stash, up to 30 December 2026.
- Videos can be sorted by **Marker Count**.
- The browser tab's title goes back to normal when you leave a video's page.
- Lock icons no longer show through the save bar at the top of the video edit form.
- Plugins can change the details and the header of each file on a video's File Info tab.

There is no database migration.

## Upgrading from 1.74.0

This release also includes 1.74.1, which was not published separately.

- Devices that connect over a link-local IPv6 address, such as `fe80::1%eth0`, are now
  recognized. This also applies to the DLNA list of allowed addresses. (1.74.1)
- Submitting fingerprints to one stash-box no longer blocks submitting to the others.
  (1.74.1)
- Leaving a video page no longer logs a player error about markers. (1.74.1)
