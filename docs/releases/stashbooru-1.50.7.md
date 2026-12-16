# StashBooru 1.50.7

Security fixes found in a review prompted by CVE-2023-36308. This release
also ships 1.50.6 (Firefox blank page fix), which was not released on its own.

## Fixed

- **Cross-site requests to StashBooru's own REST routes.** The server answers
  CORS for every origin, and many StashBooru POST routes read JSON without
  checking where the request came from. A web page could post to them with a
  plain form, so on a server without a password any site, and on any server a
  page on another port of the same host, could change upscaler executables,
  point the remote worker at another machine, empty the Trash or start jobs.
  Every state-changing request other than GraphQL and login is now refused
  when the browser marks it cross-site or its `Origin` does not match the
  server's host. Clients that are not browsers send neither header and are
  unaffected. GraphQL keeps upstream Stash's behaviour.
- **7z decompression bomb in the booru browser.** Entries left out of an
  archive listing were not counted toward the size cap, but opening a later
  entry in a solid archive still decodes them. A small archive could hide a
  huge padding entry and keep a decoder busy for minutes. All entries now
  count toward the cap, as for RAR.
- **URL import address filter.** NAT64 (`64:ff9b::/96`, `64:ff9b:1::/48`),
  6to4 (`2002::/16`) and documentation ranges are now refused, matching the
  booru client, so an AAAA record cannot reach internal hosts on a NAT64
  network.
- **Go 1.27.5, golang.org/x/net 0.64.0, gobwas/ws 1.5.0.** Releases were
  built with Go 1.27.0; govulncheck reported 21 reachable issues (HTTP/2 and
  HTTP/1 server crashes and memory exhaustion, html/template escaping,
  certificate distrust). It now reports none. Docker images use Go 1.27.5.
- **UI dependencies.** lodash 4.18.1 and @xmldom/xmldom 0.8.15 (pulled in by
  formik and video.js) replace releases with published advisories;
  `pnpm audit --prod` is clean.
- **File permissions.** Custom CSS, JavaScript and locale files were written
  with mode 0777; new files are written 0644.

## Checked

- **CVE-2023-36308** (malformed palette TIFF panics through
  disintegration/imaging) was already fixed by golang.org/x/image 0.45.0. A
  regression test now decodes such a file and expects an error; with
  x/image 0.17.0 the same test crashes.
- All published stashapp/stash advisories (CVE-2024-32231, CVE-2024-32233,
  upstream PR #6992) are fixed in this fork.
