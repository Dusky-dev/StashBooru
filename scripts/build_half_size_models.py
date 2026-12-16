#!/usr/bin/env python3
"""Build the half-size (fp16) EVA02 model reproducibly and check it.

Run by .github/workflows/half-size-models.yml, which publishes the result as
the release asset visual_embedding_worker.HALF_MODEL_URL points at. The pinned
package versions in that workflow make the output byte-identical, so the file
must match HALF_MODEL_SHA256 exactly.

    python3 scripts/build_half_size_models.py OUTPUT_DIR
"""
from __future__ import annotations

import hashlib
from pathlib import Path
import sys
import urllib.request

sys.path.insert(0, str(Path(__file__).resolve().parent))
import visual_embedding_worker as worker  # noqa: E402

OUTPUT_NAME = Path(worker.HALF_MODEL_URL).name


def _sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        while chunk := handle.read(8 * 1024 * 1024):
            digest.update(chunk)
    return digest.hexdigest()


def main() -> int:
    import numpy as np
    import onnx
    import onnxruntime as ort
    from onnxconverter_common import float16

    out_dir = Path(sys.argv[1])
    out_dir.mkdir(parents=True, exist_ok=True)
    source = out_dir / "model.onnx"
    if not source.is_file() or source.stat().st_size != worker.MODEL_SIZE_BYTES:
        print(f"downloading {worker.MODEL_URL}", flush=True)
        urllib.request.urlretrieve(worker.MODEL_URL, source)
    if _sha256(source) != worker.MODEL_SHA256:
        raise SystemExit("source model does not match MODEL_SHA256")

    target = out_dir / OUTPUT_NAME
    model = float16.convert_float_to_float16(
        onnx.load(str(source)),
        keep_io_types=True,
        op_block_list=float16.DEFAULT_OP_BLOCK_LIST + ["Gemm"],
    )
    onnx.save(model, str(target))
    size, digest = target.stat().st_size, _sha256(target)
    print(f"{target.name}: {size} bytes, sha256 {digest}", flush=True)

    # Same answers as the full model on a fixed input.
    full = ort.InferenceSession(str(source), providers=["CPUExecutionProvider"])
    half = ort.InferenceSession(str(target), providers=["CPUExecutionProvider"])
    name = full.get_inputs()[0].name
    sample = np.random.RandomState(0).rand(1, 448, 448, 3).astype(np.float32) * 255
    for a, b in zip(full.run(None, {name: sample}), half.run(None, {name: sample})):
        a, b = a.ravel(), b.ravel()
        cosine = float(np.dot(a, b) / (np.linalg.norm(a) * np.linalg.norm(b)))
        print(f"output {a.shape}: cosine {cosine:.7f}", flush=True)
        if cosine < 0.9999:
            raise SystemExit("half-size output differs from the full model")

    if (size, digest) != (worker.HALF_MODEL_SIZE_BYTES, worker.HALF_MODEL_SHA256):
        raise SystemExit(
            "half-size model does not match HALF_MODEL_SIZE_BYTES/HALF_MODEL_SHA256; "
            "update both in visual_embedding_worker.py and the server if this is intended"
        )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
