# StashBooru 1.50.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Added (Experimental)

Two new Booru source types for browsing X (Twitter) accounts without an API
token. Both are off by default; turn either on in Settings › Experimental.

- **Nitter source** reads accounts and searches from a Nitter server you run
  or trust, with pictures loaded straight from X's image servers. Public
  Nitter servers shut down in 2026.
- **X login cookies source** browses accounts and searches with your own X
  login cookies, the way X's own website does. It is unofficial and not yet
  tested against real X: X may lock or suspend the account, so use a spare
  one, and it may stop working whenever X changes its website.

## Changed

- **Pasted X post links load more often without an API token.** When X's
  public embed data hides a post, StashBooru now tries FxTwitter too.
