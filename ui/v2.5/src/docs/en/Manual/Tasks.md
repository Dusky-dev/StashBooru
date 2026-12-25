# Tasks

This page allows you to direct the stash server to perform a variety of tasks.

**Video overlap / containment** and **P12/P13 image storage experiments** now live under **Settings → Experimental**, not in the routine Tasks groups. **Animation inspection** is grouped with **Update library → Scan**. The new page contains estimates, backup-coverage and restore-readiness checks, candidate packing, shadow image comparisons, and isolated recovery rehearsals. They do not enable production packed serving or deletion of originals. Your normal job queue and Original media backup remain here in Tasks.

## Scanning

The scan function walks through the stash directories you have configured for new and moved files. 

Stash currently identifies files by performing a quick file hash. This means that if the file is renamed for moved elsewhere within your configured stash directories, then the scan will detect this and update its database accordingly.

Stash currently ignores duplicate files. If two files contain identical content, only the first one it comes across is used.

### Ignoring files with `.stashignore`

You can create `.stashignore` files to exclude specific files or directories from being scanned. These files use gitignore-style pattern matching syntax.

Place a `.stashignore` file in any directory within your library. The patterns in that file will apply to all files and subdirectories within that directory. You can have multiple `.stashignore` files at different levels of your directory hierarchy - patterns from parent directories cascade down to child directories.

`.stashignore` files are not read inside zip files.

**Supported patterns:**

| Pattern | Description |
|---------|-------------|
| `filename.mp4` | Ignore a specific file. |
| `*.tmp` | Ignore all files with a specific extension. |
| `temp/` | Ignore a directory and all its contents. |
| `**/cache/` | Ignore directories named "cache" at any level. |
| `!important.mp4` | Negation - do not ignore this file even if it matches a previous pattern. |
| `# comment` | Lines starting with # are comments. |
| `\#filename` | Use backslash to match a literal # character. |

**Example `.stashignore` file:**

```
# Ignore temporary files
*.tmp
*.log

# Ignore specific directories
temp/
.thumbnails/

# But keep this specific file
!important.tmp
```

The scan task accepts the following options:

| Option | Description |
|--------|-------------|
| Generate scene covers | Generates scene covers for video files. |
| Generate previews | Generates video previews (mp4) which play when hovering over a scene. |
| Generate animated image previews | *Accessible in Advanced mode* - Also generate animated (webp) previews, only required when Scene/Marker Wall Preview type is set to Animated image. When browsing they use less CPU than the video previews, but are generated in addition to them and are larger files.|
| Generate scrubber sprites | The set of images displayed below the video player for easy navigation. |
| Generate video perceptual hashes | Generates perceptual hashes for scene deduplication and identification. |
| Generate thumbnails for images | Generates thumbnails for image files. | 
| Generate image perceptual hashes | Generates perceptual hashes for image deduplication and identification. |
| Generate previews for image clips | Generates a gif/looping video as thumbnail for image clips/gifs. |
| Image Tagging | Only when generating for selected Images. Tags them in one job with the saved tagging settings (filename metadata, MD5 lookup, installed models when bulk model tagging is on), without per-Image review. Off each time the dialog opens. |
| Rescan files | By default, Stash will only rescan existing files if the file's modified date has been updated since its previous scan. Stash will rescan files in the path when this option is enabled, regardless of the file modification time. Only required if Stash needs to recalculate video/image metadata, or to rescan gallery zips. |

## Merge duplicate Characters

**Settings → Tasks → Review Characters → Merge duplicate Characters**

This tool proposes possible duplicates among native Character profiles. It compares normalized names (including reversed first/last names and unambiguous shortened names) and requires the **same nonempty, directly assigned Copyrights**. Characters without Copyrights, variants, ambiguous names, or conflicting profile details are skipped. Matching names alone are not proof of identity.

1. Click **Preview Character merges** to inspect proposed survivors, source profiles and their Copyrights. This preview changes nothing.
2. Select individual groups, or **Select all**. Nothing is preselected.
3. Choose **Merge selected groups** to queue only those groups, or **Mark selected as not duplicates** to prevent those matches from being proposed again. There is also a per-row **Not duplicate** action.
4. Expand **Not duplicates** to review saved rejected pairs. **Suggest again** removes an exclusion if you change your mind.

Not-duplicate decisions are stored in the StashBooru database and survive rescans and restarts. They apply to the exact Character IDs, not globally to similar names; a rejected pair also blocks its larger suggested group, preventing an indirect merge through a third profile. If either Character is deleted, the decision is discarded. Back up your database if you need to preserve these decisions through restoration.

Merging combines compatible metadata and Image, Video and Gallery links into a surviving Character; the removed Character profile records are deleted, **not the media files**. Merges are not undoable through this task. A merge job validates the preview again and runs transactionally: cancellation or failure before commit rolls back its changes. Make a database backup first, and review each group before merging.

## Animation inspection

**Settings → Tasks → Update library → Scan → Animation inspection**

Regular scans inspect frame counts and add the native **animated** Tag to animated Images without replacing other metadata. Click **Inspect existing images** to backfill Images imported before animation detection was available. This queues a background task; use the Task Queue to follow its progress. It can add missing Tags but does not replace original media files.

## Video overlap / containment

**Settings → Experimental → Video overlap / containment**

Use **Open video overlap review** to find Videos containing matching segments, including trimmed or re-encoded copies and clips within compilations. The review indexes timestamped video samples, then presents candidate matches and their intervals for manual comparison.

- Choose an indexing backend and sample interval, then index the library or the selected reference Video. Index checkpoints can resume after a cancellation or restart.
- Search for overlapping segments and examine the match evidence, coverage and unmatched intervals. Use **Compare matched segments** for synchronized playback before drawing conclusions.
- A similarity result is evidence to review, **not proof that two files are interchangeable**. Video records and source files remain in the native catalogue; this review does not automatically delete duplicates.

The comparison and indexing settings are available inside the review dialog. Some codec or worker configurations may require additional setup.

## Auto tagging

See the [Auto tagging](/help/AutoTagging.md) page.

## Scene filename parser

See the [Scene filename parser](/help/SceneFilenameParser.md) page.

## Generated content

The generated content provides the following:

* Scene covers - screenshot of the scene used as the cover image
* Video or image previews that are played when mousing over the scene card
* Video Perceptual hashes - helps match against StashDB, and feeds the duplicate finder
* Sprites (scene stills for parts of each scene) that are shown in the scene scrubber
* Marker video previews that are shown in the markers page
* Transcoded versions of scenes. See below
* Image thumbnails of galleries
* Image Perceptual hashes - can be used for identification and deduplication

The generate task accepts the following options:

| Option | Description |
|--------|-------------|
| Scene covers | Generates scene covers for video files. |
| Previews | Generates video previews (mp4) which play when hovering over a scene. |
| Animated image previews | *Accessible in Advanced mode* - Generates animated previews (webp). Only required if the Preview type is set to Animated image. Requires Generate previews to be enabled. |
| Scene scrubber sprites | The set of images displayed below the video player for easy navigation. |
| Marker previews | Generates video previews (mp4) which begin at the marker timecode. Markers with an explicit end time run for that interval (optionally capped by the `Max marker preview duration` setting); markers without one use the `Default marker preview duration` setting (20 seconds by default). Both are configurable under `Settings → System → Preview Generation`. |
| Marker animated image previews | *Accessible in Advanced mode* - Also generate animated (webp) previews, only required when Scene/Marker Wall Preview type is set to Animated image. When browsing they use less CPU than the video previews, but are generated in addition to them and are larger files. |
| Marker screenshots | Generates static JPG images for markers. Only required if Preview type is set to Static image. Requires marker previews to be enabled. | 
| Transcodes | *Accessible in Advanced mode* - MP4 conversions of unsupported video formats. Allows direct streaming instead of live transcoding. |
| Video perceptual hashes | Generates perceptual hashes for scene deduplication and identification. |
| Generate heatmaps and speeds for interactive scenes | Generates heatmaps and speeds for interactive scenes. |
| Image clip previews | Generates a gif/looping video as thumbnail for image clips/gifs. |
| Image thumbnails | Generates thumbnails for image files. |
| Image perceptual hashes | Generates perceptual hashes for image deduplication and identification. |
| Overwrite existing files | By default, where a generated file exists, it is not regenerated. When this flag is enabled, then the generated files are regenerated. |

### Transcodes

Web browsers support a limited number of video and audio codecs and containers. Stash will directly stream video files where the browser supports the codecs and container. Originally, stash did not support viewing scene videos where the browser did not support the codecs/container, and generating transcodes was a way of viewing these files.

Stash has since implemented live transcoding, so transcodes are essentially unnecessary now. Further, transcodes use up a significant amount of disk space and are not guaranteed to be lossless.

By default, transcodes are generated for any video not encoded with `h264`. If your devices can play other codecs natively, add them to **Codecs that skip transcoding** in the Transcoding section of the System settings. Add one codec name per entry as reported by ffprobe, for example `h264, hevc, av1`. The list replaces the default, so include `h264` if you still want it skipped. Files in MKV containers are always transcoded, since not all browsers (notably Safari) can play MKV.

### Image gallery thumbnails

These are generated when the gallery is first viewed, so generating them beforehand is not necessary.

## Verify files

This task will walk through your configured media directories and mark files and folders in the database that can no longer be found in the filesystem. It can optionally remove these missing files and their associated metadata objects (e.g., scenes, images, and galleries) and generated files from the database.

Files marked as missing may be removed by the Purge missing task. Files and folders can have their missing status cleared by running the scan task, assuming the scan task finds the file or folder in the filesystem.

## Purge missing

This task will remove files and folders marked as missing from the database, along with their associated metadata objects (e.g., scenes, images, and galleries) and generated files.

## Scanning before files are removed

Purge missing, and Verify files with removal turned on, scan the whole library before they remove anything. A file that you moved to another library folder is recognised by its contents and keeps its entry, with its tags, ratings and other details. The scan also adds any new files it finds, using the default options saved for the Scan task.

- Nothing is removed if the scan is cancelled or cannot finish. The task then shows the reason. A folder that StashBooru may not read stops it too: fix its permissions or exclude it from the library.
- Missing files are kept if their library folder cannot be reached or is empty, as when a drive is not connected. The log names the folder. If a library folder is gone for good, remove it from the library in the settings, and the next run removes its entries.
- The same applies to a drive connected inside a library folder, if it leaves an empty folder behind. If it leaves no folder, StashBooru cannot tell it from a deleted folder, so add such a drive as its own library folder.
- Missing files are also kept if they are behind a link whose target is missing, or if a file of the same size could not be read during the scan.
- A dry run does not scan, because it must not change the database. It can list moved files that a real run would keep.
- A file that moved to a folder outside the library, or to a library folder that cannot be reached, cannot be found by the scan. Its entry is removed.
- If you rename a file to the name of another file in the library, it keeps its own details. The entry of the file it replaced is shown with "(replaced …)" in its file name until missing files are removed, unless a scan finds that file elsewhere.

## Putting removed entries back

Before Purge missing, or Verify files with removal turned on, removes an entry, it is saved to a maintenance backup, with its tags, ratings, artists, characters, copyrights, galleries, markers, history, video cover and file details. If it cannot be saved, it is not removed. Each run has its own file in the backup directory, which only holds what that run removed. The last five are kept, and a run that removed nothing leaves none.

To undo a run, choose **Put back** next to it under `Settings > Tasks > Backup`.

- Entries come back marked as missing. Put the files back where they were and run a scan. If they stay missing, the next purge removes them again.
- Nothing in the library is overwritten. If a scan already made new entries for the same files, also in another folder, the old details are added to those, and what you changed since then stays.
- An entry is left out if a different file has its path now.
- Links to tags, artists and other items that you deleted since then are left out.
- Generated files, such as previews, are not saved. Generate them again.
- The scan that runs first is not undone, and neither are other tasks, such as Full import. Make a full backup before those.

Turn off **Save entries before maintenance removes them** in the same place to remove entries without saving them.

## Exporting and importing

The import and export tasks read and write JSON files to the configured metadata directory. Import from file will merge your database with a file.

> **⚠️ Note:** The full import task wipes the current database completely before importing.

See the [JSON Specification](/help/JSONSpec.md) page for details on the exported JSON format.

## Backing up

> **⚠️ Compatibility:** StashBooru database backups are incompatible with vanilla Stash. Restore them using a compatible StashBooru version. Keep a separate vanilla Stash backup if you need to return to vanilla Stash.

The backup task creates a backup of the StashBooru database and (optionally) blob files. The backup can either be downloaded or output into the backup directory (under `Settings > Paths`) or the database directory if the backup directory is not configured.

When including filesystem blob storage, the backup is stored as a zip file, with the database file at the root of the zip and the blob files in a `blobs` directory. Blobs are database-managed assets, such as profile images; they are not your library's media files. If blobs are stored in the database, they are already included in the database copy.

> **⚠️ Backup scope:** Neither backup option includes your media files, conversion/upscaling original-file restore caches, generated files, or configuration. Back up media, restore caches, and configuration separately. Generated files can be backed up or regenerated after restoring. A database backup alone cannot recover missing media or cached originals.

**Original media backup** is available in **Settings → Tasks → Backup & maintenance**. It creates SHA-256-verified reusable snapshots of media files and can verify or restore them to a separate directory. The same feature also has a command-line helper, `scripts/media_library_backup.py`. It is experimental and does not replace database, configuration, conversion/upscaling-cache, or off-device backups. The P12/P13 workflows under **Settings → Experimental** link back to this backup tool as a prerequisite. See the [media library backup guide](https://github.com/Dusky-dev/StashBooru/blob/develop/docs/media-library-backup.md).

Every new backup is checked. If it is damaged, the task shows an error and keeps the file, and the database itself may be damaged too. StashBooru also tries to put every saved maintenance run back onto it, without changing it, and shows the result next to the run. An update that changes the database layout can make an old run stop fitting. A maintenance backup only holds the entries that were removed, so it does not replace a full backup.

For database-only backups, only the database file is copied into the destination. This is useful for quick backups before performing risky operations, or for users who do not use filesystem blob storage.

## Restoring from backup

> **⚠️ Compatibility:** Restore StashBooru database backups only with a compatible StashBooru version, never vanilla Stash. A matching schema number alone does not establish compatibility between the two applications.

Restoring from backup is currently a manual process. Before restoring, create a backup of the current database and blob files using the backup task, and keep it separate from the backup being restored. Stop StashBooru before replacing any database or blob files. The database backup zip file must be unzipped, and the database file and blob files (if applicable) copied into the database and blob directories respectively. For database-only backups, copy the database file directly. StashBooru should then be restarted to load the restored database. Restore media, configuration, and original-file restore caches from their separate backups as needed.

> **⚠️ Note:** the filename for a database-only backup is not the same as the original database file, so the database file from the backup must be renamed to match the original database filename before copying it into the database directory. The original database filename can be found in `Settings > Paths > Database path`.
