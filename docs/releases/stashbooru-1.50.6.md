# StashBooru 1.50.6

Web UI only. The server and native app are unchanged apart from their
version number.

## Fixed

- **Blank page in Firefox when the browser refuses to save site data.**
  Firefox can stop letting a site write to its local storage, for example
  when that site's stored data is damaged or the disk is full. The page then
  stayed empty with `NS_ERROR_FAILURE ... set connectionKey` in the browser
  console. The app now checks storage when it starts and, if it cannot be
  written, keeps those preferences in memory instead, so the app opens.
  Browser-kept preferences such as list zoom and opened sections then last
  until the tab is closed; clearing the site's data in the browser (or
  restarting Firefox if the disk was full) brings saving back.
