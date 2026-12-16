# StashBooru 1.61.0

Brings in the latest changes from upstream Stash (develop at `1f8b896`, 14 December 2026).

## New from upstream

- **Locked fields for Videos.** On a Video's edit form, a lock icon next to Title, URLs, Date, Production date, Galleries, Performers, Groups, Tags and Details keeps that field as it is. Scans, scrapers, Identify, Auto Tag and bulk edits skip locked fields. The Video details panel lists which fields are locked. Locked fields are kept when a Video goes to the Trash and comes back.
- **Codec choice for generated videos.** Settings > System > Video has a codec for previews and one for live transcodes (H.264, HEVC or AV1). Codecs the server's ffmpeg cannot encode are greyed out, and a warning shows when this browser cannot play the chosen codec.
- **Skip transcoding for codecs the browser plays.** A list of codecs (default `h264`) that stream directly instead of being transcoded.
- **Stash-box rate limits** are now shared per host and respected properly.

## Notes

- The database moves to schema 110 (one new table, `scene_locked_fields`). The upgrade runs automatically on start.
- The Artists field on the Video edit form has no lock. It covers several Studios at once, and upstream's lock only protects a single Studio. Auto Tag still respects a Studio lock set through the API.
- Upstream's changes to the build image, Go 1.27 and the scraper library move were already in StashBooru, so nothing changes there.
