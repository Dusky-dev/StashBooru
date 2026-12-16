# StashBooru 1.58.0

The program is about 30 MB smaller.

## Changed

- **Smaller binary.** Scrapers that turn on browser TLS emulation
  (`driver: useSurf: true`) now connect through a small built-in client
  that sends Chrome's TLS handshake and request headers, instead of the
  surf library. The Linux binary drops from 93.9 MB to 63.6 MB (stripped);
  other platforms shrink by a similar amount.
- **Scrapers need no changes.** `useSurf` keeps its name. The scraper
  certificate check setting, cookies, redirects and the proxy setting work
  as before. HTTP, HTTPS and SOCKS5 proxies are supported.
- **One difference.** The HTTP/2 settings and header order are Go's rather
  than Chrome's. Sites that block by TLS fingerprint (the usual reason to
  turn on `useSurf`) still see Chrome; the few that also check HTTP/2 framing
  may not.
