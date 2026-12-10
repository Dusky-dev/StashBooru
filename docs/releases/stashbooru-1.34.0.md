# StashBooru 1.34.0

Web UI and server. The native app is unchanged apart from its version
number. There is no database migration.

## Fixed

- **Duplicates › Stacking shows each existing stack once.** When a group
  contains Images already in a stack, only the stack member closest to the
  group's other Images is shown (fewest differing pHash bits, or highest
  EVA02 similarity). Adding to the stack still works, since it only needs
  one member; the stack's size is still shown.

## Added

- **Compare full size on Stacking.** Clicking an Image, or **Compare full
  size**, opens the Duplicates comparison: side by side, wipe slider,
  blink or highlighted differences, with zoom and pan. Its Include boxes
  change the group's picks; comparing changes nothing.
- **Delete on Stacking.** Each Image has a **Delete** button that opens the
  standard delete dialog (delete file and generated files as in your
  defaults, or move to the trash path if one is set). The Image then
  leaves its group.

## Downloads

As in 1.26.0: the server downloads, `stashbooru-app-android-arm64-v8a.apk`
(most phones), `stashbooru-app-linux-x64.tar.gz` (needs `libmpv2`) and
`stashbooru-app-windows-x64.zip`. SHA-256 checksums are in `CHECKSUMS_SHA256`.
The macOS server needs macOS 13 Ventura or later.

## Scope and limitations

Closest-member selection and the pHash lookup are covered by unit tests;
Compare and Delete by the Stacking browser suite on mocked data, and the
create-then-add flow by the real-server Stacking suite in CI. Not checked
on a real library with large stacks. Deleting the Image shown for a stack
hides that stack in the group until the next search, and the delete dialog
closes as confirmed even if the server refused the delete (its error toast
still shows).
