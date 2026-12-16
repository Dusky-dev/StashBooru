# StashBooru 1.57.0

The Docker image is smaller by default.

## Changed

- **Slim and full Docker images.** The default tags (`latest`, `develop`,
  `X.Y.Z`) no longer include numpy and onnxruntime, which saves about 210 MB unpacked (50 MB to download). They're only needed for the local EVA02 related-content
  index, the Camie tagger and the experimental image storage tools. Tags
  ending in `-full` (`latest-full`, `develop-full`, `X.Y.Z-full`) include
  them.
- **If you use EVA02 or Camie in Docker, switch to a `-full` tag.** In the
  slim image they now say they need the `-full` image (or a remote worker)
  instead of failing with a Python error. PixAI installs its own runtime and
  works in both. The production compose file in this repository now uses
  `develop-full`. Your config, database and models are untouched by the
  switch.
