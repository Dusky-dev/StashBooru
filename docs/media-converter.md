# Media converter

Open **Convert media…** from an image or video's operations menu, or
**Convert selected media…** from a list. The normal workflow is **Output format →
Convert**. **Revert** restores retained originals for the selected media.
Convert uses the existing direct conversion backend, including per-file
validation, disk preflight and saved quality/savings defaults; no trial or
separate Apply is required. The library entry and metadata remain intact.
Revert verifies that the selected file still matches its latest active conversion,
and that its original is retained; expired restore-cache copies cannot be reverted.
Any failed items report their errors. Keep separate backups.

**Advanced tools** reveals optional saved trials, sampling estimates, comparison
and manual Apply, conversion history, cache controls, and recovery operations.
These are not necessary for a normal Convert or Revert. Jobs continue after
the window closes.

Output format remains visible above Convert and Revert. Batch savings minimums
are under Advanced tools. **Encoding and worker options** expands processor,
worker checks and temporary
encoding overrides. It starts collapsed; explicit CPU/GPU choices and custom
overrides appear in its summary. Resolved per-input plans and errors remain
visible. Estimates are optional; you can create trials directly. Existing trials
can be reviewed without starting another job.

Jobs continue after the dialog closes. A batch continues past individual
failures; each failed item reports its reason.

## Defaults and worker selection

Open **Settings → Processing → Media converter**, in the processing section,
to set **input format → output format, quality, effort and decode speed** rules and **Run on**
(automatic/local/remote). The conversion dialog defaults to **Saved defaults**, showing the resolved
output formats with a link opening these settings in a new tab, preserving the
current dialog and draft. A mixed batch resolves each file separately. Choose another **Output format** in the dropdown to override
the output for this conversion only. Unavailable encoders are disabled, and
video selections offer video outputs only. Saved quality and effort are used
by default; uncheck that option in the dialog to set temporary quality/effort
values for the batch. Decode-speed defaults have an independent checkbox, so
you can override decode speed without changing the saved quality or effort.

The initial defaults send JPEG/PNG/still WebP to JXL; GIF, APNG, animated WebP
and animated AVIF to animated WebP; and videos to AV1 (MP4, MKV and WebM retain
their container defaults). Existing AJXL stays AJXL rather than being
transcoded automatically. Inspected still and animated JXL inputs have separate
rules. Uninspected JXL uses the animation-capable path. PNG and WebP headers
distinguish animated files even when extensions are shared.
**Other images** and **Other videos** provide fallbacks for inputs without a
specific rule. Encoder availability still depends on the worker.

**Automatic — prefer remote worker** is selected by default. It probes the
configured remote tagging worker first, using the existing URL and bearer token.
A working remote converter is used without starting local codec probes. If the
remote is unconfigured or unavailable (including a 10-second probe timeout),
the converter uses this server and displays the fallback. Explicit local/remote
choices are in Processing settings. **Recheck worker** refreshes the selection; it is also
checked again when a job starts. A running batch keeps its selected worker and
the format defaults read at its start.

The processor defaults to **Prefer GPU, otherwise CPU**. Each output uses an
available GPU encoder or its CPU encoder, so JXL and video can share a batch.

## Animated-image frame rate

Animated-image FPS appears beside resolution in the image header. It is the
average over the full animation, including longer frame holds. FFprobe can report
25 FPS for a GIF whose full timeline averages 23.904 FPS; that difference alone
does not establish that conversion changed playback timing. Conversion checks
frame delays and total duration separately.

New conversions retain the average frame rate immediately, including results
from older remote workers. Rescan existing image files with file rescanning enabled
if their animation timing metadata is missing or stale. Update the remote
`media_conversion_worker.py` and restart the worker to also correct its reported
animation FPS.

Animated GIF, APNG and WebP frames with a zero-millisecond hold are normalized to
one 10 ms tick before encoding. Those formats define a zero hold as advancing as
quickly as possible or leave its display duration implementation-defined, so an
exact positive duration cannot be recovered. Normalization retains every frame
and the loop count; total duration increases by 10 ms for each repaired frame.

## Formats and controls

| Output | Controls | Processor |
| --- | --- | --- |
| JPEG XL (still or animated) | Quality 0–100; effort 1–9; decode-speed tier 0–4 | CPU |
| AV1 in MP4, MKV or WebM; AVIF | Quality 0–100; effort 1–9; optional low-complexity decode mode | CPU libaom; supported hardware for normal AV1 video encoding |
| H.264 MP4/MOV, HEVC MP4, VP9 WebM | Quality; effort | CPU or supported hardware |
| JPEG, PNG (still or animated), WebP (still or animated), AVIF, TIFF, BMP | Controls appropriate to the encoder; WebP lossless option | CPU |
| GIF | Animation-preserving conversion | CPU |

**JPEG XL** and **PNG** are each one output choice, like WebP: the source
decides whether the result is still or animated (AJXL or APNG, using the
normal `.jxl`/`.png` extensions). The server picks the animated variant from
the source type and the worker checks the decoded frame count again, so an
animation is never flattened. Rules saved with the former separate "Animated
JPEG XL" or "Animated PNG" choice read back as JPEG XL or PNG. JXL quality 100 requests lossless compression. JPEG input at quality 100
uses `cjxl`'s JPEG reconstruction path when installed. Higher effort trades time
for compression.

**Auto effort (JPEG XL only).** A saved rule or a one-off dialog setting can
choose **Auto**. StashBooru then picks effort per file before sending the job,
so workers still receive a number from 1 to 9 and the record keeps it. Work is
width × height × frames, after upscaling:

| File | Effort |
| --- | --- |
| Lossy still ≤ 2 MP / ≤ 8 MP / ≤ 32 MP / larger | 9 / 8 / 7 / 5 |
| Lossless still ≤ 16 MP / larger | 7 / 5 |
| Lossless JPEG recompression ≤ 8 MP / larger | 9 / 7 |
| Animation ≤ 16 MP total / larger | 7 / 5 |

Thresholds come from `cjxl` 0.7 on 4 threads with one 1 MP image, a 3.8 MP
copy and a 60-frame 0.13 MP animation: lossy effort 8–9 saved 3–10% over 7 for
5–10× the time, lossless effort 9 took 15× longer than 7 for 2%, animations
gained nothing above 7 (0.7 crashed at 8–9), and JPEG recompression stayed
under a second. Newer libjxl releases may differ. Other formats, and files
whose size or frame count is unknown, use the manual effort. JXL quality follows libjxl's standard quality mapping, with
quality 90 corresponding to its previous default distance of 1. JPEG XL also
offers decode-speed tiers from 0 to 4. Tier 0 keeps libjxl's default density;
higher tiers favor faster decoding at some cost to quality or file size. AJXL
conversions default to tier 2; still JXL defaults to tier 0. AV1 and AVIF can
offer an on/off low-complexity decode mode when the worker's libaom build passes
a real encode probe. This option uses the CPU libaom encoder, so automatic
processor selection uses CPU for those files; explicitly selecting GPU while
the mode is enabled fails with a clear error. libaom's encoding-speed control
is limited to the supported range while this mode is on. Other codecs expose
no decode-speed setting unless their worker advertises one.

Decode speed changes how the output is encoded. It does not guarantee that every
browser will play every animation smoothly; browser decoder and hardware
behavior still matter. In particular, a maximum JXL tier is not a universal
playback fix. The worker exposes JXL controls only when its `cjxl` build
supports `--faster_decoding`, and AV1 controls only when libaom accepts the
low-complexity decode option. Older remote workers continue to work through the
legacy `fasterDecoding` key or with the control omitted. Other formats' quality
is normalized and mapped to codec-specific CRF/quantizer settings, and is not
comparable across codecs.
Distance is the JXL quality control used internally; WebP has a separate
lossless switch. Existing API/worker requests that explicitly set a distance
remain supported.

Inputs are read by the worker's FFmpeg build, with Pillow for animated WebP and
`djxl` for JPEG XL. Mainstream still, animation and video containers are supported.
Availability depends on the installed codecs. GPU choices require a successful
test encode on the worker, not just a compiled encoder. An RTX 3060 can use NVENC
for H.264/HEVC, but **AV1 encoding runs on its CPU**. JXL has no GPU option here.
Explicit GPU requests fail when unavailable; the **Prefer GPU, otherwise CPU**
mode permits CPU fallback.

If libjxl's `cjxl` reports **Getting pixel data failed** for an otherwise
readable source (seen with some PNG, APNG and GIF inputs), conversion retries
once through a losslessly normalized PNG or APNG. The retry preserves still-image
alpha and bit depth, and preserves animation frame count, timing and loops.
If normalization cannot preserve these properties, conversion fails safely and
the StashBooru original remains unchanged. Other encoder errors are not retried.
The same behavior applies to local and remote workers after updating their
`media_conversion_worker.py` scripts.

The converter fully decodes outputs and checks dimensions, frame count, duration,
individual animation delays and loop counts when available, and audio stream
count. It refuses to silently flatten animation or discard audio/transparency.
Video timing uses presentation timestamps rather than container duration, which
can include longer audio. Fractional APNG delays are distributed over JPEG XL's
millisecond ticks, preserving total timing to within a millisecond instead of
accumulating per-frame rounding error.
Audio/transparency loss requires the corresponding option. Outputs that are not
smaller are skipped by default; enable **Keep outputs even when they are larger**
to keep them.

Video entries stay videos, with their existing timeline metadata. Image entries
can become animated images or video clips. Files inside archives, interactive
video with funscripts, shared files, separate APNG poster frames, and embedded
subtitle/attachment/data tracks are rejected without replacing the source. Extract
or remux those inputs first. Network playlists are not accepted. Some encoder
versions cannot retain particular animation properties: for example libjxl 0.7
loses finite APNG loop counts. Verification rejects these outputs. Animated WebP
decoding has a 512 MiB decoded-frame memory limit.

Playback still depends on the browser's codec support. JPEG XL, especially
animated JXL, requires a compatible viewer/browser, which is why animated WebP
is the default target for non-AJXL animations. MP4/WebM usually offer broader
browser support. The converter preserves StashBooru metadata; embedded EXIF,
container metadata, HDR side data and ICC profiles have format/encoder-dependent
support and are not guaranteed to survive every cross-format conversion.

## Identity, originals and recovery

Conversion changes the primary **file on the same media entry**. IDs, title,
description, source URLs, tags, characters, artists, copyrights, collections,
ratings, markers and other database relationships remain attached. It does not
recreate entries or replace their tags. Animated images receive the `animated`
tag automatically; existing tags are retained.

## Animation detection and badges

Scans persist frame counts independently of fingerprints. GIF frame blocks,
APNG animation headers and WebP frame chunks are inspected without pixel
decoding. `jxlinfo` inspects JPEG XL, and ffprobe counts AVIF/HEIF frames. Install
libjxl tools on the Stash server for existing JXL inspection, even if conversion
runs remotely. Converted files already include verified frame counts from the
worker. Missing inspectors leave status unknown, never guessed to be a still.

The existing GIF badge style now also labels APNG, AJXL, animated WebP, AVIF and
other animated images on native cards/walls and Unified Media cards/walls. GIF
keeps its existing format badge, including one-frame GIFs; the `animated` tag is
only assigned when there is more than one frame.

Existing images gain metadata on their next normal scan. **Settings → Tasks →
Animation inspection → Inspect existing images** queues that inspection without
forcing rehashing of unchanged files. Use a file-rescan-enabled scan to refresh
stale animation timing. Follow progress in Tasks. Animation inspection was
introduced with migration 91; later fork migrations also exist. Use the current
build's normal database migration flow on upgrade.

Original fingerprints are retained as `source_md5`, `source_phash`,
`source_oshash`, etc. The active file receives its actual MD5/OSHash, keeping
scanning and duplicate detection accurate. Source fingerprints survive cache
eviction and subsequent conversions. Booru matching uses the original MD5.
History displays 64-bit pHashes as exact hexadecimal strings. New thumbnails,
previews and pHashes are queued through the existing Generate job after successful
conversion/restoration; existing custom covers are not overwritten.

The encoder writes to a staging directory beside the source. After validation,
the original is copied to the restore cache and verified, a fresh output filename
is published without overwriting a sibling, the file record is switched in a
database transaction, and the old active path is removed. The output filename
includes `.converted-<id>` to prevent collisions. Failed/cancelled encoding keeps
the source. Activation is journaled and completed or rolled back after an
interruption. Once activation begins, cancellation waits for that short critical
section to leave recoverable state.

Originals and journals live in **`media-conversions/` beside `config.yml`**. Keep
that directory with configuration/database backups. The default original cache
limit is **20 GiB**, configurable in the dialog. Oldest completed originals are
permanently deleted until the limit is met. A limit of zero evicts each original
after successful activation. An original larger than the limit will therefore
not remain restorable. Pending activation/recovery data is protected from
eviction. Journals and source fingerprints remain after eviction.

**Restore** restores the previous file version and file metadata while retaining
current user edits to tags and other media metadata. It refuses occupied original
paths, modified converted files and corrupted backups. For repeated conversions,
restore the latest version first. Evicted originals cannot be restored.

Recovery runs on startup and before scans, cleaning and further converter work.
The dialog's **Recover interrupted operations** also runs it. Ambiguous external
file changes retain the available files and report the journal ID; scans/cleaning
stop until that conflict is resolved. Do not manually edit a conversion journal
or discard its cache while an operation is pending.

Statistics show signed per-file savings, total savings, weighted percentage,
average savings per distinct file, larger outputs, retained-original bytes and net
media storage savings. Repeated conversions are combined and restored conversions
are excluded. Net savings subtract retained originals, so they can be negative
before cache eviction. These are recorded file sizes, excluding generated assets,
temporary files, filesystem compression, sparse allocation and manual external
file changes.

## Local and remote setup

The normal and CUDA Docker build images include the converter worker. Local
non-Docker installations need Python 3.10+, Pillow, FFmpeg/ffprobe and libjxl tools
(`cjxl`, `djxl`, and `jxlinfo`, strongly recommended). The worker defaults to
`scripts/media_conversion_worker.py`; set `STASH_MEDIA_CONVERSION_WORKER` to its
absolute path when launching StashBooru elsewhere. `STASH_PYTHON` overrides
`python3`. StashBooru's configured FFmpeg/ffprobe paths are passed to the local
worker.

Remote conversion reuses the **Processing worker URL and bearer
token**. Update the remote checkout to the same branch/version and restart
`scripts/remote_worker_server.py` with its matching companion modules;
see the complete list in [worker setup](../scripts/remote_worker_server.md).
Install FFmpeg, libjxl tools and Pillow on that machine. Existing model settings
are unchanged and conversion does not download models.

Current UI has a separate **Upscale images…** dialog for installed waifu2x or
SeedVR2 at 2×/4×. It supports still Images and creates a new Image with metadata
by default. Explicit replacement uses the **dedicated upscaling restore cache**,
separate from converter history; older legacy upscale records can remain in
converter history. New-copy mode does not consume an original-file restore entry.
Compression-only savings thresholds do not apply to intentional upscaling.

In the upscaling dialog, choose **Save behavior** first. New upscaled files are
saved beside their source files and become separate Images with inherited
metadata/relations. Replacement keeps the same Image entry and requires a second
confirmation; its cached original may later be evicted. The model, scale and
output format remain visible. Open **Worker and processing options** for processor
selection, diagnostics, setup links and manual readiness checks. Opening setup in
a new tab retains the current job draft. An incompatible CPU/model choice explains
why submission is blocked and points to Processor. A readiness check keeps the
controls and disclosure mounted; a failed check blocks submission until a successful retry.

waifu2x supports Vulkan GPU or CPU with configured fallback; SeedVR2 requires its
own working GPU environment. Configure defaults/local model paths under
**Settings → Experimental → Upscaling**; remote models must be installed on that
worker. See [remote worker setup](../scripts/remote_worker_server.md). Model
inference is not exercised by codec-only CI tests.

For large videos, increase the worker's upload limit explicitly, for example:

```sh
python scripts/remote_worker_server.py --host 0.0.0.0 --port 8000 --max-upload-mb 8192
```

The existing default is 512 MiB. `STASH_REMOTE_WORKER_TEMP_DIR` selects its
temporary storage volume. Leave enough free space on both machines for input,
intermediate APNG frames, output and the local restore copy. The worker accepts
one conversion at a time and returns a clear busy error to other requests.
Uploads/downloads are streamed; response size and MD5 are verified before local
activation. Disconnecting/cancelling stops the remote encoder at its next process
poll. The database and restore cache remain on the StashBooru server.

Worker environment options:

| Variable | Default |
| --- | --- |
| `STASH_CONVERTER_THREADS` | `4` |
| `STASH_CONVERTER_TIMEOUT_SECONDS` | `86400` |
| `STASH_CONVERTER_FFMPEG` / `STASH_CONVERTER_FFPROBE` | `ffmpeg` / `ffprobe` |
| `STASH_CONVERTER_VAAPI_DEVICE` | `/dev/dri/renderD128` |

Remote endpoints, protected by the existing bearer authentication:

- `GET /v1/convert/capabilities`
- `POST /v1/convert`: binary input, JSON options in `X-Stash-Conversion-Options`;
  binary output, metadata in `X-Stash-Conversion`, checksum in `X-Stash-Content-MD5`.

References: [FFmpeg encoders](https://ffmpeg.org/ffmpeg-codecs.html),
[JPEG XL tools](https://github.com/libjxl/libjxl/tree/main/tools),
[JPEG XL quality mapping](https://github.com/libjxl/libjxl/blob/main/lib/jxl/encode.cc),
[NVIDIA encode/decode support](https://developer.nvidia.com/video-encode-decode-support-matrix).


### Compact conversion defaults

The Processing settings page now shows the format rules in a short table with
only **Enabled**, **Input format** and **Default output format** visible by default.
Choose **Show advanced rule options** for quality, effort, decoding speed and
format-specific overrides. The separate **Advanced conversion defaults** panel
holds savings thresholds and trial retention. Hiding these controls does not
reset or change their saved values; saving still applies the full configuration.


### One-button Convert/Revert

The primary button reflects the selected media's **active conversion status**, not
merely the most recent button click. A newly imported Image or Video offers
**Convert**. Once it has an active converted version, the same button reads
**Revert**. After successfully restoring the original, the button reads
**Convert** again. This state is loaded from the server when the dialog is
reopened; existing conversions are detected as well. If the original restore
cache has expired, Revert remains labeled correctly but is disabled with an
explanation. For a mixed selection, **Convert remaining** converts only
unconverted entries and does not automatically re-encode already-converted
entries. Use a converted-only selection to revert a subset.
