# StashBooru 1.71.1

- **No more "requires scanning more than 32 provider pages" error** in the
  Booru browser. When your blacklist, ignored posts or filters hide many posts,
  a page keeps loading until it is full and shows how far it has looked. After about
  64 requests to the site (8 for X and Nitter) it shows what it found, with a
  **Keep looking** button.
- If the site stops answering partway, the posts found so far stay, and
  **Retry source** continues from there.
- Remembered results last for 15 minutes after you last used them, up to an
  hour, so slow browsing no longer starts a filtered search over.

There is no database migration.
