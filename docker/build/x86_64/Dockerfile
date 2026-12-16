# This dockerfile should be built with `make docker-build` from the stash root.

# Build Frontend
FROM node:24-alpine AS frontend
RUN apk add --no-cache make git
## cache node_modules separately
COPY ./ui/v2.5/package.json ./ui/v2.5/pnpm-lock.yaml /stash/ui/v2.5/
WORKDIR /stash
COPY Makefile /stash/
COPY ./internal/build/stashbooru-version.txt /stash/internal/build/stashbooru-version.txt
COPY ./graphql /stash/graphql/
COPY ./ui /stash/ui/
# pnpm install with npm
RUN npm install -g pnpm@10.33.0
RUN make pre-ui
RUN make generate-ui
ARG GITHASH
ARG STASH_VERSION
RUN BUILD_DATE=$(date +"%Y-%m-%d %H:%M:%S") make ui-only

# Build Backend
FROM golang:1.27.5-alpine AS backend
RUN apk add --no-cache make alpine-sdk sqlite-dev
WORKDIR /stash
COPY ./go* ./*.go Makefile gqlgen.yml .gqlgenc.yml /stash/
# sqlite-vec-go-bindings v0.1.6 vendors an older sqlite-vec C snapshot whose
# redundant BSD u_int*_t typedefs fail on musl/Alpine. Apply the upstream
# sqlite-vec musl fix (PR #199) to the module cache before CGO compiles it.
RUN go mod download github.com/asg017/sqlite-vec-go-bindings@v0.1.6 \
    && SQLITE_VEC_C="$(go env GOMODCACHE)/github.com/asg017/sqlite-vec-go-bindings@v0.1.6/cgo/sqlite-vec.c" \
    && chmod u+w "$SQLITE_VEC_C" \
    && awk '\
        /^typedef u_int8_t uint8_t;$/ { print "#ifndef UINT8_MAX" } \
        { print } \
        /^typedef u_int64_t uint64_t;$/ { print "#endif" } \
    ' "$SQLITE_VEC_C" > "$SQLITE_VEC_C.patched" \
    && mv "$SQLITE_VEC_C.patched" "$SQLITE_VEC_C"
COPY ./graphql /stash/graphql/
COPY ./scripts /stash/scripts/
COPY ./pkg /stash/pkg/
COPY ./cmd /stash/cmd/
COPY ./internal /stash/internal/
# needed for generate-login-locale
COPY ./ui /stash/ui/
RUN make generate-backend generate-login-locale
COPY --from=frontend /stash /stash/
ARG GITHASH
ARG STASH_VERSION
RUN make flags-release flags-pie flags-packed-relocs stash

# Final Runnable Image
FROM alpine:latest AS common

# Software Vulkan (mesa-vulkan-swrast, ~250 MB with LLVM) is not included:
# CPU-only waifu2x needs it, see docker/production/README.md for a one-line
# derived image. vulkan-loader and gcompat stay for GPU waifu2x passthrough.
RUN apk upgrade --no-cache \
    && apk add --no-cache \
    ca-certificates \
    vips-tools \
    ffmpeg \
    libjxl-tools \
    python3 \
    py3-pip \
    py3-pillow \
    gcompat \
    libstdc++ \
    vulkan-loader

COPY --from=backend /stash/stash /usr/bin/
# Native image storage tasks run Python entry points under scripts/*.py.
# Publish the complete script tree together so sibling imports and the
# remaining backup/candidate/recovery commands resolve in the image.
# The production container's fixed working directory is /.
WORKDIR /
COPY --from=backend /stash/scripts /scripts
COPY --from=backend /stash/scripts/visual_embedding_worker.py /usr/lib/stash/visual_embedding_worker.py
COPY --from=backend /stash/scripts/camie_tagger_worker.py /usr/lib/stash/camie_tagger_worker.py
COPY --from=backend /stash/scripts/media_conversion_worker.py /usr/lib/stash/media_conversion_worker.py
COPY --from=backend /stash/scripts/media_upscale_worker.py /usr/lib/stash/media_upscale_worker.py

ENV STASH_CONFIG_FILE=/root/.stash/config.yml
ENV STASH_VISUAL_EMBEDDING_WORKER=/usr/lib/stash/visual_embedding_worker.py
ENV STASH_CAMIE_TAGGER_WORKER=/usr/lib/stash/camie_tagger_worker.py
ENV STASH_MEDIA_CONVERSION_WORKER=/usr/lib/stash/media_conversion_worker.py
ENV STASH_IMAGE_STORAGE_ESTIMATE_SCRIPT=/scripts/image_storage_estimate.py

EXPOSE 9999 9443
ENTRYPOINT ["stash"]

# -full: adds numpy and onnxruntime (~210 MB unpacked, ~50 MB compressed) for the local EVA02
# related-content index, the Camie tagger and the image storage tools.
# sympy/mpmath and onnx_test_runner come with py3-onnxruntime but inference
# never uses them, so they are removed in the same layer (~66 MB).
FROM common AS full
RUN apk add --no-cache py3-numpy py3-onnxruntime \
    && rm -rf /usr/lib/python3*/site-packages/sympy \
        /usr/lib/python3*/site-packages/sympy-* \
        /usr/lib/python3*/site-packages/mpmath \
        /usr/lib/python3*/site-packages/mpmath-* \
        /usr/lib/python3*/site-packages/isympy.py \
        /usr/bin/onnx_test_runner \
    && python3 -c "import onnxruntime, numpy, PIL"
ENV STASHBOORU_IMAGE_VARIANT=full

# Default (last stage): the slim image. EVA02 and Camie report that they
# need the -full image or a remote worker.
FROM common AS slim
ENV STASHBOORU_IMAGE_VARIANT=slim
