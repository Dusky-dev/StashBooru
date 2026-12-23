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
