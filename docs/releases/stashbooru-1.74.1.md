# StashBooru 1.74.1

- Includes the latest fixes from upstream Stash, up to 24 December 2026.
- Devices that connect over a link-local IPv6 address, such as `fe80::1%eth0`, are now
  recognized. This also applies to the DLNA list of allowed addresses.
- Submitting fingerprints to one stash-box no longer blocks submitting to the others.
- Leaving a video page no longer logs a player error about markers.

There is no database migration.
