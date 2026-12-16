#!/usr/bin/env python3
"""Persistent visual embedding and EVA02 tagging worker for StashBooru.

Protocol: one JSON object per stdin line, one JSON object per stdout line.
Logs and download progress are written to stderr so stdout stays machine-readable.

The model is deliberately optional. Status/ping never downloads or loads it.
Only the explicit ``download`` operation downloads the pinned default model.
The small pinned tag-label CSV may also be fetched when the user explicitly
requests EVA02 tagging so existing embedding-only installs remain usable.
"""

from __future__ import annotations

import csv
import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import urllib.request
from typing import Any

import numpy as np
import onnxruntime as ort
from PIL import Image, ImageOps

MODEL_ID = "deepghs/wd14_tagger_with_embeddings:SmilingWolf/wd-eva02-large-tagger-v3"
MODEL_REVISION = "02fcdebd8afb52d5697a91efa4ca1c522b632581"
MODEL_URL = (
    "https://huggingface.co/deepghs/wd14_tagger_with_embeddings/resolve/"
    f"{MODEL_REVISION}/SmilingWolf/wd-eva02-large-tagger-v3/model.onnx?download=true"
)
TAGS_INFO_URL = (
    "https://huggingface.co/deepghs/wd14_tagger_with_embeddings/resolve/"
    f"{MODEL_REVISION}/SmilingWolf/wd-eva02-large-tagger-v3/tags_info.csv?download=true"
)
MODEL_SHA256 = "983f026df23214ba55f78cd5898f76f434fa9230837a4e93f1aaa6c37e284835"
MODEL_SIZE_BYTES = 1_260_436_067
MODEL_FILENAME = "model.onnx"
LEGACY_MODEL_FILENAME = "wd-eva02-large-tagger-v3-embedding.onnx"
# Optional half-size (fp16) copy of the same model, built reproducibly by
# .github/workflows/half-size-models.yml and published as a release asset.
# Inputs and outputs stay float32; tag scores and embeddings match the full
# model (cosine > 0.99999), so saved embeddings stay valid after switching.
HALF_MODEL_URL = (
    "https://github.com/Dusky-dev/StashBooru/releases/download/"
    "models-half-size-1/wd-eva02-large-tagger-v3-fp16.onnx"
)
HALF_MODEL_SHA256 = "1840125a39a56d78304748b0705800f5511436c0630aa218feddb99bece845c6"
HALF_MODEL_SIZE_BYTES = 652_749_190
HALF_MODEL_FILENAME = "model-fp16.onnx"
MODEL_SIZES = ("full", "half")
TAGS_INFO_FILENAME = "tags_info.csv"
EMBEDDING_DIMENSIONS = 1024
TAG_COUNT = 10861
DEFAULT_TAG_THRESHOLD = 0.35
DEFAULT_TAG_LIMIT = 50
MAX_TAG_LIMIT = 200
DOWNLOAD_CHUNK = 8 * 1024 * 1024

_session: ort.InferenceSession | None = None
_input_name: str | None = None
_target_size: int | None = None
_tags_info: list[tuple[str, int]] | None = None


def _log(message: str) -> None:
    print(f"[visual-embedding] {message}", file=sys.stderr, flush=True)


def _legacy_config_cache_dir() -> Path | None:
    stash_config = os.environ.get("STASH_CONFIG_FILE")
    if not stash_config:
        return None
    return Path(stash_config).expanduser().resolve().parent / "cache" / "visual-embeddings"


def _default_cache_dir() -> Path:
    configured = os.environ.get("STASH_EMBEDDING_CACHE_DIR")
    if configured:
        return Path(configured).expanduser()

    # Stash's Docker configuration exposes its cache through STASH_CACHE. Honor
    # that before deriving a private cache next to config.yml, otherwise the
    # worker downloads into /root/.stash/cache while the application and its
    # persistent cache volume live somewhere else (normally /cache).
    stash_cache = os.environ.get("STASH_CACHE")
    if stash_cache:
        return Path(stash_cache).expanduser() / "visual-embeddings"

    legacy = _legacy_config_cache_dir()
    if legacy is not None:
        return legacy

    xdg_cache = os.environ.get("XDG_CACHE_HOME")
    if xdg_cache:
        return Path(xdg_cache).expanduser() / "stashbooru" / "visual-embeddings"

    return Path.home() / ".cache" / "stashbooru" / "visual-embeddings"


def _model_candidates() -> list[Path]:
    override = os.environ.get("STASH_EMBEDDING_MODEL_PATH")
    if override:
        return [Path(override).expanduser()]

    directories = [_default_cache_dir()]
    legacy = _legacy_config_cache_dir()
    if legacy is not None and legacy not in directories:
        directories.append(legacy)

    candidates: list[Path] = []
    for directory in directories:
        # model.onnx is the filename users get when downloading directly from
        # Hugging Face. Keep accepting the old StashBooru-specific filename so
        # existing installations continue to work after this cache fix.
        candidates.append(directory / MODEL_FILENAME)
        candidates.append(directory / LEGACY_MODEL_FILENAME)
        candidates.append(directory / "wd-eva02-large-tagger-v3" / MODEL_FILENAME)
    return candidates


def _half_model_path() -> Path:
    return _default_cache_dir() / HALF_MODEL_FILENAME


def _installed_full_model_path() -> Path | None:
    for path in _model_candidates():
        try:
            if not path.is_file():
                continue
            size = path.stat().st_size
            if os.environ.get("STASH_EMBEDDING_MODEL_PATH") and size == HALF_MODEL_SIZE_BYTES:
                return path
            if size != MODEL_SIZE_BYTES:
                _log(
                    f"ignoring model candidate with unexpected size: {path} "
                    f"({size} bytes, expected {MODEL_SIZE_BYTES})"
                )
                continue
            return path
        except OSError as error:
            _log(f"unable to inspect model candidate {path}: {error}")
    return None


def _installed_half_model_path() -> Path | None:
    if os.environ.get("STASH_EMBEDDING_MODEL_PATH"):
        return None
    path = _half_model_path()
    try:
        if path.is_file() and path.stat().st_size == HALF_MODEL_SIZE_BYTES:
            return path
    except OSError as error:
        _log(f"unable to inspect model candidate {path}: {error}")
    return None


def _installed_model_path() -> Path | None:
    """Full-size wins when both are present (an interrupted switch)."""
    return _installed_full_model_path() or _installed_half_model_path()


def _installed_model_size() -> str:
    path = _installed_model_path()
    if path is None:
        return ""
    try:
        return "half" if path.stat().st_size == HALF_MODEL_SIZE_BYTES else "full"
    except OSError:
        return ""


def _normalize_size(size: Any) -> str:
    value = str(size or "full").strip().lower()
    if value not in MODEL_SIZES:
        raise ValueError(f"model size must be one of {', '.join(MODEL_SIZES)}")
    return value


def _download_destination() -> Path:
    override = os.environ.get("STASH_EMBEDDING_MODEL_PATH")
    if override:
        return Path(override).expanduser()
    return _default_cache_dir() / MODEL_FILENAME


def _managed_model_files() -> list[Path]:
    """Every EVA02 model or tag file StashBooru may have downloaded."""
    directories = [_default_cache_dir()]
    legacy = _legacy_config_cache_dir()
    if legacy is not None and legacy not in directories:
        directories.append(legacy)
    files: list[Path] = []
    for directory in directories:
        files += [
            directory / MODEL_FILENAME,
            directory / LEGACY_MODEL_FILENAME,
            directory / HALF_MODEL_FILENAME,
            directory / "wd-eva02-large-tagger-v3" / MODEL_FILENAME,
            directory / TAGS_INFO_FILENAME,
            directory / "wd-eva02-large-tagger-v3" / TAGS_INFO_FILENAME,
        ]
    return files


def remove_duplicate_models() -> list[str]:
    """Delete extra copies of the pinned model (same size) left in another
    cache folder or under an older file name, keeping the one in use."""
    if os.environ.get("STASH_EMBEDDING_MODEL_PATH"):
        return []
    keep = _installed_full_model_path()
    if keep is None:
        return []
    removed: list[str] = []
    for path in _model_candidates():
        try:
            if path == keep or not path.is_file() or path.stat().st_size != MODEL_SIZE_BYTES:
                continue
            if path.resolve() == keep.resolve():
                continue
            path.unlink()
            removed.append(str(path))
            _log(f"removed duplicate model copy {path}")
        except OSError as error:
            _log(f"unable to remove duplicate model copy {path}: {error}")
    return removed


def delete_model() -> None:
    """Explicit, user-initiated removal of the downloaded EVA02 files."""
    global _session, _input_name, _target_size, _tags_info
    if os.environ.get("STASH_EMBEDDING_MODEL_PATH") or os.environ.get("STASH_EMBEDDING_TAGS_PATH"):
        raise RuntimeError("automatic model deletion is disabled for custom model paths")
    _session = None
    _input_name = None
    _target_size = None
    _tags_info = None
    for path in _managed_model_files():
        path.unlink(missing_ok=True)


def _model_path() -> Path:
    return _installed_model_path() or _download_destination()


def install_model(size: Any = "full") -> None:
    """Explicit install of the full-size (default) or half-size model. The
    other size is removed only once the new file is verified and in place."""
    global _session, _input_name, _target_size
    size = _normalize_size(size)
    custom = bool(os.environ.get("STASH_EMBEDDING_MODEL_PATH"))
    if custom and size == "half":
        raise RuntimeError("half-size install is disabled for custom model paths")
    if size == "full":
        if _installed_full_model_path() is None:
            _download_model(_download_destination(), "full")
        stale = [] if custom else [_half_model_path()]
    else:
        if _installed_half_model_path() is None:
            _download_model(_half_model_path(), "half")
        stale = [
            path
            for path in _model_candidates()
            if path.is_file() and path.stat().st_size == MODEL_SIZE_BYTES
        ]
    for path in stale:
        if path.is_file():
            path.unlink()
            _log(f"removed {path} after installing the {size}-size model")
            _session = None
            _input_name = None
            _target_size = None
    if _installed_tags_info_path() is None:
        _download_tags_info(_tags_info_destination())
    remove_duplicate_models()


def _tags_info_candidates() -> list[Path]:
    override = os.environ.get("STASH_EMBEDDING_TAGS_PATH")
    if override:
        return [Path(override).expanduser()]

    candidates: list[Path] = []
    model_path = _installed_model_path()
    if model_path is not None:
        candidates.append(model_path.parent / TAGS_INFO_FILENAME)
        candidates.append(model_path.parent / "selected_tags.csv")

    directories = [_default_cache_dir()]
    legacy = _legacy_config_cache_dir()
    if legacy is not None and legacy not in directories:
        directories.append(legacy)
    for directory in directories:
        candidates.append(directory / TAGS_INFO_FILENAME)
        candidates.append(directory / "wd-eva02-large-tagger-v3" / TAGS_INFO_FILENAME)
        candidates.append(directory / "wd-eva02-large-tagger-v3" / "selected_tags.csv")

    # Preserve order while removing duplicate paths.
    unique: list[Path] = []
    seen: set[str] = set()
    for candidate in candidates:
        key = str(candidate)
        if key in seen:
            continue
        seen.add(key)
        unique.append(candidate)
    return unique


def _installed_tags_info_path() -> Path | None:
    for path in _tags_info_candidates():
        try:
            if path.is_file():
                return path
        except OSError as error:
            _log(f"unable to inspect tag metadata candidate {path}: {error}")
    return None


def _tags_info_destination() -> Path:
    override = os.environ.get("STASH_EMBEDDING_TAGS_PATH")
    if override:
        return Path(override).expanduser()
    model_path = _installed_model_path()
    if model_path is not None:
        return model_path.parent / TAGS_INFO_FILENAME
    return _default_cache_dir() / TAGS_INFO_FILENAME


def _sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        while chunk := handle.read(DOWNLOAD_CHUNK):
            digest.update(chunk)
    return digest.hexdigest()


def _download_model(destination: Path, size: str = "full") -> None:
    url, expected_size, expected_sha = (
        (HALF_MODEL_URL, HALF_MODEL_SIZE_BYTES, HALF_MODEL_SHA256)
        if size == "half"
        else (MODEL_URL, MODEL_SIZE_BYTES, MODEL_SHA256)
    )
    destination.parent.mkdir(parents=True, exist_ok=True)
    fd, temp_name = tempfile.mkstemp(prefix=destination.name + ".", suffix=".part", dir=destination.parent)
    os.close(fd)
    temp_path = Path(temp_name)

    try:
        _log(f"downloading {size}-size EVA02-Large embedding/tagging model to {destination}")
        request = urllib.request.Request(
            url,
            headers={"User-Agent": "StashBooru visual-embedding-worker/1"},
        )
        with urllib.request.urlopen(request, timeout=60) as response, temp_path.open("wb") as output:
            expected = response.headers.get("Content-Length")
            expected_bytes = int(expected) if expected and expected.isdigit() else expected_size
            downloaded = 0
            next_report = 64 * 1024 * 1024
            while True:
                chunk = response.read(DOWNLOAD_CHUNK)
                if not chunk:
                    break
                output.write(chunk)
                downloaded += len(chunk)
                if downloaded >= next_report:
                    _log(
                        f"model download: {downloaded / 1024**3:.2f}/"
                        f"{expected_bytes / 1024**3:.2f} GiB"
                    )
                    next_report += 64 * 1024 * 1024

        actual_size = temp_path.stat().st_size
        if actual_size != expected_size:
            raise RuntimeError(
                f"downloaded model size mismatch: expected {expected_size}, got {actual_size}"
            )

        actual_hash = _sha256(temp_path)
        if actual_hash != expected_sha:
            raise RuntimeError(
                f"downloaded model checksum mismatch: expected {expected_sha}, got {actual_hash}"
            )
        os.replace(temp_path, destination)
        _log("model download complete")
    finally:
        try:
            temp_path.unlink()
        except FileNotFoundError:
            pass


def _read_tags_info(path: Path) -> list[tuple[str, int]]:
    with path.open("r", encoding="utf-8-sig", newline="") as handle:
        reader = csv.DictReader(handle)
        fieldnames = set(reader.fieldnames or [])
        if "name" not in fieldnames or "category" not in fieldnames:
            raise RuntimeError(
                f"EVA02 tag metadata {path} must contain name and category columns; got {sorted(fieldnames)}"
            )

        tags: list[tuple[str, int]] = []
        for row in reader:
            name = (row.get("name") or "").strip()
            raw_category = (row.get("category") or "").strip()
            if not name:
                raise RuntimeError(f"EVA02 tag metadata {path} contains an empty tag name")
            try:
                category = int(raw_category)
            except ValueError as error:
                raise RuntimeError(
                    f"EVA02 tag metadata {path} has invalid category {raw_category!r} for {name!r}"
                ) from error
            tags.append((name, category))

    if len(tags) != TAG_COUNT:
        raise RuntimeError(
            f"EVA02 tag metadata contains {len(tags)} rows, expected {TAG_COUNT}"
        )
    return tags


def _download_tags_info(destination: Path) -> None:
    destination.parent.mkdir(parents=True, exist_ok=True)
    fd, temp_name = tempfile.mkstemp(prefix=destination.name + ".", suffix=".part", dir=destination.parent)
    os.close(fd)
    temp_path = Path(temp_name)
    try:
        _log(f"downloading pinned EVA02 tag metadata to {destination}")
        request = urllib.request.Request(
            TAGS_INFO_URL,
            headers={"User-Agent": "StashBooru visual-embedding-worker/1"},
        )
        with urllib.request.urlopen(request, timeout=60) as response, temp_path.open("wb") as output:
            while True:
                chunk = response.read(DOWNLOAD_CHUNK)
                if not chunk:
                    break
                output.write(chunk)
        _read_tags_info(temp_path)
        os.replace(temp_path, destination)
        _log("tag metadata download complete")
    finally:
        try:
            temp_path.unlink()
        except FileNotFoundError:
            pass


def _ensure_model() -> Path:
    path = _installed_model_path()
    if path is None:
        expected = _download_destination()
        raise FileNotFoundError(
            f"visual embedding model is not installed: {expected}. "
            "Install it explicitly from StashBooru settings or set STASH_EMBEDDING_MODEL_PATH."
        )

    if os.environ.get("STASH_EMBEDDING_VERIFY_MODEL", "0") == "1":
        expected = HALF_MODEL_SHA256 if _installed_model_size() == "half" else MODEL_SHA256
        actual_hash = _sha256(path)
        if actual_hash != expected:
            raise RuntimeError(
                f"visual embedding model checksum mismatch: expected {expected}, got {actual_hash}"
            )
    return path


def _load_tags_info(*, download_missing: bool) -> list[tuple[str, int]]:
    global _tags_info
    if _tags_info is not None:
        return _tags_info

    path = _installed_tags_info_path()
    if path is None and download_missing:
        path = _tags_info_destination()
        _download_tags_info(path)
    if path is None:
        raise FileNotFoundError(
            f"EVA02 tag metadata is not installed: {_tags_info_destination()}"
        )

    _tags_info = _read_tags_info(path)
    _log(f"loaded {len(_tags_info)} EVA02 tag labels from {path}")
    return _tags_info


def _status_payload() -> dict[str, Any]:
    installed_path = _installed_model_path()
    path = installed_path or _download_destination()
    tags_path = _installed_tags_info_path()
    return {
        "model": MODEL_ID,
        "model_revision": MODEL_REVISION,
        "dimensions": EMBEDDING_DIMENSIONS,
        "model_path": str(path),
        "installed": installed_path is not None,
        "model_size": _installed_model_size(),
        "loaded": _session is not None,
        "tag_metadata_installed": tags_path is not None,
        "tag_metadata_path": str(tags_path or _tags_info_destination()),
        "tag_count": TAG_COUNT,
    }


def _providers() -> list[str] | None:
    requested = os.environ.get(
        "STASH_REMOTE_WORKER_ONNX_PROVIDERS",
        os.environ.get("STASH_EMBEDDING_ONNX_PROVIDERS", ""),
    ).strip()
    if not requested:
        return None
    return [item.strip() for item in requested.split(",") if item.strip()]


def _load_session() -> tuple[ort.InferenceSession, str, int]:
    global _session, _input_name, _target_size
    if _session is not None and _input_name is not None and _target_size is not None:
        return _session, _input_name, _target_size

    model_path = _ensure_model()
    remove_duplicate_models()
    session_options = ort.SessionOptions()
    session_options.log_severity_level = 3
    providers = _providers()
    _log(f"loading {MODEL_ID} from {model_path}")
    _session = ort.InferenceSession(
        str(model_path),
        sess_options=session_options,
        providers=providers,
    ) if providers else ort.InferenceSession(str(model_path), sess_options=session_options)

    inputs = _session.get_inputs()
    if len(inputs) != 1:
        raise RuntimeError(f"expected one ONNX input, got {len(inputs)}")
    model_input = inputs[0]
    shape = model_input.shape
    if len(shape) != 4:
        raise RuntimeError(f"unexpected ONNX input shape: {shape}")

    height, width = shape[1], shape[2]
    if not isinstance(height, int) or not isinstance(width, int) or height <= 0 or height != width:
        raise RuntimeError(f"expected a fixed square NHWC input, got {shape}")

    _input_name = model_input.name
    _target_size = height
    _log(f"model loaded; providers={_session.get_providers()}, input={shape}")
    return _session, _input_name, _target_size


def _load_with_pillow(path: Path) -> Image.Image:
    with Image.open(path) as image:
        image.load()
        image = ImageOps.exif_transpose(image)
        return image.copy()


def _load_with_ffmpeg(path: Path) -> Image.Image:
    process = subprocess.run(
        [
            "ffmpeg",
            "-v",
            "error",
            "-i",
            str(path),
            "-frames:v",
            "1",
            "-f",
            "image2pipe",
            "-vcodec",
            "png",
            "pipe:1",
        ],
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
    )
    if process.returncode != 0:
        stderr = process.stderr.decode("utf-8", errors="replace").strip()
        raise RuntimeError(f"ffmpeg could not decode image: {stderr or 'unknown error'}")
    with Image.open(io.BytesIO(process.stdout)) as image:
        image.load()
        return image.copy()


def _load_image(path: Path) -> Image.Image:
    try:
        return _load_with_pillow(path)
    except Exception as pillow_error:
        try:
            return _load_with_ffmpeg(path)
        except Exception as ffmpeg_error:
            raise RuntimeError(
                f"unable to decode {path}: Pillow: {pillow_error}; ffmpeg: {ffmpeg_error}"
            ) from ffmpeg_error


def _prepare_image(path: Path, target_size: int) -> np.ndarray:
    image = _load_image(path)
    try:
        if image.mode not in ("RGB", "RGBA"):
            image = image.convert("RGBA" if "A" in image.getbands() else "RGB")

        side = max(image.width, image.height)
        square = Image.new("RGB", (side, side), (255, 255, 255))
        offset = ((side - image.width) // 2, (side - image.height) // 2)
        if image.mode == "RGBA":
            square.paste(image.convert("RGB"), offset, image.getchannel("A"))
        else:
            square.paste(image, offset)

        resized = square.resize((target_size, target_size), Image.Resampling.BICUBIC)
        array = np.asarray(resized, dtype=np.float32)
        array = array[:, :, ::-1]
        return np.expand_dims(np.ascontiguousarray(array), axis=0)
    finally:
        image.close()


def _embedding_from_outputs(outputs: list[np.ndarray]) -> np.ndarray:
    candidates: list[np.ndarray] = []
    for output in outputs:
        array = np.asarray(output)
        if array.ndim >= 1 and array.shape[-1] == EMBEDDING_DIMENSIONS:
            candidates.append(array)
    if len(candidates) != 1:
        shapes = [list(np.asarray(output).shape) for output in outputs]
        raise RuntimeError(
            f"expected exactly one {EMBEDDING_DIMENSIONS}-D model output, got shapes {shapes}"
        )

    embedding = np.asarray(candidates[0]).reshape(-1, EMBEDDING_DIMENSIONS)[0].astype(np.float32, copy=False)
    norm = float(np.linalg.norm(embedding))
    if not np.isfinite(norm) or norm <= 0:
        raise RuntimeError(f"invalid embedding norm {norm}")
    normalized = embedding / np.float32(norm)
    if not np.all(np.isfinite(normalized)):
        raise RuntimeError("embedding contains non-finite values")
    return normalized


def _tag_scores_from_outputs(outputs: list[np.ndarray]) -> np.ndarray:
    candidates: list[np.ndarray] = []
    for output in outputs:
        array = np.asarray(output)
        if array.ndim >= 1 and array.shape[-1] == TAG_COUNT:
            candidates.append(array)
    if len(candidates) != 1:
        shapes = [list(np.asarray(output).shape) for output in outputs]
        raise RuntimeError(
            f"expected exactly one {TAG_COUNT}-tag model output, got shapes {shapes}"
        )

    scores = np.asarray(candidates[0]).reshape(-1, TAG_COUNT)[0].astype(np.float32, copy=False)
    if not np.all(np.isfinite(scores)):
        raise RuntimeError("EVA02 tag scores contain non-finite values")
    if float(np.min(scores)) < -1e-5 or float(np.max(scores)) > 1.00001:
        raise RuntimeError(
            f"EVA02 tag scores are outside probability range: {float(np.min(scores))}..{float(np.max(scores))}"
        )
    return scores


def _run_model(path_value: str) -> list[np.ndarray]:
    path = Path(path_value).expanduser()
    if not path.is_file():
        raise FileNotFoundError(f"image does not exist: {path}")

    session, input_name, target_size = _load_session()
    tensor = _prepare_image(path, target_size)
    return session.run(None, {input_name: tensor})


def embed(path_value: str) -> list[float]:
    outputs = _run_model(path_value)
    return _embedding_from_outputs(outputs).tolist()


def _tag_category(raw_category: int) -> str:
    if raw_category == 4:
        return "character"
    if raw_category == 9:
        return "meta"
    return "general"


def tag(
    path_value: str,
    threshold: float = DEFAULT_TAG_THRESHOLD,
    limit: int = DEFAULT_TAG_LIMIT,
) -> list[dict[str, Any]]:
    if not 0 < threshold < 1:
        raise ValueError("threshold must be greater than 0 and less than 1")
    if not 1 <= limit <= MAX_TAG_LIMIT:
        raise ValueError(f"per-category limit must be between 1 and {MAX_TAG_LIMIT}")

    # This operation is only reached after an explicit EVA02 user action. It is
    # safe to fetch the small pinned label CSV here for older installations that
    # already have the model but predate tag-logit support; no second model is
    # downloaded or loaded.
    tags_info = _load_tags_info(download_missing=True)
    scores = _tag_scores_from_outputs(_run_model(path_value))

    grouped: dict[str, list[dict[str, Any]]] = {}
    for index, score_value in enumerate(scores):
        score = float(score_value)
        if score < threshold:
            continue
        name, raw_category = tags_info[index]
        category = _tag_category(raw_category)
        grouped.setdefault(category, []).append(
            {"name": name, "category": category, "score": score}
        )

    result: list[dict[str, Any]] = []
    for category in ("character", "general", "meta"):
        items = grouped.get(category, [])
        items.sort(key=lambda item: (-float(item["score"]), str(item["name"])))
        result.extend(items[:limit])
    for category in sorted(set(grouped) - {"character", "general", "meta"}):
        items = grouped[category]
        items.sort(key=lambda item: (-float(item["score"]), str(item["name"])))
        result.extend(items[:limit])
    return result


def _response(request_id: Any, **payload: Any) -> None:
    message = {"id": request_id, **payload}
    sys.stdout.write(json.dumps(message, separators=(",", ":"), allow_nan=False) + "\n")
    sys.stdout.flush()


def _handle(request: dict[str, Any]) -> None:
    request_id = request.get("id")
    operation = request.get("op")

    if operation in ("ping", "status"):
        _response(request_id, ok=True, **_status_payload())
        return

    if operation == "download":
        install_model(request.get("size"))
        _response(request_id, ok=True, **_status_payload())
        return

    if operation == "delete":
        delete_model()
        _response(request_id, ok=True, **_status_payload())
        return

    if operation == "embed":
        path = request.get("path")
        if not isinstance(path, str) or not path:
            raise ValueError("embed requires a non-empty path")
        vector = embed(path)
        _response(
            request_id,
            ok=True,
            **_status_payload(),
            embedding=vector,
        )
        return

    if operation == "tag":
        path = request.get("path")
        if not isinstance(path, str) or not path:
            raise ValueError("tag requires a non-empty path")
        threshold = float(request.get("threshold", DEFAULT_TAG_THRESHOLD))
        limit = int(request.get("limit", DEFAULT_TAG_LIMIT))
        predictions = tag(path, threshold=threshold, limit=limit)
        _response(
            request_id,
            ok=True,
            **_status_payload(),
            threshold=threshold,
            limit=limit,
            tags=predictions,
        )
        return

    if operation == "shutdown":
        _response(request_id, ok=True)
        raise SystemExit(0)

    raise ValueError(f"unknown operation: {operation!r}")


def main() -> int:
    for raw_line in sys.stdin:
        raw_line = raw_line.strip()
        if not raw_line:
            continue
        request_id: Any = None
        try:
            request = json.loads(raw_line)
            if not isinstance(request, dict):
                raise ValueError("request must be a JSON object")
            request_id = request.get("id")
            _handle(request)
        except SystemExit:
            return 0
        except Exception as error:
            _log(f"request failed: {error}")
            _response(request_id, ok=False, error=str(error))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
