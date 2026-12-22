# StashBooru 1.66.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Added

- **Turn conversion off.** The Media converter now has an on/off switch at
  the top of **Settings › Processing › Media converter**. It is on by
  default and is a regular setting, not an Experimental one. While it is
  off:
  - the convert actions on Images and Videos and in the Images, Videos and
    Media lists are hidden; their menus offer **Revert converted media…**
    instead, so converted files can still go back to their originals;
  - the Booru browser download switch and the upload **Convert** options
    are hidden, and downloads and uploads keep the original file (with a
    notice), including downloads that were already queued;
  - the format rules are hidden, and the server refuses new conversions
    and savings estimates.

## Upgrading

- Nothing changes until you turn the switch off: existing libraries keep
  converting as before.
- Saved format rules, the Booru "convert new downloads" choice and the
  upload conversion choice are kept while conversion is off and apply again
  when it is turned back on. Running conversions finish.
