# StashBooru 1.71.0

- **Faster paging in the Booru browser.** The server remembers the posts it
  just read from a site, so the next page, going back and pages of a filtered
  search no longer ask the site for the same posts again.
- **Thumbnails are reused** when you return to a page, for up to an hour in
  your browser, instead of being downloaded again.
- **Refresh results**, a new button beside the filters, asks the site for new
  posts. Searching the same words again or reloading the page does too. Page 1
  looks for new posts by itself after two minutes. Pawchive text searches can
  still be up to 90 seconds old, to avoid its rate limit.

Account favorites are not remembered. There is no database migration.

## Upgrading from 1.69.2

This release also includes 1.69.3 and 1.70.0. Each version's full notes are in
`docs/releases/`. There is no database migration.

### New

- **Site cookies.** Edit a Booru source and paste the `Cookie` header or a
  `cookies.txt` export from a signed-in browser, so searches use your session.
  Cookies are sent only to the site's own address (and Rule34's API address),
  so images that need a login may still fail. (1.70.0)

### Fixed

- The re-downloaded duplicates check runs once per session, and a removal that
  fails puts the download record back. (1.69.3)
- On a laptop with a touchscreen, touching the wall shows its selection
  checkboxes. (1.69.3)
- Favorites show the current names of connected artists, characters and
  copyrights, and rejecting a record also disconnects its site name. (1.69.3)
- Smaller fixes to tag suggestions, tag-format retry, identity scans and job
  queue translations. (1.69.3)

### Before you downgrade

Remove saved site cookies first. Older versions reject the whole source
settings file when it contains them.

### Not tested on live sites

- Site cookies were tested with sample data only.
- The faster paging was not tested on Rule34 or Gelbooru, which need API keys.
