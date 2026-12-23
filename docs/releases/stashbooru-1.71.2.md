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
