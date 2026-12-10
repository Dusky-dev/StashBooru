# StashBooru 1.33.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Changed

- **Identities is one click per name.** The page opens on **To connect**:
  the site names not yet connected, grouped by name across sites, so
  "jane_doe", "jane_doe_(artist)" and a creator called "Jane Doe" form one
  card. Each card lists its sites and the existing record with exactly that
  name, alias or connection elsewhere, with **Connect** (links every site in
  the card), **Not this** and **Other…**. Without such a record it offers
  **Create** with the card's name. An account known only by its ID is never
  grouped. Nothing links by itself.
- **Fewer controls.** **Scan saved downloads**, **Show rejected matches** and
  **Clear unconnected names** are in a **More** menu. **All site names**
  keeps one row per site name for changes, and links to a single name or
  record still open there. On phones the decision opens as a dialog; tick
  several site names first, then choose **Connect … selected site names**.
- Searching names keeps whole cards and finds a name as shown or as spelled
  on a site ("jane doe" finds `jane_doe`).

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Checked with integration tests on a test database and a mocked browser
fixture on desktop and mobile. Grouping was not run against a real library;
with 20,000 Characters and 20,000 unconnected names a page took about 0.3 s
in a test database. Grouping reads the oldest 50,000 unconnected names of a
kind.
