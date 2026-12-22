# StashBooru 1.65.0

Empty Booru browser searches typed with spaces or commas are retried in the
site's tag format.

## Added

- **Retry in tag format.** On Rule34, Gelbooru, Safebooru, Danbooru, e621,
  Yande.re and Konachan, a search that finds nothing is tried again when you
  typed words with spaces or commas. Words between commas become one tag,
  and two plain words in a row become one tag:
  "kaguya shinomiya, black_shirt" is tried as
  "kaguya_shinomiya black_shirt".
- **Reversed names.** If that also finds nothing, the first two-word name is
  tried in the other order ("shinomiya_kaguya black_shirt"), for characters
  tagged family name first.
- **Uses the tag list when there is one.** Rule34 and Gelbooru download a
  public tag list for categories. When it is ready, the retry checks it to
  pick the name order the site uses, and to split longer runs of words
  ("kaguya shinomiya black shirt") into known tags.
- **Clear about what it searched.** A note above the results says
  "No posts matched … Showing results for … instead." Later pages keep using
  that search, and "Use this search" puts it in the search box.

## Limits

- At most two extra searches, only on the first page, and only when the site
  itself returned nothing (not when your blacklist or filters hid every
  post). A rate limit or error on a retry keeps the original empty result.
- Searches with metatags, negation or wildcards inside a group of words, and
  OR searches (`~`, `{ }`, `or`), are left as typed. Philomena and keyword
  sources (Pawchive, Kemono, Pixiv, X) are never rewritten.
