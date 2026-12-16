# StashBooru

[![Build](https://github.com/Dusky-dev/StashBooru/actions/workflows/build.yml/badge.svg?branch=develop)](https://github.com/Dusky-dev/StashBooru/actions/workflows/build.yml)
[![Development builds](https://img.shields.io/badge/builds-latest__develop-blue?logo=github)](https://github.com/Dusky-dev/StashBooru/releases/tag/latest_develop)
[![Docker](https://img.shields.io/badge/docker-GHCR-blue?logo=docker)](https://github.com/Dusky-dev/StashBooru/pkgs/container/stashbooru)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](LICENSE)

**StashBooru is an anime/cartoon oriented fork of [Stash](https://github.com/stashapp/stash), focused on booru-style metadata, mixed image/video libraries, visual similarity, and assisted tagging.**

It keeps Stash's self-hosted Go backend, media scanning, player, galleries, plugins, scrapers, jobs, and general library-management foundation, while changing the UI and metadata model around anime/cartoon collections.

> [!IMPORTANT]
> StashBooru is an independent fork and is under active development. Fork-specific database migrations and metadata types may diverge from upstream Stash. Back up your database before testing new development builds or moving a library between StashBooru and upstream Stash.

StashBooru uses independent stable versions (`stashbooru-v1.0.0`). Settings → About
shows the installed fork version alongside the upstream Stash build, checks stable
fork releases, and links to downloads. Installation remains manual.
See [release notes](docs/releases/stashbooru-1.0.0.md) and [release maintenance](docs/releases.md).

## Terminology

StashBooru uses anime/booru-oriented names in the UI while some upstream-compatible API and internal names remain unchanged.

| StashBooru | Upstream / internal Stash term |
| --- | --- |
| **Video** | Scene |
| **Character** | Performer |
| **Artist** | Studio |
| **Collection** | Group |
| **Copyright** | Series / franchise / source work |

`Copyright` follows common booru tagging terminology: it means the work, series, franchise, or source a Character/media item belongs to. It is not a legal-rights-holder field.

## What StashBooru adds

See the [feature guide](docs/features.md) for where to find each tool, processing
and restore behavior, model requirements, and current limitations.
The [documentation index](docs/README.md) links every fork guide, delivered package
and experimental tool. The [booru browser plan](docs/booru-browser-roadmap.md)
tracks delivered browsing, review marks and single-post downloads, plus later follows and selective
downloads, separately from the existing MD5 metadata lookup.

### Native anime/booru metadata

- **Copyrights are a first-class metadata category**, separate from ordinary Tags.
- Copyrights have artwork, names, aliases, details, **Parent Series** and **Sub-series** relationships.
- Copyrights can be assigned directly to Images, Videos, and Characters.
- Characters can belong to one or more Copyrights, and Copyright Edit includes bulk Character assignment.
- Images and Videos can have **multiple Artists**. The first Artist is still mirrored to the legacy primary Studio field where upstream compatibility requires it.
- Character names such as `Darkness (Konosuba)` can use the suffix as real disambiguation instead of collapsing same-name Characters from different series.

### Unified media browsing

StashBooru is designed around mixed libraries rather than treating every media type as a separate island.

- The top-level **All** page combines Images and Videos with shared filters, ordering and selection. Entity pages retain their related-media views.
- Grid, List, Wall, and Tagger-style views are available where supported.
- View mode, zoom, media tabs, and reference-comparison preferences are remembered per view.
- Image and Video file information is shown directly in **Details** instead of living in a redundant File Info tab.

### Image Tagging

The old Camie-only metadata workflow has grown into **Image Tagging**, where several sources can be reviewed together before anything is applied.

Supported sources include:

- **Local filename metadata** using a configurable filename layout. Supported tokens include `%artist%`, `%copyright%`, `%character%`, `%md5%`, and `%ext%`.
- **Booru MD5 lookup** against Danbooru, Gelbooru, Yande.re, Konachan, and Safebooru.
- Optional **Camie Tagger v2** inference for Character, Artist, Copyright, general, and meta predictions.
- Explicit **EVA02** tag predictions and suggestions from similar indexed local Images.

Image Tagging keeps source provenance visible (`local`, `booru`, `Camie`, and existing local entities), lets you choose exactly what to apply, can create missing metadata, and supports bulk tagging jobs. Local filename identity metadata is authoritative for Characters, Artists, and Copyrights when it is present, preventing conflicting Camie identity predictions from being mixed into the same category.

Filename-derived Copyright values can also represent multiple series with `+`, while names containing literal repeated/trailing plus signs such as `C++` are preserved.

Opening Image/Video Tagging loads Local metadata only. Other sources run on an
explicit action, with reviewed application and ambiguity handling. Video Tagging
also offers sampled-frame analysis and batch review. See [metadata and tagging](docs/metadata-and-tagging.md)
for source priority, filenames, model requirements, native Auto Tag and inheritance.

### Remote booru browsing

The navbar's **Booru** browser supports Danbooru, Gelbooru JSON DAPI, Moebooru,
e621, Philomena, Shimmie/Paheal, Pixiv, Pawchive and Kemono adapters. Fourteen
presets and compatible custom instances are managed in **Booru → Settings**, with
engine-specific credentials and enable/disable controls. The native list toolbar
combines source selection, search chips, rating/media filters, page size, Grid/Wall
views and persistent zoom; the selected site and icon stay in its reorderable menu. Pawchive/Kemono artist search works by name; settings has its own Back-aware page. A tag sidebar,
core taxonomy icon choosers and gallery inspection retain remote metadata without
crowding thumbnails. Paging, query and inspection survive refresh/back.

Configured account Favorites for Danbooru, Gelbooru/DAPI and e621 are separate from
named saved search filters and ignored/manual Downloaded history. Tag clicks search
immediately by default, with a draft-only preference in Settings. Blank searches
and directional score/date sorting are supported where the provider allows. Bounded current-file MD5 matches remain separate evidence.
Native Jobs download a chosen file into the default or selected library folder,
with safe common Grabber filename tokens/subfolders and optional saved converter
defaults. Live autocomplete has optional uploaded/server-path CSV fallback;
new provider adapters can use CSV completion. Pixiv requires an access token;
Ugoira frame ZIPs and archive documents are not imported. Following has an
on-demand feed for Danbooru, Gelbooru, Rule34, Paheal and Pawchive creators; other
feed adapters and
bulk gallery downloads remain planned. Reviewed source-name connections to native
Artists, Characters and Copyrights are available; bulk post metadata import and
Artist × Copyright selection remain later work. See [source identities](docs/provider-identities.md),
[B02 review state](docs/booru-review-state.md), [downloads and autocomplete](docs/booru-downloads-autocomplete.md), [browser setup and limits](docs/booru-browser.md), and [Following definitions and on-demand feed](docs/booru-follows.md).

### Visual similarity and reference comparison

Image similarity offers **Same image / variants (pHash)** and **Related content (EVA02)** modes.

- Local ONNX inference or a separate remote inference worker.
- Embeddings and Stash metadata remain stored in StashBooru even when inference is remote.
- Image-card **Find similar** defaults to pHash. Switch to Related content for cosine similarity over the optional EVA02 index.
- Large libraries are supported beyond sqlite-vec's 4096-result KNN limit.
- Reference previews support **Selected image**, **Both images**, **Slider**, **Blink**, and difference heatmap/regions for still-image review.
- Comparison pan/zoom is synchronized and the reference remains stationary while browsing matches.
- File size, resolution, duration, and bitrate are shown in comparison views when applicable.

The visual-similarity model is opt-in and is never downloaded silently.

### Review and processing tools

- **Visual stacks** group ordered variants with filmstrip navigation, representative actions and draft drag/keyboard reordering.
- **Media conversion** offers savings estimates, verified trials, reviewed application and original-file restore history.
- **Image upscaling** creates new copies by default, with replacement and its own restore cache available explicitly.
- **Video overlap review** indexes and compares timestamped segments, including contained clips and compilations.
- **Mask restoration** previews a generated still-image derivative while preserving the source; it requires a configured inpainting model.
- **Image delta / Gallery sharing** are non-destructive offline storage prototypes. Production activation and original eviction remain gated.

Processing setup is grouped under **Settings → Processing**; **Include parents**
is in **Settings → Library**. Failed jobs remain in **Tasks** until dismissed,
with Copy error and history scoped to the current browser tab.

Settings → Tasks → Tools provides **Metadata Health**, developer tools and the
Video duplicate checker; EVA02 visual similarity review lives in image duplicate
review, including explicit add-only metadata copying.
Profile artwork has a context-aware gallery picker and crop/rotate editor. Scans
detect animated formats and provide an inspection task for existing Images.
Normal HTTP installations can also use the secondary local HTTPS listener on
9443; see [configuration and certificate behavior](docs/features.md#local-https).

## Installation

### Development builds

StashBooru currently publishes development builds from `develop` to the [`latest_develop`](https://github.com/Dusky-dev/StashBooru/releases/tag/latest_develop) prerelease.

| Platform | Development build |
| --- | --- |
| Windows | [stash-win.zip](https://github.com/Dusky-dev/StashBooru/releases/download/latest_develop/stash-win.zip) (or uncompressed [stash-win.exe](https://github.com/Dusky-dev/StashBooru/releases/download/latest_develop/stash-win.exe)) |
| macOS | [Stash.app.zip](https://github.com/Dusky-dev/StashBooru/releases/download/latest_develop/Stash.app.zip) |
| Linux x86_64 | [stash-linux.tar.xz](https://github.com/Dusky-dev/StashBooru/releases/download/latest_develop/stash-linux.tar.xz) (or uncompressed [stash-linux](https://github.com/Dusky-dev/StashBooru/releases/download/latest_develop/stash-linux)) |
| Other Linux architectures / FreeBSD | [Development release assets](https://github.com/Dusky-dev/StashBooru/releases/tag/latest_develop) |

The `.tar.xz` and `.zip` downloads hold the same program as the uncompressed files and are about a third of the size. Extract with `tar -xJf stash-linux.tar.xz` (or your file manager) and run the file inside.

Once running, the web UI is available at `http://localhost:9999` by default, just like upstream Stash.

### Docker

The `develop` branch publishes an amd64 image to GitHub Container Registry:

```text
ghcr.io/dusky-dev/stashbooru:develop
```

For an existing Stash Docker setup, keep your normal mounts/configuration and replace the image with the StashBooru image. The upstream [Docker documentation](docker/production/README.md) is still useful for the base container layout, but use the StashBooru image above instead of `stashapp/stash`.

### FFmpeg

StashBooru retains Stash's FFmpeg dependency. Linux users should normally install FFmpeg from their distribution package manager; container builds include the runtime pieces expected by the fork.

## Optional tagging and similarity models

### EVA02 visual similarity

Open **Settings → Processing → Similarity and tagging** to see worker/model/index status. The model can be installed explicitly from the UI and the image library can then be indexed. A remote embedding worker can also be configured if inference should run on another machine/GPU.

### Camie Tagger v2

Camie is optional and is **not bundled or automatically downloaded**. For local inference provide:

```text
camie-tagger-v2.onnx
camie-tagger-v2-metadata.json
```

With the standard Docker cache layout, the local worker expects these under:

```text
/cache/visual-embeddings/camie/
```

The Similarity and tagging settings report the paths and readiness detected by the running server. Remote inference can be used instead when configured.

## Using StashBooru

The normal Stash workflow still applies: add your media directories, scan the library, then browse, curate, edit, tag, and organize it from the web UI. Stash scrapers, plugins, galleries, jobs, media playback, and most configuration concepts remain relevant.

Because the fork changes terminology and adds native Copyright/series relationships, upstream documentation may still use **Scene**, **Performer**, **Studio**, and **Group** where StashBooru displays **Video**, **Character**, **Artist**, and **Collection**.

## Support and documentation

For **StashBooru-specific bugs and feature work**, use this repository's [Issues](https://github.com/Dusky-dev/StashBooru/issues) and [Pull Requests](https://github.com/Dusky-dev/StashBooru/pulls).

For the underlying Stash server, configuration, scrapers, plugins, and general usage, the upstream resources remain valuable:

- [Stash documentation](https://docs.stashapp.cc/)
- [Stash repository](https://github.com/stashapp/stash)
- [Community scrapers](https://github.com/stashapp/CommunityScrapers)
- [Plugins documentation](https://docs.stashapp.cc/plugins/)

## Development

StashBooru follows the Stash codebase closely enough that the existing developer documentation remains the starting point:

- [Development setup](docs/DEVELOPMENT.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Contributing](docs/CONTRIBUTING.md)

The fork intentionally preserves upstream/internal API names in a number of places for compatibility, so contributors should not mechanically rename every `scene`, `performer`, `studio`, or `group` symbol just because the UI uses different terminology.

## Upstream and license

StashBooru is forked from [stashapp/stash](https://github.com/stashapp/stash) and remains licensed under the **GNU Affero General Public License v3.0**. See [LICENSE](LICENSE).

Thanks to the Stash project and its contributors for the foundation this fork builds on.
