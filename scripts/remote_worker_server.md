# Remote processing worker

`remote_worker_server.py` lets a separate machine perform EVA02 inference,
optional Camie Tagger v2 inference, conversion/upscaling, Video overlap sampling
and optional mask restoration. StashBooru owns the job queue, catalogue, metadata
application, index and file activation. The remote service processes bounded
inputs and returns results; it does not modify the database.

Download the complete `stash-remote-worker.zip` from the
[StashBooru releases](https://github.com/Dusky-dev/StashBooru/releases).
The [development worker ZIP](https://github.com/Dusky-dev/StashBooru/releases/download/latest_develop/stash-remote-worker.zip)
is published with successful development builds. Choose the archive matching
your StashBooru version. Extract all contents together: the server,
`visual_embedding_worker.py`, `camie_tagger_worker.py`, `foidfinder_worker.py`,
`model_asset_download.py`, `media_conversion_worker.py`,
`media_upscale_worker.py`, `video_overlap_worker.py`,
`image_restoration_worker.py`, `remote_worker_check.py` and the legacy
`visual_embedding_server.py` launcher. The archive contains a startup README,
`requirements.txt` and a SHA-256 integrity manifest. Some modules are
imported on startup even if their optional model is unused; copying only
the old embeddings server is insufficient.

## GPU machine setup

From the extracted bundle directory (CPU runtime):

```bash
python3 -m venv .venv
source .venv/bin/activate
pip install -r requirements.txt
```

For NVIDIA CUDA, replace `onnxruntime` with `onnxruntime-gpu` in the same
environment; see the bundled README. Do not install both runtimes together.

`ffmpeg` is optional but recommended as a fallback decoder for formats Pillow cannot open.

Place the same DeepGHS EVA02 embedding model used by StashBooru somewhere on the GPU machine and point the worker at it:

```bash
export STASH_EMBEDDING_MODEL_PATH=/path/to/model.onnx
export STASH_REMOTE_WORKER_ONNX_PROVIDERS=CUDAExecutionProvider,CPUExecutionProvider
export STASH_REMOTE_WORKER_TOKEN='replace-with-a-long-random-token'
python3 remote_worker_server.py --host 0.0.0.0 --port 8000
```

The expected EVA02 model is the pinned embedding-enabled DeepGHS file used by `visual_embedding_worker.py`, not the ordinary tagger-only ONNX file.

If EVA02 is not installed yet, the server can use the existing pinned downloader once at startup:

```bash
python3 remote_worker_server.py --download-model --host 0.0.0.0 --port 8000
```

This installs the full-size model (1.26 GB). Add `--model-size half` for the
half-size one (0.65 GB, about 17% slower on CPU). Naming a size also switches an
installed model: the new file is downloaded first, then the other size is
removed. Without `--model-size`, an installed model is kept. Half-size cannot be
installed when `STASH_EMBEDDING_MODEL_PATH` is set.

The HTTP API has no EVA02 download (the optional Camie and PixAI installers are
described below) and no Stash database operations.

## Compatibility with older worker deployments

`remote_worker_server.py` is the preferred entry point. The ZIP still includes
`visual_embedding_server.py` as a compatibility launcher. Renamed settings
accept their former aliases. When both are set, the new name takes precedence.

| Preferred setting | Legacy alias |
| --- | --- |
| `STASH_REMOTE_WORKER_HOST` | `STASH_EMBEDDING_SERVER_HOST` |
| `STASH_REMOTE_WORKER_PORT` | `STASH_EMBEDDING_SERVER_PORT` |
| `STASH_REMOTE_WORKER_MAX_UPLOAD_MB` | `STASH_EMBEDDING_SERVER_MAX_UPLOAD_MB` |
| `STASH_REMOTE_WORKER_TEMP_DIR` | `STASH_EMBEDDING_SERVER_TEMP_DIR` |
| `STASH_REMOTE_WORKER_TOKEN` | `STASH_EMBEDDING_SERVER_TOKEN` |
| `STASH_REMOTE_WORKER_ONNX_PROVIDERS` | `STASH_EMBEDDING_ONNX_PROVIDERS` |

Model-specific settings such as `STASH_EMBEDDING_MODEL_PATH` remain unchanged.

## Optional Camie Tagger v2

Camie is **not bundled or downloaded on startup**. It can now be installed explicitly from Settings → Processing. To enable it, keep `camie_tagger_worker.py` beside `remote_worker_server.py` and `visual_embedding_worker.py`, then manually supply both files from `Camais03/camie-tagger-v2`:

```text
camie-tagger-v2.onnx
camie-tagger-v2-metadata.json
```

By default the worker expects them under its visual-embedding cache in a `camie`
subdirectory. The exact expected paths are reported by `GET /v1/camie/status` and
by **Settings → Processing → Similarity and tagging**.

You can also set explicit paths on the GPU machine:

```bash
export STASH_CAMIE_MODEL_PATH=/path/to/camie-tagger-v2.onnx
export STASH_CAMIE_METADATA_PATH=/path/to/camie-tagger-v2-metadata.json
```

Camie uses the same `STASH_REMOTE_WORKER_ONNX_PROVIDERS` selection as EVA02, so a CUDA worker can run both models. Inference is serialized so the two models do not compete for the GPU at the same time.

## StashBooru setup

Open **Settings → Processing → Worker** and enter the remote worker URL, for example:

```text
http://192.168.1.50:8000
```

Enter the same bearer token if one was configured, then click **Save worker**.
Check all worker API families without submitting media using the bundled
`python3 remote_worker_check.py --url http://192.168.1.50:8000` command
(the bearer token is read from `STASH_REMOTE_WORKER_TOKEN`). It checks EVA02,
Camie, conversion/upscaling, Video overlap and restoration endpoint reachability.
Then check EVA02/Camie readiness under **Similarity and tagging**; each reports
its own model status. Conversion, upscaling, overlap and restoration probe their
own capabilities. A reachable embeddings worker does not prove that another codec or
model is installed. The URL/token are shared; tool-specific Run on and hardware
choices still apply. Local model path settings do not configure the remote host.

Leave the URL blank and save to switch inference back to local workers. Explicit
remote-only processing must instead report that no remote worker is configured.

## API

The same worker also supports local/remote media conversion. Update
`media_conversion_worker.py` and `media_upscale_worker.py` alongside this server and install FFmpeg, libjxl
tools and Pillow. See [media converter setup and recovery](../docs/media-converter.md)
for formats, CPU/GPU support, video upload limits and the converter endpoints.
Worker limits such as `STASH_CONVERTER_MAX_IMAGE_PIXELS` (largest still image,
256 MP by default) are environment variables set on this machine; that page
lists them.

The service exposes these endpoints:

- `GET /v1/status` — reports EVA02 model compatibility/readiness.
- `POST /v1/embed` — accepts one image as an `application/octet-stream` request body and returns the normalized 1024-D EVA02 embedding.
- `POST /v1/tag?threshold=0.35&limit=100` — EVA02 tag predictions using its installed tag CSV.
- `GET /v1/convert/capabilities` — installed codecs, tested GPU encoders and optional upscaler installation status.
- `POST /v1/convert` — streams verified converted bytes. Options are JSON in `X-Stash-Conversion-Options`; optional `upscaler` is `waifu2x` or `seedvr2`, with `upscaleScale` 2 or 4. Length, MD5 and base64 JSON metadata are returned in response headers.
- `GET /v1/camie/status` — reports optional Camie model/metadata paths and readiness.
- `POST /v1/camie/tag?threshold=0.492&limit=50` — accepts one image and returns Camie predictions with `name`, `category`, and `score`.
- `GET /v1/video-overlap/capabilities` and `POST /v1/video-overlap/sample` — bounded
  timestamped Video sampling, without a remote catalogue/index. See [P10 transport](../docs/p10-video-overlap.md).
- `GET /v1/restoration/capabilities` and `POST /v1/restoration` — optional mask
  restoration with an explicitly installed inpainting model. See [P11 setup and transport](../docs/p11-image-restoration.md).

`limit` is a per-category result cap. StashBooru defaults to Camie's macro-optimized threshold of `0.492`.

When `STASH_REMOTE_WORKER_TOKEN` is set, all endpoints require `Authorization: Bearer <token>`.

Do not expose an unauthenticated worker directly to the public internet. Use a firewall, VPN, or authenticated HTTPS reverse proxy when it is not restricted to a trusted LAN.

## Update an existing embeddings-only worker

Replace the server and all companion modules listed above together. Keep your
existing model paths, token and launch environment, then restart your worker:

```bash
python3 remote_worker_server.py --host 0.0.0.0 --port 8000 --max-upload-mb 4096
```

On Debian install `ffmpeg libjxl-tools python3-pil`; inside a Python virtual
environment also install `pillow` there. On Arch use `ffmpeg libjxl` and install
Pillow in the worker environment. The existing NumPy/ONNX Runtime installation
continues to serve embeddings. Conversion itself does not require model weights.
Use **Recheck worker** in the converter after restarting.

## Optional waifu2x

Install the portable binary and models from the
[waifu2x-ncnn-vulkan project](https://github.com/nihui/waifu2x-ncnn-vulkan).
Set paths in the same environment that starts this server:

```bash
export STASH_WAIFU2X=/absolute/path/waifu2x-ncnn-vulkan
export STASH_WAIFU2X_MODELS=/absolute/path/models-cunet
```

The converter uses 2×/4× upscaling without denoising (`-n -1`). Prefer GPU tries
Vulkan then CPU; explicit CPU passes `-g -1`. The files must be installed before
the option becomes available. Model execution is checked when a job runs.

## Optional SeedVR2

Install the standalone CLI from
[ComfyUI-SeedVR2_VideoUpscaler](https://github.com/numz/ComfyUI-SeedVR2_VideoUpscaler#-run-as-standalone-cli)
in a separate Python environment following its current GPU requirements. A
running ComfyUI server is not needed. Download the selected DiT weights and
`ema_vae_fp16.safetensors` into the same model directory before enabling it.

```bash
export STASH_SEEDVR2_CLI=/absolute/path/seedvr2/inference_cli.py
export STASH_SEEDVR2_PYTHON=/absolute/path/seedvr2/.venv/bin/python
export STASH_SEEDVR2_MODELS=/absolute/path/seedvr2/models/SEEDVR2
export STASH_SEEDVR2_MODEL=seedvr2_ema_3b_fp8_e4m3fn.safetensors
export STASH_SEEDVR2_BLOCKS_TO_SWAP=32
```

This integration uses batch size 1, VAE tiling, CPU offload and block swapping
for the 3B model. The upstream project documents FP8 with offload/tiling for
12–16 GB GPUs; actual VRAM needs depend on dimensions and installation. It does
not promise a particular maximum resolution on an RTX 3060. Only installed
models are advertised; Hugging Face offline mode is enabled during invocation.
SeedVR2 upscaling and tagging are serialized to avoid concurrent model inference.

Open **Upscale images…** from an Image or selected Images, then choose the
upscaler and 2× or 4×. Current UI separates upscaling from conversion. It creates
new Images by default; explicit replacement uses its own restore cache. Configure
browser job defaults separately from server model paths under **Settings →
Experimental → Upscaling**. Remote paths remain worker-owned environment settings.

This integration supports **still images only** and verifies the requested
dimensions and frame count before encoding. Animated/video SeedVR2 processing is
not enabled in this path. CLI adapters and validation are tested without weights;
validate real GPU inference on the worker before applying a large batch. SeedVR2
upscaling is separate from P11 mask-based inpainting.

## Optional installers (Camie and PixAI)

A one-click Install/Delete action in Settings → Processing runs on the selected
inference host. For remote workers, provide a bearer token; privileged install
endpoints are disabled without `STASH_REMOTE_WORKER_TOKEN`.

- `POST /v1/camie/download` and `POST /v1/camie/delete`
- `GET /v1/pixai/status`, `POST /v1/pixai/download`, `POST /v1/pixai/delete`
- `POST /v1/pixai/tag?threshold=0.35&limit=50` accepts image bytes.

Camie weights and metadata come from `Camais03/camie-tagger-v2` (GPL-3.0).
PixAI INT8 weights come from `alpindale/PixAI-v1.0-INT8` (Apache-2.0).
The foidfinder backend is installed into an isolated virtual environment from
a pinned GitHub commit (Apache-2.0), and requires a CUDA compiler on NVIDIA.
No download starts during a status request. The default installer only trusts
specific Hugging Face repositories and verifies transfer hashes.


### PixAI JPEG XL input support

PixAI also accepts JPEG XL (`.jxl`) images, including both bare codestreams and
container files. The worker detects JPEG XL from the file signature and
transcodes a temporary first frame to PNG before passing it to foidfinder's
Pillow decoder. Non-JPEG-XL inputs retain their existing direct decode path.
The original media is never modified.

The worker uses FFmpeg with JPEG XL decoding support first, then falls back to
the libjxl `djxl` executable if present. Install at least one on the **worker
machine** (not just the StashBooru host):

- Arch / CachyOS: `sudo pacman -S --needed ffmpeg libjxl`
- Debian / Ubuntu: `sudo apt install ffmpeg libjxl-tools`

If neither executable is available or the installed FFmpeg lacks JPEG XL
decoding support, PixAI reports a decoder-specific error instead of the
generic "Unsupported image format". The conversion runs in a disposable
temporary directory, has a timeout and a 256 MiB PNG output limit, and still
uses foidfinder's 64 MP image-size check.
