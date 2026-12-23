#!/usr/bin/env python3
"""HTTP inference server for embeddings, tagging, conversion and optional upscaling.

The server intentionally owns no Stash metadata, embedding database, or tag
assignments. It receives image bytes, performs inference, and returns results.
"""

from __future__ import annotations

import argparse
import base64
import hashlib
import hmac
from http import HTTPStatus
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import tempfile
import threading
import select
import socket
import shutil
from typing import Any
from urllib.parse import parse_qs, urlsplit

import visual_embedding_worker as worker
import foidfinder_worker as pixai
import image_restoration_worker as restoration
import media_conversion_worker as converter
import video_overlap_worker as video_overlap

try:
    import camie_tagger_worker as camie

    _camie_import_error = ""
except Exception as error:  # Camie is deliberately optional.
    camie = None
    _camie_import_error = str(error)

def _worker_setting(name: str, default: str = "") -> str:
    """Read renamed worker settings, falling back to legacy environment names.

    An explicitly set new variable takes priority, including an empty value.
    """
    return os.environ.get(
        f"STASH_REMOTE_WORKER_{name}",
        os.environ.get(f"STASH_EMBEDDING_SERVER_{name}", default),
    )


DEFAULT_HOST = _worker_setting("HOST", "0.0.0.0")
DEFAULT_PORT = int(_worker_setting("PORT", "8000"))
DEFAULT_MAX_UPLOAD_MB = int(_worker_setting("MAX_UPLOAD_MB", "512"))
SERVER_TOKEN = _worker_setting("TOKEN").strip()

_inference_lock = threading.Lock()
_conversion_lock = threading.Lock()


def _log(message: str) -> None:
    worker._log(f"remote-server: {message}")


def _authorized(header_value: str | None) -> bool:
    if not SERVER_TOKEN:
        return True
    if not header_value or not header_value.startswith("Bearer "):
        return False
    provided = header_value[len("Bearer ") :]
    return hmac.compare_digest(provided, SERVER_TOKEN)


class RemoteWorkerHandler(BaseHTTPRequestHandler):
    server_version = "StashBooruRemoteWorker/4"

    def log_message(self, format: str, *args: Any) -> None:
        _log(format % args)

    def _send_json(self, status: HTTPStatus | int, payload: dict[str, Any]) -> None:
        data = json.dumps(payload, separators=(",", ":"), allow_nan=False).encode("utf-8")
        self.send_response(int(status))
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def _reject_unauthorized(self) -> None:
        self._send_json(HTTPStatus.UNAUTHORIZED, {"ok": False, "error": "unauthorized"})

    def _embedding_status(self) -> dict[str, Any]:
        return {
            "ok": True,
            **worker._status_payload(),
            "available_providers": worker.ort.get_available_providers(),
        }

    def _camie_status(self) -> dict[str, Any] | None:
        if camie is None:
            return None
        return {
            "ok": True,
            **camie._status_payload(),
            "available_providers": worker.ort.get_available_providers(),
        }

    def _pixai_status(self) -> dict[str, Any]:
        return {"ok": True, **pixai.status()}

    def do_GET(self) -> None:
        if not _authorized(self.headers.get("Authorization")):
            self._reject_unauthorized()
            return

        path = urlsplit(self.path).path.rstrip("/")
        if path == "/v1/video-overlap/capabilities":
            try:
                self._send_json(HTTPStatus.OK, video_overlap.capabilities())
            except Exception as error:
                self._send_json(HTTPStatus.SERVICE_UNAVAILABLE, {"error": str(error)})
            return
        if path == "/v1/convert/capabilities":
            try:
                self._send_json(HTTPStatus.OK, converter.capabilities())
            except Exception as error:
                self._send_json(HTTPStatus.SERVICE_UNAVAILABLE, {"error": str(error)})
            return
        if path == "/v1/status":
            self._send_json(HTTPStatus.OK, self._embedding_status())
            return
        if path == "/v1/restoration/capabilities":
            try:
                self._send_json(HTTPStatus.OK, restoration.capabilities())
            except Exception as error:
                self._send_json(HTTPStatus.SERVICE_UNAVAILABLE, {"error": str(error)})
            return
        if path == "/v1/pixai/status":
            self._send_json(HTTPStatus.OK, self._pixai_status())
            return
        if path == "/v1/camie/status":
            status = self._camie_status()
            if status is None:
                self._send_json(
                    HTTPStatus.SERVICE_UNAVAILABLE,
                    {
                        "ok": False,
                        "error": f"Camie worker is unavailable: {_camie_import_error or 'not installed'}",
                    },
                )
            else:
                self._send_json(HTTPStatus.OK, status)
            return

        self._send_json(HTTPStatus.NOT_FOUND, {"ok": False, "error": "not found"})

    def _read_upload_to_temp(self) -> Path | None:
        raw_length = self.headers.get("Content-Length")
        try:
            content_length = int(raw_length or "")
        except ValueError:
            content_length = -1

        max_upload_bytes = self.server.max_upload_bytes  # type: ignore[attr-defined]
        if content_length <= 0:
            self._send_json(
                HTTPStatus.LENGTH_REQUIRED,
                {"ok": False, "error": "Content-Length is required"},
            )
            return None
        if content_length > max_upload_bytes:
            self._send_json(
                HTTPStatus.REQUEST_ENTITY_TOO_LARGE,
                {
                    "ok": False,
                    "error": f"media is too large ({content_length} bytes; limit {max_upload_bytes})",
                },
            )
            return None

        temp_dir = _worker_setting("TEMP_DIR") or None
        fd, temp_name = tempfile.mkstemp(prefix="stashbooru-remote-", suffix=".img", dir=temp_dir)
        temp_path = Path(temp_name)
        try:
            remaining = content_length
            with os.fdopen(fd, "wb") as output:
                while remaining > 0:
                    chunk = self.rfile.read(min(8 * 1024 * 1024, remaining))
                    if not chunk:
                        raise RuntimeError("client disconnected before the complete image was received")
                    output.write(chunk)
                    remaining -= len(chunk)
            return temp_path
        except Exception:
            try:
                os.close(fd)
            except OSError:
                pass
            try:
                temp_path.unlink()
            except FileNotFoundError:
                pass
            raise

    def do_POST(self) -> None:
        if not _authorized(self.headers.get("Authorization")):
            self._reject_unauthorized()
            return

        parsed = urlsplit(self.path)
        path = parsed.path.rstrip("/")
        if path in ("/v1/camie/download", "/v1/camie/delete", "/v1/pixai/download", "/v1/pixai/delete"):
            # Installation runs arbitrary upstream package builds on this host:
            # never expose it through a tokenless worker.
            if not SERVER_TOKEN:
                self._send_json(HTTPStatus.FORBIDDEN, {"ok": False, "error": "configure STASH_REMOTE_WORKER_TOKEN before model management"})
                return
            if not _inference_lock.acquire(blocking=False):
                self._send_json(HTTPStatus.SERVICE_UNAVAILABLE, {"ok": False, "error": "inference worker is busy"})
                return
            try:
                if path.startswith("/v1/camie/"):
                    if camie is None:
                        raise RuntimeError(f"Camie worker unavailable: {_camie_import_error}")
                    if path.endswith("/download"):
                        size = (parse_qs(parsed.query).get("size") or ["full"])[0]
                        result = camie.install_model(size)
                    else:
                        result = camie.delete_model()
                else:
                    result = pixai.install() if path.endswith("/download") else pixai.delete()
                self._send_json(HTTPStatus.OK, {"ok": True, **result})
            except Exception as error:
                _log(f"model management failed: {error}")
                self._send_json(HTTPStatus.INTERNAL_SERVER_ERROR, {"ok": False, "error": str(error)})
            finally:
                _inference_lock.release()
            return
        if path == "/v1/video-overlap/sample":
            self._video_overlap()
            return
        if path == "/v1/convert":
            self._convert()
            return
        if path == "/v1/restoration":
            self._restoration()
            return
        if path not in ("/v1/embed", "/v1/tag", "/v1/camie/tag", "/v1/pixai/tag"):
            self._send_json(HTTPStatus.NOT_FOUND, {"ok": False, "error": "not found"})
            return

        if path == "/v1/camie/tag" and camie is None:
            self._send_json(
                HTTPStatus.SERVICE_UNAVAILABLE,
                {
                    "ok": False,
                    "error": f"Camie worker is unavailable: {_camie_import_error or 'not installed'}",
                },
            )
            return

        temp_path: Path | None = None
        try:
            temp_path = self._read_upload_to_temp()
            if temp_path is None:
                return

            with _inference_lock:
                if path == "/v1/embed":
                    embedding = worker.embed(str(temp_path))
                    payload = {
                        "ok": True,
                        **worker._status_payload(),
                        "embedding": embedding,
                    }
                elif path == "/v1/tag":
                    query = parse_qs(parsed.query)
                    threshold = float(
                        query.get("threshold", [worker.DEFAULT_TAG_THRESHOLD])[0]
                    )
                    limit = int(query.get("limit", [worker.DEFAULT_TAG_LIMIT])[0])
                    tags = worker.tag(str(temp_path), threshold=threshold, limit=limit)
                    payload = {
                        "ok": True,
                        **worker._status_payload(),
                        "threshold": threshold,
                        "limit": limit,
                        "tags": tags,
                    }
                elif path == "/v1/pixai/tag":
                    query = parse_qs(parsed.query)
                    threshold = float(query.get("threshold", [pixai.DEFAULT_THRESHOLD])[0])
                    limit = int(query.get("limit", [pixai.DEFAULT_LIMIT])[0])
                    tags = pixai.tag(str(temp_path), threshold=threshold, limit=limit)
                    payload = {"ok": True, **pixai.status(), "tags": tags}
                else:
                    assert camie is not None
                    query = parse_qs(parsed.query)
                    threshold = float(query.get("threshold", [camie.DEFAULT_THRESHOLD])[0])
                    limit = int(query.get("limit", [camie.DEFAULT_LIMIT])[0])
                    tags = camie.tag(str(temp_path), threshold=threshold, limit=limit)
                    payload = {
                        "ok": True,
                        **camie._status_payload(),
                        "threshold": threshold,
                        "tags": tags,
                    }

            self._send_json(HTTPStatus.OK, payload)
        except ValueError as error:
            _log(f"invalid inference request: {error}")
            self._send_json(HTTPStatus.BAD_REQUEST, {"ok": False, "error": str(error)})
        except Exception as error:
            _log(f"inference request failed: {error}")
            self._send_json(
                HTTPStatus.INTERNAL_SERVER_ERROR,
                {"ok": False, "error": str(error)},
            )
        finally:
            if temp_path is not None:
                try:
                    temp_path.unlink()
                except FileNotFoundError:
                    pass

    def _disconnected(self) -> bool:
        readable, _, _ = select.select([self.connection], [], [], 0)
        return bool(readable and not self.connection.recv(1, socket.MSG_PEEK))

    def _restoration(self) -> None:
        if not _conversion_lock.acquire(blocking=False):
            self._send_json(HTTPStatus.SERVICE_UNAVAILABLE, {"error": "processing worker is busy; retry later"})
            return
        inference = False
        source = None
        try:
            inference = _inference_lock.acquire(blocking=False)
            if not inference:
                self._send_json(HTTPStatus.SERVICE_UNAVAILABLE, {"error": "inference worker is busy; retry later"})
                return
            try:
                length = int(self.headers.get("Content-Length", "0"))
            except ValueError:
                length = 0
            if length <= 0 or length > restoration.MAX_BYTES:
                self._send_json(HTTPStatus.REQUEST_ENTITY_TOO_LARGE, {"error": "restoration requires a bounded upload of at most 96 MiB"})
                return
            self.connection.settimeout(30)
            source = self._read_upload_to_temp()
            if source is None:
                return
            with tempfile.TemporaryDirectory(prefix="stashbooru-restoration-", dir=source.parent) as directory:
                output = Path(directory) / "result.zip"
                restoration.process(source, output, self._disconnected)
                if self._disconnected():
                    return
                with output.open("rb") as stream:
                    checksum = hashlib.file_digest(stream, "sha256").hexdigest()
                    stream.seek(0)
                    self.send_response(HTTPStatus.OK)
                    self.send_header("Content-Type", "application/octet-stream")
                    self.send_header("Content-Length", str(output.stat().st_size))
                    self.send_header("X-Stash-Content-SHA256", checksum)
                    self.end_headers()
                    shutil.copyfileobj(stream, self.wfile, 1024 * 1024)
        except (BrokenPipeError, ConnectionResetError):
            pass
        except Exception as error:
            self._send_json(HTTPStatus.BAD_REQUEST, {"error": str(error)})
        finally:
            if source is not None:
                source.unlink(missing_ok=True)
            if inference:
                _inference_lock.release()
            _conversion_lock.release()


    def _convert(self) -> None:
        # Reject rather than queue unbounded large uploads on the worker.
        if not _conversion_lock.acquire(blocking=False):
            self._send_json(HTTPStatus.SERVICE_UNAVAILABLE, {"error": "converter is busy; retry after the current conversion"})
            return
        source = None
        try:
            raw = self.headers.get("X-Stash-Conversion-Options", "{}")
            if len(raw) > 8192:
                raise ValueError("conversion options too large")
            options = converter.options(json.loads(raw))
            source = self._read_upload_to_temp()
            if source is None:
                return
            with tempfile.TemporaryDirectory(prefix="stashbooru-converted-", dir=source.parent) as directory:
                extension = converter.FORMATS[options["format"]][1]
                output = Path(directory) / ("output." + extension)
                if options["upscaler"]:
                    # Model-based upscaling must not overlap tagging inference.
                    with _inference_lock:
                        metadata = converter.convert(source, output, options, self._disconnected)
                else:
                    metadata = converter.convert(source, output, options, self._disconnected)
                with output.open("rb") as stream:
                    digest = hashlib.md5(usedforsecurity=False)
                    while chunk := stream.read(1024 * 1024):
                        digest.update(chunk)
                    checksum = digest.hexdigest()
                    stream.seek(0)
                    self.send_response(HTTPStatus.OK)
                    self.send_header("Content-Type", "application/octet-stream")
                    self.send_header("Content-Length", str(output.stat().st_size))
                    self.send_header("X-Stash-Content-MD5", checksum)
                    self.send_header("X-Stash-Conversion", base64.b64encode(json.dumps(metadata).encode()).decode())
                    self.end_headers()
                    shutil.copyfileobj(stream, self.wfile, 1024 * 1024)
        except (BrokenPipeError, ConnectionResetError):
            pass
        except Exception as error:
            self._send_json(HTTPStatus.BAD_REQUEST, {"error": str(error)})
        finally:
            if source is not None:
                source.unlink(missing_ok=True)
            _conversion_lock.release()

    def _video_overlap(self) -> None:
        if not _conversion_lock.acquire(blocking=False):
            self._send_json(HTTPStatus.SERVICE_UNAVAILABLE, {"error": "video processor is busy; retry later"})
            return
        source = None
        try:
            raw = self.headers.get("X-Stash-Video-Options", "{}")
            if len(raw) > 1024:
                raise ValueError("video options too large")
            options = video_overlap.options(json.loads(raw))
            source = self._read_upload_to_temp()
            if source is not None:
                self._send_json(HTTPStatus.OK, video_overlap.sample(source, options, self._disconnected))
        except (BrokenPipeError, ConnectionResetError):
            pass
        except Exception as error:
            self._send_json(HTTPStatus.BAD_REQUEST, {"error": str(error)})
        finally:
            if source is not None:
                source.unlink(missing_ok=True)
            _conversion_lock.release()


class RemoteWorkerHTTPServer(ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, server_address: tuple[str, int], max_upload_bytes: int):
        super().__init__(server_address, RemoteWorkerHandler)
        self.max_upload_bytes = max_upload_bytes


def main() -> int:
    parser = argparse.ArgumentParser(description="StashBooru remote ML inference worker")
    parser.add_argument("--host", default=DEFAULT_HOST)
    parser.add_argument("--port", type=int, default=DEFAULT_PORT)
    parser.add_argument("--max-upload-mb", type=int, default=DEFAULT_MAX_UPLOAD_MB)
    parser.add_argument(
        "--download-model",
        action="store_true",
        help="download the pinned EVA02 embedding/tagging model before starting if it is not installed",
    )
    parser.add_argument(
        "--model-size",
        choices=("full", "half"),
        help="with --download-model: switch to full-size EVA02 (1.26 GB) or half-size (0.65 GB, about 17%% slower on CPU). "
             "Without it, an installed model is kept and a missing one is installed full-size",
    )
    args = parser.parse_args()

    if args.max_upload_mb <= 0:
        parser.error("--max-upload-mb must be greater than zero")

    if args.download_model:
        if args.model_size or worker._installed_model_path() is None:
            # A named size also switches an installed model to it.
            worker.install_model(args.model_size or "full")
        elif worker._installed_tags_info_path() is None:
            worker._download_tags_info(worker._tags_info_destination())

    status = worker._status_payload()
    _log(
        f"starting on {args.host}:{args.port}; installed={status['installed']}; "
        f"model_path={status['model_path']}; available_providers={worker.ort.get_available_providers()}"
    )
    if camie is not None:
        camie_status = camie._status_payload()
        _log(
            f"Camie optional tagger: installed={camie_status['installed']}; "
            f"model_path={camie_status['model_path']}; metadata_path={camie_status['metadata_path']}"
        )
    elif _camie_import_error:
        _log(f"Camie optional tagger unavailable: {_camie_import_error}")

    if not SERVER_TOKEN:
        _log("warning: STASH_REMOTE_WORKER_TOKEN is not set; server accepts unauthenticated requests")

    server = RemoteWorkerHTTPServer(
        (args.host, args.port),
        max_upload_bytes=args.max_upload_mb * 1024 * 1024,
    )
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        _log("shutting down")
    finally:
        server.server_close()
    return 0


# Maintain imports for clients using the old public class names.
VisualEmbeddingHandler = RemoteWorkerHandler
VisualEmbeddingHTTPServer = RemoteWorkerHTTPServer


if __name__ == "__main__":
    raise SystemExit(main())
