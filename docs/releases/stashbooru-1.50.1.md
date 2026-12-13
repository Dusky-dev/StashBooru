# StashBooru 1.50.1

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Fixed

- **Going back to a list no longer jumps.** Leaving an Image or Video and
  returning to Images, Videos or All now shows the list already at the spot
  you left, instead of showing the top for a moment and then jumping down.
  Scrolling right after going back now continues from that spot instead of
  cancelling it.
