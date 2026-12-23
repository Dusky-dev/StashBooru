# StashBooru 1.70.0

Booru sources can use cookies from your browser.

## New

- **Site cookies.** Edit a source in the Booru settings and paste either the
  `Cookie` header from a browser signed in to that site or a `cookies.txt`
  export. Searches, previews and downloads from that site then use your
  session. From a `cookies.txt`, only current cookies for that site are kept.
- Available for Danbooru, Gelbooru, Moebooru, e621, Philomena, Shimmie,
  Pawchive, Kemono and Nitter sources, including custom ones. Pixiv and the X
  API use tokens instead, and the experimental X login cookies source keeps
  its cookies in the API key field.
- Cookies are sent only to the site and its subdomains, never to an image
  host on another domain. They are stored on the server with the API keys and
  never sent back to the browser. Everyone using the server browses with them.

## Good to know

- When cookies expire, a site may refuse searches or quietly return
  signed-out results. Paste fresh ones.
- Cloudflare check cookies (`cf_clearance`) usually do not work, because they
  are tied to the browser that passed the check.
- Before going back to an older version, remove saved cookies. Older versions
  reject the whole source settings file when it contains them.
