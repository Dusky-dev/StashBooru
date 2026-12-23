"""EVA02 model deletion and duplicate-copy cleanup (no ONNX Runtime needed)."""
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
    import visual_embedding_worker as worker
    import remote_worker_server as server


class ModelFileTests(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        root = Path(self.directory.name)
        self.cache = root / "cache" / "visual-embeddings"
        self.legacy = root / "config" / "cache" / "visual-embeddings"
        self.cache.mkdir(parents=True)
        self.legacy.mkdir(parents=True)
        (root / "config" / "config.yml").write_text("")
        self.env = patch.dict(worker.os.environ, {
            "STASH_EMBEDDING_CACHE_DIR": str(self.cache),
            "STASH_CONFIG_FILE": str(root / "config" / "config.yml"),
        }, clear=True)
        self.env.start()
        self.addCleanup(self.env.stop)
        self.size = patch.object(worker, "MODEL_SIZE_BYTES", 8)
        self.size.start()
        self.addCleanup(self.size.stop)
        self.half_size = patch.object(worker, "HALF_MODEL_SIZE_BYTES", 4)
        self.half_size.start()
        self.addCleanup(self.half_size.stop)
        self.downloads = []

        def fake_download(destination, size="full"):
            self.downloads.append(size)
            self.write(destination, b"12345678" if size == "full" else b"half")

        self.fake_download = patch.object(worker, "_download_model", side_effect=fake_download)
        self.fake_download.start()
        self.addCleanup(self.fake_download.stop)
        self.fake_tags = patch.object(worker, "_download_tags_info", side_effect=lambda p: self.write(p, b"tags"))
        self.fake_tags.start()
        self.addCleanup(self.fake_tags.stop)

    def write(self, path: Path, data: bytes = b"12345678") -> Path:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
        return path

    def test_duplicate_copy_in_legacy_folder_is_removed(self):
        keep = self.write(self.cache / worker.MODEL_FILENAME)
        duplicate = self.write(self.legacy / worker.LEGACY_MODEL_FILENAME)
        other = self.write(self.legacy / worker.MODEL_FILENAME, b"partial")
        self.assertEqual([str(duplicate)], worker.remove_duplicate_models())
        self.assertTrue(keep.exists())
        self.assertFalse(duplicate.exists())
        self.assertTrue(other.exists(), "a file of another size is not the model")

    def test_custom_model_path_is_never_deduplicated_or_deleted(self):
        self.write(self.cache / worker.MODEL_FILENAME)
        self.write(self.legacy / worker.MODEL_FILENAME)
        with patch.dict(worker.os.environ, {"STASH_EMBEDDING_MODEL_PATH": str(self.cache / worker.MODEL_FILENAME)}):
            self.assertEqual([], worker.remove_duplicate_models())
            with self.assertRaises(RuntimeError):
                worker.delete_model()
        self.assertTrue((self.legacy / worker.MODEL_FILENAME).exists())

    def test_delete_removes_model_and_tags_from_both_folders(self):
        files = [
            self.write(self.cache / worker.MODEL_FILENAME),
            self.write(self.cache / worker.TAGS_INFO_FILENAME, b"tags"),
            self.write(self.legacy / worker.LEGACY_MODEL_FILENAME),
            self.write(self.legacy / "wd-eva02-large-tagger-v3" / worker.MODEL_FILENAME),
        ]
        unrelated = self.write(self.cache / "notes.txt", b"keep")
        worker.delete_model()
        self.assertFalse(any(f.exists() for f in files))
        self.assertTrue(unrelated.exists())
        self.assertIsNone(worker._installed_model_path())

    def test_half_size_install_replaces_full_size_copies(self):
        full = self.write(self.cache / worker.MODEL_FILENAME)
        legacy = self.write(self.legacy / worker.LEGACY_MODEL_FILENAME)
        self.write(self.cache / worker.TAGS_INFO_FILENAME, b"tags")
        worker.install_model("half")
        self.assertEqual(["half"], self.downloads)
        self.assertFalse(full.exists())
        self.assertFalse(legacy.exists())
        self.assertEqual(self.cache / worker.HALF_MODEL_FILENAME, worker._installed_model_path())
        self.assertEqual("half", worker._status_payload()["model_size"])
        self.assertTrue((self.cache / worker.TAGS_INFO_FILENAME).exists(), "tags are shared by both sizes")

    def test_full_size_install_replaces_half_size(self):
        half = self.write(self.cache / worker.HALF_MODEL_FILENAME, b"half")
        worker.install_model("full")
        self.assertEqual(["full"], self.downloads)
        self.assertFalse(half.exists())
        self.assertEqual("full", worker._status_payload()["model_size"])

    def test_installing_the_installed_size_downloads_nothing(self):
        self.write(self.cache / worker.HALF_MODEL_FILENAME, b"half")
        self.write(self.cache / worker.TAGS_INFO_FILENAME, b"tags")
        worker.install_model("half")
        self.assertEqual([], self.downloads)

    def test_failed_half_size_download_keeps_full_size(self):
        full = self.write(self.cache / worker.MODEL_FILENAME)
        with patch.object(worker, "_download_model", side_effect=RuntimeError("offline")):
            with self.assertRaises(RuntimeError):
                worker.install_model("half")
        self.assertTrue(full.exists())

    def test_delete_removes_half_size_model(self):
        half = self.write(self.cache / worker.HALF_MODEL_FILENAME, b"half")
        worker.delete_model()
        self.assertFalse(half.exists())

    def test_unknown_size_is_rejected(self):
        with self.assertRaises(ValueError):
            worker.install_model("quarter")



class StartupDownloadTests(unittest.TestCase):
    """`remote_worker_server.py --download-model [--model-size ...]`."""

    def start(self, installed, *flags):
        calls = []
        status = {"installed": True, "model_path": "model.onnx"}
        with patch.object(sys, "argv", ["remote_worker_server.py", "--download-model", *flags]), \
                patch.object(server.worker, "_installed_model_path", return_value=installed), \
                patch.object(server.worker, "_installed_tags_info_path", return_value=Path("tags.csv")), \
                patch.object(server.worker, "install_model", side_effect=calls.append), \
                patch.object(server.worker, "_status_payload", return_value=status), \
                patch.object(server.worker, "ort", create=True), \
                patch.object(server, "camie", None), \
                patch.object(server, "RemoteWorkerHTTPServer"):
            self.assertEqual(0, server.main())
        return calls

    def test_requested_size_applies_when_a_model_is_installed(self):
        for size in ("half", "full"):
            self.assertEqual([size], self.start(Path("model.onnx"), "--model-size", size))

    def test_no_size_keeps_the_installed_model(self):
        self.assertEqual([], self.start(Path("model-fp16.onnx")))

    def test_no_size_installs_full_size_when_nothing_is_installed(self):
        self.assertEqual(["full"], self.start(None))


if __name__ == "__main__":
    unittest.main()
