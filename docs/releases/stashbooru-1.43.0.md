# StashBooru 1.43.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Added

- **Move older art to the right artist.** When you link an artist to a
  site, art you downloaded earlier may sit under a separate artist named
  after that site's name. The artist's links now list those records with
  **Merge into…**, which moves their Images and Videos over after you
  confirm, so searching for the artist finds all of it. Creator accounts are
  matched by their display name too.
