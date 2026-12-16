# StashBooru 1.56.0

Downloads now keep your Identities up to date on their own.

## Changed

- **New records are linked to the site they came from.** When a download
  creates a new Artist, Character or Copyright, its name on that site is
  linked to it in Identities, so its page shows the site and later downloads
  of that name are filed under it even after you rename it. Only tags that
  came with a category are linked: Gelbooru, Danbooru and the like do, but
  sites without tag types, such as Paheal, link nothing. A site name you
  unlinked yourself is never linked again.
- **Pawchive and Kemono artists get their real name.** A new Artist from a
  creator is named after the creator (for example "Real Name") instead of
  `creator:patreon:84494724`, and that creator account is linked to it. If an
  Artist with that name already has a different account on the same service,
  the new one is called "Real Name (patreon)". Artists that earlier downloads
  named `creator:patreon:…` are renamed the next time you download from that
  creator, when the name is free.
- **Merge older duplicate records either way.** On an Identities page, each
  separate record named after a linked site name now offers both "Merge
  {that} into {this}" and "Merge {this} into {that}", so you can keep
  whichever one is the real page. When the record you are looking at is
  merged away, its page switches to the one you kept.
- Merging an Artist or Copyright that was named after one of its linked site
  names, such as `creator:patreon:76242712`, no longer keeps that name as an
  alias. The site link already makes it searchable.
