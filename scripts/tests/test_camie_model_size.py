"""Camie full-size/half-size install switching (no ONNX Runtime needed)."""
from pathlib import Path
import sys
import tempfile
import types
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
_stubs = {name: types.ModuleType(name) for name in ("numpy", "onnxruntime", "PIL", "PIL.Image", "PIL.ImageOps")}
_stubs["onnxruntime"].InferenceSession = object
_stubs["PIL"].Image = _stubs["PIL.Image"]
_stubs["PIL"].ImageOps = _stubs["PIL.ImageOps"]
with patch.dict(sys.modules, _stubs):
    import camie_tagger_worker as camie


class CamieModelSizeTests(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.cache = Path(self.directory.name)
        env = patch.dict(camie.os.environ, {"STASH_CAMIE_CACHE_DIR": str(self.cache)}, clear=True)
        env.start()
        self.addCleanup(env.stop)
        self.calls = []

        def fake_fetch(repo, filename, destination, **pins):
            self.calls.append((repo, filename, pins))
            destination.write_bytes(b"x")

        fetch = patch.object(camie, "fetch_model_file", side_effect=fake_fetch)
        fetch.start()
        self.addCleanup(fetch.stop)
        metadata = patch.object(camie, "_load_metadata", return_value=({}, {}, 1, 512))
        metadata.start()
        self.addCleanup(metadata.stop)

    def test_default_install_is_full_size(self):
        status = camie.install_model()
        self.assertEqual("full", status["model_size"])
        self.assertEqual(camie.MODEL_ID, self.calls[0][0])

    def test_half_size_is_pinned_and_replaces_full_size(self):
        (self.cache / camie.MODEL_FILENAME).write_bytes(b"full")
        (self.cache / camie.METADATA_FILENAME).write_bytes(b"{}")
        status = camie.install_model("half")
        self.assertEqual(
            [(camie.HALF_MODEL_ID, camie.HALF_MODEL_FILENAME,
              {"revision": camie.HALF_MODEL_REVISION, "expected_sha256": camie.HALF_MODEL_SHA256})],
            self.calls,
        )
        self.assertFalse((self.cache / camie.MODEL_FILENAME).exists())
        self.assertEqual("half", status["model_size"])
        self.assertEqual(str(self.cache / camie.HALF_MODEL_FILENAME), status["model_path"])

    def test_failed_half_download_keeps_full_size(self):
        full = self.cache / camie.MODEL_FILENAME
        full.write_bytes(b"full")
        with patch.object(camie, "fetch_model_file", side_effect=RuntimeError("offline")):
            with self.assertRaises(RuntimeError):
                camie.install_model("half")
        self.assertTrue(full.exists())

    def test_delete_removes_both_sizes(self):
        for name in (camie.MODEL_FILENAME, camie.HALF_MODEL_FILENAME, camie.METADATA_FILENAME):
            (self.cache / name).write_bytes(b"x")
        camie.delete_model()
        self.assertEqual([], list(self.cache.iterdir()))

    def test_unknown_size_is_rejected(self):
        with self.assertRaises(ValueError):
            camie.install_model("tiny")


if __name__ == "__main__":
    unittest.main()
