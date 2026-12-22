# StashBooru 1.63.2

Artists can be linked to Pawchive and Kemono creators by creator tag.

## Fixed

- **Link archive creators by creator tag.** In an artist's Manage
  connections > Link a site, Pawchive and Kemono now accept a creator tag such
  as `creator:patreon:194961034`, a `patreon:194961034` pair, or a link to the
  creator's page, and find that exact account even when its display name is
  completely different. Before, only display names were searched, so a tag
  found nothing. If the archive can't be reached to confirm the account, the
  tag can still be linked as typed. The Booru browser's artist search accepts
  the same forms.
