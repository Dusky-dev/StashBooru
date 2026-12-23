# StashBooru 1.71.2

- **Rule34 and Gelbooru searches show their posts as soon as the site answers.**
  Pages were held back while tag types (artist, character and so on) were looked
  up, on Rule34 about one tag per second. Types are now filled in after the
  posts appear, also when you open the next page or go back.
- **Tag suggestions no longer slow down searches.** A search used to wait up to
  a second behind the suggestions you had just seen. On e621 and e926 it still
  can, because e621 asks for one request per second.
- **Suggestions appear sooner.** Recent suggestions and tag lists already on the
  server show right away, and the site is asked sooner.
- Suggestions work again on Safebooru.org and Derpibooru.

There is no database migration.

## Upgrading from 1.71.0

This release also includes 1.71.1, which was not published separately.
There is no database migration.

- **No more "requires scanning more than 32 provider pages" error** in the
  Booru browser. When your blacklist, ignored posts or filters hide many posts,
  a page keeps loading until it is full and shows how far it has looked. After
  about 64 requests to the site (8 for X and Nitter) it shows what it found,
  with a **Keep looking** button. (1.71.1)
- If the site stops answering partway, the posts found so far stay, and
  **Retry source** continues from there. (1.71.1)
- Remembered results last for 15 minutes after you last used them, up to an
  hour, so slow browsing no longer starts a filtered search over. (1.71.1)

### Not tested on live sites

The faster Rule34 and Gelbooru searches were tested only against stand-in
copies of those sites, which need API keys.
