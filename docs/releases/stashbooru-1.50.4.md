# StashBooru 1.50.4

Web UI and server. The native app is unchanged apart from its version
number. Migration 108 adds two database indexes; it runs automatically at
startup and changes no data.

## Improved

- **Faster sorting by path or name.** Natural sorting now runs inside the
  database engine instead of calling back into the server for every
  comparison, so deep pages of large lists sort two to three times faster.
  Items with the same name now keep a stable order.
- **Faster newest-first lists and counts.** Images and Videos have an index
  on their date added, and list totals are counted more cheaply.
