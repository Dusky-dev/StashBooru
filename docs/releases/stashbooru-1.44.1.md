# StashBooru 1.44.1

Web UI and server. The native app is unchanged apart from its version
number. Migration 107 restores a missing database index; it runs
automatically at startup and changes no data.

## Fixed

- **Faster lists.** The All, Images, Tags and Characters pages load
  noticeably faster on large libraries. Stacks are only collapsed when you
  have some, and card counts and details are fetched for the whole page at
  once. Results are unchanged.
- **Correct copyright hints on Character cards.** When several Characters on
  a page were told apart by their copyright, some cards could show another
  Character's copyright.
