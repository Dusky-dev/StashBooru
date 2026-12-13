# StashBooru 1.50.5

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Improved

- **Faster Artist, Video, Gallery and Image lists.** Counts, tags, links and
  other details on list cards are now loaded for the whole page at once
  instead of one card at a time. The Artists page loads about four times
  faster, and Video, Gallery and Image lists 25 to 40% faster.
