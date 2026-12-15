# StashBooru 1.51.0

Smaller downloads and a smaller Docker image. Features are unchanged apart
from CPU-only waifu2x upscaling in Docker, which now needs one extra package.

## Changed

- **Linux server binaries are about 10 MB smaller** (amd64 104.8 → 95.1 MB),
  and the Docker binary shrinks the same way. They now store their start-up
  address fix-ups in a compact format; address randomisation (ASLR) still
  works as before. Windows, macOS, FreeBSD and 32-bit ARM builds are
  unchanged.
- **The Docker image is about 340 MB smaller unpacked** (843 → 502 MB measured;
  about 297 → 175 MB
  to download, estimated by repacking the 1.50.5 layer). It no longer includes:
  - Mesa's software Vulkan driver (about 250 MB with LLVM). Only CPU-only
    waifu2x upscaling used it.
  - yt-dlp, which nothing in StashBooru uses.
  - sympy, mpmath and onnx_test_runner, which come with ONNX Runtime but are
    never used for tagging or similarity.

## Added

- **Warning before CPU-mode waifu2x upscaling fails.** When CPU is chosen
  and no software Vulkan driver is installed, the upscaling dialog and
  Settings → Experimental → Upscaling explain the problem and how to fix it.
  On Docker, add `mesa-vulkan-swrast` in a derived image (see
  `docker/production/README.md`). GPU waifu2x, SeedVR2 and the media
  converter are not affected.
