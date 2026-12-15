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


if __name__ == "__main__":
    unittest.main()
