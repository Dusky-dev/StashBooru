# StashBooru 1.42.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Added

- **Find an artist on another site, whatever they're called there.** On
  Identities or an artist's page, **Link a site** now lets you pick a site
  and search it by any name. Kemono and Pawchive search their creator lists;
  other sites suggest matching artist tags. Pick a match to see a few of its
  posts, then press **Link** to connect it.
- **More filters and sorts on All.** The All list (in the nav bar and on
  Character, Artist, Tag and Copyright pages) now offers every filter Images
  and Videos share: code, URL, MD5 checksum, O count, resolution,
  orientation, file, Tag and Character counts, Character age, Character Tags
  and Galleries. New sorts: file modification time, resolution, file, Tag and
  Character counts, O count and random.

## Changed

- **Compact Trash button.** The nav bar's Trash button now shows only its
  icon, sits between Donate and Statistics, and is greyed out while the
  trash is turned off. It follows a change in Settings without a reload.
