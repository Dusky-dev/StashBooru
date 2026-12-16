"""Opt-in, atomic Hugging Face model downloads for StashBooru workers."""
from __future__ import annotations
import hashlib
import os
from pathlib import Path
import re
import tempfile
from urllib.error import HTTPError
from urllib.request import HTTPRedirectHandler, Request, build_opener, urlopen

CHUNK = 4 * 1024 * 1024
TRUSTED = {
    "Camais03/camie-tagger-v2": {"camie-tagger-v2.onnx", "camie-tagger-v2-metadata.json"},
    # Half-size (fp16) Camie export; installed only when the user picks it.
    "Smashinfries/camie-tagger-v2-onnx-mobile": {"camie-tagger-v2-fp16.onnx"},
    "alpindale/PixAI-v1.0-INT8": {"model.safetensors", "config.json"},
}

class _NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def _expected_hash(url: str) -> str:
    # The origin's X-Linked-ETag is the LFS SHA-256 even if the signed CDN
    # destination has a different HTTP ETag.
    req = Request(url, headers={"User-Agent": "StashBooru-model-installer/1"}, method="HEAD")
    try:
        reply = build_opener(_NoRedirect).open(req, timeout=30)
    except HTTPError as error:
        if error.code not in (301, 302, 303, 307, 308):
            raise
        reply = error
    with reply:
        etag = (reply.headers.get("X-Linked-ETag") or reply.headers.get("ETag") or "").strip('"')
        if not re.fullmatch(r"[0-9a-f]{40}|[0-9a-f]{64}", etag):
            raise RuntimeError("Hugging Face did not provide a verifiable content hash")
        return etag


def fetch_model_file(
    repo: str,
    filename: str,
    destination: Path,
    *,
    revision: str = "main",
    expected_sha256: str = "",
) -> None:
    """Download one approved file. ``revision`` and ``expected_sha256`` pin a
    file to an exact commit and content when the repository is not the
    model author's own."""
    if repo not in TRUSTED or filename not in TRUSTED[repo]:
        raise ValueError("model source is not approved")
    if not re.fullmatch(r"main|[0-9a-f]{40}", revision):
        raise ValueError("model revision must be main or a commit hash")
    destination.parent.mkdir(parents=True, exist_ok=True)
    url = f"https://huggingface.co/{repo}/resolve/{revision}/{filename}?download=true"
    etag = _expected_hash(url)
    if expected_sha256 and etag != expected_sha256:
        raise RuntimeError(f"{filename} on Hugging Face is not the pinned file")
    fd, temporary = tempfile.mkstemp(prefix=destination.name + ".", suffix=".part", dir=destination.parent)
    os.close(fd)
    part = Path(temporary)
    try:
        req = Request(url, headers={"User-Agent": "StashBooru-model-installer/1"})
        with urlopen(req, timeout=120) as stream, part.open("wb") as target:
            digest = hashlib.sha256()
            total = 0
            expected = stream.headers.get("Content-Length")
            while True:
                data = stream.read(CHUNK)
                if not data:
                    break
                target.write(data)
                digest.update(data)
                total += len(data)
            if expected and expected.isdecimal() and total != int(expected):
                raise RuntimeError(f"incomplete {filename} download: {total} of {expected} bytes")
            if not total:
                raise RuntimeError(f"empty model file: {filename}")
            if len(etag) == 64 and digest.hexdigest() != etag:
                raise RuntimeError(f"SHA-256 verification failed for {filename}")
            if len(etag) == 40:
                # Small JSON files use Git's blob SHA-1 instead of LFS SHA-256.
                with part.open("rb") as source:
                    git_hash = hashlib.sha1(f"blob {total}\0".encode(), usedforsecurity=False)
                    while chunk := source.read(CHUNK):
                        git_hash.update(chunk)
                if git_hash.hexdigest() != etag:
                    raise RuntimeError(f"Git blob checksum verification failed for {filename}")
        os.replace(part, destination)
    finally:
        part.unlink(missing_ok=True)
