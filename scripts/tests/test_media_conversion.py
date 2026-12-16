"""Run with python3 -m unittest discover -s scripts/tests -p test_media_conversion.py."""
import contextlib
import http.client
import importlib
import json
import os
from pathlib import Path
import shutil
import sys
import struct
import tempfile
import threading
import time
import types
import unittest
import zlib
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import media_conversion_worker as converter


def write_animated_webp(path, colors, durations, size=32, loop=0):
    from PIL import Image

    def riff_chunk(name, data):
        return name + struct.pack("<I", len(data)) + data + (b"\x00" if len(data) & 1 else b"")

    def u24(value):
        return value.to_bytes(3, "little")

    has_alpha = any(len(color) == 4 and color[3] < 255 for color in colors)
    vp8x_flags = 0x02 | (0x10 if has_alpha else 0)
    chunks = [
        riff_chunk(b"VP8X", bytes([vp8x_flags]) + bytes(3) + u24(size - 1) + u24(size - 1)),
        riff_chunk(b"ANIM", bytes(4) + struct.pack("<H", loop)),
    ]
    for index, (color, duration) in enumerate(zip(colors, durations)):
        still_path = path.parent / f"fixture-frame-{index}.webp"
        mode = "RGBA" if len(color) == 4 else "RGB"
        Image.new(mode, (size, size), color).save(still_path, format="WEBP", lossless=True)
        still = still_path.read_bytes()
        still_path.unlink()
        position = 12
        image_chunks = []
        while position < len(still):
            length = int.from_bytes(still[position + 4:position + 8], "little")
            end = position + 8 + length + (length & 1)
            if still[position:position + 4] in (b"ALPH", b"VP8 ", b"VP8L"):
                image_chunks.append(still[position:end])
            position = end
        if not image_chunks:
            raise AssertionError("Pillow did not encode a still WebP frame")
        frame_header = (bytes(6) + u24(size - 1) + u24(size - 1) +
                        u24(duration) + bytes([2]))
        chunks.append(riff_chunk(b"ANMF", frame_header + b"".join(image_chunks)))

    body = b"WEBP" + b"".join(chunks)
    path.write_bytes(b"RIFF" + struct.pack("<I", len(body)) + body)


class OptionsTests(unittest.TestCase):
    def test_trial_identity_changes_with_worker_code_and_codec_versions(self):
        with patch.object(converter, "run", return_value="codec version one"):
            first = converter.toolchain_signature()
            self.assertEqual(first, converter.toolchain_signature())
        with patch.object(converter, "run", return_value="codec version two"):
            self.assertNotEqual(first, converter.toolchain_signature())
        with patch.object(converter, "run", return_value="codec version one"), \
                patch.object(Path, "read_bytes", return_value=b"changed worker code"):
            self.assertNotEqual(first, converter.toolchain_signature())

    def test_reject_invalid_controls(self):
        for value in ({"format": "sh"}, {"effort": 10}, {"effort": 2.5}, {"quality": True},
                      {"quality": float("nan")}, {"distance": -1}, {"hardware": "cuda;exit"},
                      {"fasterDecoding": 5}, {"fasterDecoding": True},
                      {"decodingSpeed": 5}, {"decodingSpeed": True},
                      {"format": "av1-mp4", "decodingSpeed": 2},
                      {"format": "webp", "decodingSpeed": 1},
                      {"format": "ajxl", "decodingSpeed": 1, "fasterDecoding": 2},
                      {"command": "ls"}):
            with self.subTest(value=value), self.assertRaises(ValueError):
                converter.options(value)
        for value in ({"upscaler": "shell"}, {"upscaleScale": True}, {"upscaleScale": 3}):
            with self.assertRaises(ValueError):
                converter.options(value)

    def test_encoder_presence_is_not_gpu_support(self):
        with patch.object(converter, "run", side_effect=RuntimeError("no supported device")):
            self.assertFalse(converter.gpu_usable("av1_nvenc"))

    def test_quality_scale_and_legacy_distance(self):
        for quality, distance in ((100, 0), (90, 1), (80, 1.9), (30, 6.4), (0, 25)):
            with self.subTest(quality=quality):
                self.assertAlmostEqual(converter.options({"format": "jxl", "quality": quality})["distance"], distance)
        self.assertEqual(converter.options({"quality": 80, "distance": 0})["distance"], 0)
        self.assertEqual(converter.options({})["hardware"], "auto")

    def test_generic_and_legacy_jxl_decode_speed_options(self):
        options = converter.options({"format": "ajxl", "decodingSpeed": 3})
        args = converter.jxl_encoder_args(Path("in.png"), Path("out.jxl"), options)
        self.assertIn("--faster_decoding=3", args)
        options = converter.options({"format": "ajxl", "fasterDecoding": 2})
        args = converter.jxl_encoder_args(Path("in.png"), Path("out.jxl"), options)
        self.assertIn("--faster_decoding=2", args)
        options = converter.options({"format": "ajxl", "decodingSpeed": 0})
        args = converter.jxl_encoder_args(Path("in.png"), Path("out.jxl"), options)
        self.assertFalse(any(a.startswith("--faster_decoding=") for a in args))

    def test_decode_speed_is_advertised_only_when_codec_supports_it(self):
        for help_output, advertised in (
            (b"Usage: cjxl --faster_decoding=0..4", True),
            (b"Usage: cjxl --distance --effort", False),
        ):
            with self.subTest(advertised=advertised), \
                 patch.object(converter, "_capabilities_cache", None), \
                 patch.object(converter, "aom_decoding_speed_usable", return_value=False), \
                 patch.object(converter.shutil, "which", side_effect=lambda name: "/usr/bin/cjxl" if name == "cjxl" else "/usr/bin/djxl" if name == "djxl" else None), \
                 patch.object(converter, "run", side_effect=lambda args, **kwargs: "" if args[0] == "ffmpeg" else "libjxl 0.11"), \
                 patch.object(converter.subprocess, "run", return_value=types.SimpleNamespace(stdout=help_output)):
                caps = converter.capabilities(probe_gpu=False)
            ajxl = next(f for f in caps["formats"] if f["id"] == "ajxl")
            self.assertEqual("fasterDecoding" in ajxl["controls"], advertised)
            self.assertEqual("decodingSpeed" in ajxl["controls"], advertised)
            self.assertEqual(ajxl["decodingSpeedLevels"], 4 if advertised else 0)

    def test_av1_decode_speed_requires_an_actual_libaom_probe(self):
        for advertised in (True, False):
            with self.subTest(advertised=advertised), \
                 patch.object(converter, "_capabilities_cache", None), \
                 patch.object(converter.shutil, "which", return_value=None), \
                 patch.object(converter, "run", side_effect=lambda args, **kwargs: " V..... libaom-av1" if args[0] == converter.FFMPEG else (_ for _ in ()).throw(RuntimeError("missing"))), \
                 patch.object(converter, "aom_decoding_speed_usable", return_value=advertised):
                caps = converter.capabilities(probe_gpu=False)
            for format_id in ("av1-mp4", "av1-mkv", "av1-webm", "avif"):
                with self.subTest(format=format_id):
                    output = next(f for f in caps["formats"] if f["id"] == format_id)
                    self.assertEqual("decodingSpeed" in output["controls"], advertised)
                    self.assertEqual(output["decodingSpeedLevels"], 1 if advertised else 0)

    def test_libaom_decode_speed_option_and_effort_range(self):
        enabled = converter.options({"format": "av1-mp4", "decodingSpeed": 1, "effort": 9})
        args = converter.video_quality("libaom-av1", enabled)
        self.assertIn("enable-low-complexity-decode=1", args)
        self.assertEqual(args[args.index("-cpu-used") + 1], "1")
        faster = converter.options({"format": "av1-mp4", "decodingSpeed": 1, "effort": 1})
        args = converter.video_quality("libaom-av1", faster)
        self.assertEqual(args[args.index("-cpu-used") + 1], "3")


@unittest.skipUnless(shutil.which("ffmpeg") and shutil.which("ffprobe"), "FFmpeg required")
class EncodeTests(unittest.TestCase):
    def setUp(self):
        from PIL import Image
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.root = Path(self.directory.name)
        self.frames = [Image.new("RGB", (128, 128), color) for color in ("red", "green", "blue")]
        self.frames[0].save(self.root / "still.png")
        self.frames[0].save(self.root / "animation.gif", save_all=True, append_images=self.frames[1:],
                            duration=[100, 200, 300], loop=0)

    def convert(self, source, fmt, **options):
        output = self.root / ("out-" + fmt + "." + converter.FORMATS[fmt][1])
        result = converter.convert(self.root / source, output, {"format": fmt, "effort": 3, **options})
        self.assertTrue(output.is_file())
        self.assertGreater(result["size"], 0)
        self.assertEqual(result["signature"], converter.toolchain_signature())
        return result, output

    @unittest.skipUnless(shutil.which("cjxl") and shutil.which("djxl"), "libjxl tools required")
    def test_still_jxl_and_png_choices_keep_animation(self):
        # JPEG XL and PNG are one choice each, like WebP: an animated source
        # becomes AJXL/APNG even when the request named the still format.
        write_animated_webp(self.root / "anim.webp", [(255, 0, 0), (0, 0, 255)], [100, 200])
        for fmt, animated in (("jxl", "ajxl"), ("png", "apng")):
            result, _ = self.convert("anim.webp", fmt)
            self.assertEqual(result["frames"], 2, fmt)
            self.assertAlmostEqual(result["duration"], 0.3, delta=0.01, msg=fmt)

    def test_ajxl_keeps_length_of_30fps_clip_without_pillow_timing(self):
        # Pillow cannot time video clips or AVIF; container timestamps must
        # still round cumulatively (33/34 ms) instead of truncating to 33 ms.
        clip = self.root / "clip.mp4"
        converter.run(converter.ffmpeg_prefix() + ["-f", "lavfi", "-i",
            "testsrc=size=64x64:rate=30:duration=0.4", "-pix_fmt", "yuv420p", str(clip)])
        result, _ = self.convert("clip.mp4", "ajxl")
        self.assertEqual(result["frames"], 12)
        self.assertAlmostEqual(result["duration"], 0.4, delta=0.0015)

    def test_packet_durations_scan_stops_when_cancelled(self):
        # A long clip's packet list is scanned in one pass and polls cancellation.
        def fake_run(args, cancelled=None, stdout_file=None, **_):
            stdout_file.write(b"".join(b"%.6f,0.033333\n" % (i / 30) for i in range(5000)))
            return ""

        checks = []

        def cancelled():
            checks.append(1)
            return len(checks) > 2

        with patch.object(converter, "run", fake_run):
            self.assertEqual(len(converter.packet_durations(Path("clip.mp4"), 5000)), 5000)
            with self.assertRaisesRegex(RuntimeError, "cancelled"):
                converter.packet_durations(Path("clip.mp4"), 5000, cancelled)
        self.assertEqual(len(checks), 3)

    def test_mainstream_still_outputs(self):
        caps = converter.capabilities(probe_gpu=False)
        for fmt in ("jxl", "jpeg", "png", "webp", "avif", "tiff", "bmp"):
            if not next(f for f in caps["formats"] if f["id"] == fmt)["available"]:
                continue
            with self.subTest(format=fmt):
                result, _ = self.convert("still.png", fmt)
                self.assertEqual((result["width"], result["height"], result["frames"]), (128, 128, 1))

    def test_jxl_retry_normalizes_still_pixels_without_losing_alpha_or_depth(self):
        from PIL import Image

        sources = [
            (self.root / "retry-alpha.png", Image.new("RGBA", (32, 32), (12, 34, 56, 78))),
            (self.root / "retry-16bit.png", Image.new("I;16", (32, 32), 32768)),
        ]
        for source, image in sources:
            with self.subTest(source=source.name):
                image.save(source)
                before = converter.probe(source)
                retry_dir = self.root / ("retry-" + source.stem)
                retry_dir.mkdir()
                normalized = converter.jxl_retry_input(source, retry_dir, before)
                after = converter.probe(normalized)
                self.assertEqual((after["width"], after["height"], after["frames"]), (32, 32, 1))
                if before["alpha"]:
                    self.assertTrue(after["alpha"])
                if converter.high_bit_depth_pix_fmt(before["pixelFormat"]):
                    self.assertTrue(converter.high_bit_depth_pix_fmt(after["pixelFormat"]))

    def test_jxl_packed_rgb_depth_detection(self):
        for pixel_format in ("gray16be", "rgb48be", "rgba64be", "gbrp16le",
                             "yuv420p10le"):
            with self.subTest(pixel_format=pixel_format):
                self.assertTrue(converter.high_bit_depth_pix_fmt(pixel_format))
        for pixel_format in ("rgb24", "rgba", "yuv420p", "pal8"):
            with self.subTest(pixel_format=pixel_format):
                self.assertFalse(converter.high_bit_depth_pix_fmt(pixel_format))

    def test_jxl_retry_normalizes_animated_frames_and_timing(self):
        source = self.root / "animation.gif"
        before = converter.probe(source)
        directory = self.root / "retry-animated"
        directory.mkdir()
        normalized = converter.jxl_retry_input(source, directory, before)
        after = converter.probe(normalized)
        self.assertEqual(after["frames"], before["frames"])
        self.assertEqual(after["plays"], before["plays"])
        self.assertEqual(len(after["durations"]), len(before["durations"]))
        self.assertAlmostEqual(after["duration"], before["duration"], delta=0.01)

    @unittest.skipUnless(shutil.which("cjxl") and shutil.which("djxl"), "libjxl tools required")
    def test_jxl_retries_only_pixel_decode_failure_for_still_and_animation(self):
        actual_run = converter.run
        for source, fmt in (("still.png", "jxl"), ("animation.gif", "ajxl")):
            with self.subTest(source=source):
                attempts = []

                def inject_failure(args, *positional, **keywords):
                    if len(args) >= 3 and args[0] == "cjxl" and args[2].endswith(".jxl"):
                        attempts.append(args[1])
                        if len(attempts) == 1:
                            Path(args[2]).write_bytes(b"partial failed encode")
                            raise RuntimeError("JPEG XL encoder v0.11.2\nGetting pixel data failed.")
                    return actual_run(args, *positional, **keywords)

                with patch.object(converter, "run", side_effect=inject_failure):
                    result, output = self.convert(source, fmt, quality=100)
                self.assertEqual(len(attempts), 2)
                self.assertIn("jxl-retry", attempts[1])
                self.assertEqual(result["frames"], 1 if fmt == "jxl" else 3)
                output.unlink()

    @unittest.skipUnless(shutil.which("cjxl") and shutil.which("djxl"), "libjxl tools required")
    def test_jxl_retry_failure_keeps_stash_source_and_removes_output(self):
        source = self.root / "still.png"
        original = source.read_bytes()
        output = self.root / "retry-failed.jxl"
        actual_run = converter.run
        attempts = []

        def fail_both_attempts(args, *positional, **keywords):
            if len(args) >= 3 and args[0] == "cjxl" and args[2].endswith(".jxl"):
                attempts.append(args[1])
                Path(args[2]).write_bytes(b"partial failed encode")
                raise RuntimeError("JPEG XL encoder v0.11.2\\nGetting pixel data failed.")
            return actual_run(args, *positional, **keywords)

        with patch.object(converter, "run", side_effect=fail_both_attempts):
            with self.assertRaisesRegex(RuntimeError, "PNG/APNG retry failed"):
                converter.convert(source, output, {"format": "jxl"})
        self.assertEqual(len(attempts), 2)
        self.assertFalse(output.exists())
        self.assertEqual(source.read_bytes(), original)

    @unittest.skipUnless(shutil.which("cjxl") and shutil.which("djxl"), "libjxl tools required")
    def test_jxl_does_not_retry_unrelated_errors_or_keep_partial_output(self):
        original = (self.root / "still.png").read_bytes()
        output = self.root / "failed.jxl"
        actual_run = converter.run
        attempts = []

        def inject_failure(args, *positional, **keywords):
            if len(args) >= 3 and args[0] == "cjxl" and args[2].endswith(".jxl"):
                attempts.append(args[1])
                Path(args[2]).write_bytes(b"partial failed encode")
                raise RuntimeError("cjxl could not allocate memory")
            return actual_run(args, *positional, **keywords)

        with patch.object(converter, "run", side_effect=inject_failure):
            with self.assertRaisesRegex(RuntimeError, "could not allocate memory"):
                converter.convert(self.root / "still.png", output, {"format": "jxl"})
        self.assertEqual(len(attempts), 1)
        self.assertFalse(output.exists())
        self.assertEqual((self.root / "still.png").read_bytes(), original)

    def test_gpu_upscale_uses_cpu_image_encoder(self):
        from PIL import Image

        def fake_upscale(source, output, options, width, height, run, cancelled):
            self.assertEqual(options["hardware"], "gpu")
            with Image.open(source) as image:
                image.resize((width * 2, height * 2)).save(output)

        for model in ("waifu2x", "seedvr2"):
            with self.subTest(model=model), patch.object(converter.upscaler, "upscale", side_effect=fake_upscale):
                result, output = self.convert("still.png", "png", hardware="gpu", upscaler=model, upscaleScale=2)
                self.assertEqual((result["width"], result["height"]), (256, 256))
                self.assertEqual(result["encoder"], "png")
                self.assertEqual(result["upscaler"], model)
                output.unlink()

    def test_conversion_without_upscale_still_requires_requested_gpu_encoder(self):
        with self.assertRaisesRegex(ValueError, "png has no working gpu encoder"):
            self.convert("still.png", "png", hardware="gpu")

    def test_variable_frame_delays(self):
        for fmt in ("gif", "apng", "webp", "av1-mp4", "av1-mkv", "av1-webm", "h264", "hevc", "vp9", "mov"):
            with self.subTest(format=fmt):
                result, _ = self.convert("animation.gif", fmt)
                self.assertEqual(result["frames"], 3)
                self.assertAlmostEqual(result["duration"], 0.6, delta=0.025)

    def test_zero_delay_frames_are_normalized_before_encoding(self):
        from PIL import Image

        colors = [(255, 0, 0), (0, 255, 0), (0, 0, 255)]
        cases = (("gif", 0), ("apng", 2), ("webp", 2))
        for fmt, plays in cases:
            with self.subTest(format=fmt):
                source = self.root / f"zero-delay.{fmt}"
                frames = [Image.new("RGB", (24, 24), color) for color in colors]
                if fmt == "gif":
                    frames[0].save(source, format="GIF", save_all=True, append_images=frames[1:],
                                   duration=[0, 100, 200], loop=0)
                elif fmt == "apng":
                    frames[0].save(source, format="PNG", save_all=True, append_images=frames[1:],
                                   duration=[0, 100, 200], loop=plays)
                else:
                    write_animated_webp(source, colors, [0, 100, 200], loop=plays)

                with Image.open(source) as original:
                    self.assertEqual(original.n_frames, 3)
                    self.assertIn(original.info.get("duration"), (None, 0))

                prepared_dir = self.root / f"prepared-{fmt}"
                prepared_dir.mkdir()
                prepared = converter.prepare_input(source, prepared_dir)
                self.assertNotEqual(prepared, source)
                metadata = converter.animation_metadata(prepared)
                self.assertEqual(metadata["frames"], 3)
                self.assertEqual(metadata["durations"], [0.01, 0.1, 0.2])
                self.assertEqual(metadata["plays"], plays)

    def test_animated_webp_preserves_repeated_frames_and_timing(self):
        caps = converter.capabilities(probe_gpu=False)
        webp = next(f for f in caps["formats"] if f["id"] == "webp")
        if not converter.pillow_webp_available() or "libwebp_anim" not in webp["cpu"]:
            self.skipTest("Pillow WebP and FFmpeg WebP encoders are required")

        cases = (
            ("repeated", [(255, 0, 0), (255, 0, 0), (0, 0, 255), (0, 0, 255)], [100, 200, 300, 400]),
            ("long-final-hold", [(255, 0, 0), (0, 255, 0), (0, 0, 255), (255, 255, 0)], [1000, 1000, 1000, 5500]),
        )
        for name, colors, delays in cases:
            with self.subTest(case=name):
                source = self.root / f"{name}.webp"
                output = self.root / f"{name}-converted.webp"
                write_animated_webp(source, colors, delays)
                source_metadata = converter.animation_metadata(source)
                self.assertEqual(source_metadata["frames"], 4)
                with patch.object(converter, "MAX_DECODED_WEBP_FRAME_BYTES", 6 * 1024):
                    result = converter.convert(source, output, {
                        "format": "webp", "hardware": "cpu", "quality": 100,
                        "effort": 3, "lossless": True,
                    })
                output_metadata = converter.animation_metadata(output)
                self.assertEqual(output_metadata["frames"], 4)
                self.assertEqual(output_metadata["durations"], source_metadata["durations"])
                self.assertEqual(output_metadata["plays"], source_metadata["plays"])
                self.assertEqual(result["frames"], 4)
                self.assertAlmostEqual(result["duration"], sum(delays) / 1000, delta=0.001)

    def test_animated_webp_preserves_transparency_and_finite_loop_count(self):
        caps = converter.capabilities(probe_gpu=False)
        webp = next(f for f in caps["formats"] if f["id"] == "webp")
        if not converter.pillow_webp_available() or "libwebp_anim" not in webp["cpu"]:
            self.skipTest("Pillow WebP and FFmpeg WebP encoders are required")
        source = self.root / "transparent.webp"
        output = self.root / "transparent-converted.webp"
        write_animated_webp(source, [(255, 0, 0, 0), (0, 255, 0, 255)], [100, 200], loop=3)
        result = converter.convert(source, output, {
            "format": "webp", "hardware": "cpu", "quality": 100,
            "effort": 3, "lossless": True,
        })
        source_metadata = converter.animation_metadata(source)
        output_metadata = converter.animation_metadata(output)
        self.assertTrue(source_metadata["alpha"])
        self.assertTrue(output_metadata["alpha"])
        self.assertEqual(output_metadata["frames"], source_metadata["frames"])
        self.assertEqual(output_metadata["plays"], 3)
        self.assertEqual(result["frames"], source_metadata["frames"])

    def test_animated_webp_conversion_preserves_embedded_metadata(self):
        from PIL import Image
        caps = converter.capabilities(probe_gpu=False)
        webp = next(f for f in caps["formats"] if f["id"] == "webp")
        if not converter.pillow_webp_available() or "libwebp_anim" not in webp["cpu"]:
            self.skipTest("Pillow WebP and FFmpeg WebP encoders are required")
        source = self.root / "metadata.webp"
        output = self.root / "metadata-converted.webp"
        metadata = {
            "icc_profile": b"synthetic ICC profile metadata",
            "exif": b"Exif\x00\x00synthetic EXIF metadata",
            "xmp": b"<xmpmeta>synthetic XMP metadata</xmpmeta>",
        }
        frames = [Image.new("RGB", (32, 32), color) for color in ("red", "green", "blue")]
        frames[0].save(source, format="WEBP", save_all=True, append_images=frames[1:],
                       duration=[100, 200, 300], loop=1, lossless=True, **metadata)
        result = converter.convert(source, output, {
            "format": "webp", "hardware": "cpu", "quality": 100,
            "effort": 3, "lossless": True,
        })
        with Image.open(source) as original, Image.open(output) as converted:
            for key, value in metadata.items():
                self.assertEqual(converted.info.get(key), original.info.get(key))
            self.assertEqual(converted.info["loop"], original.info["loop"])
        self.assertEqual(result["videoCodec"], "webp")

    def test_animated_jxl_round_trip(self):
        caps = converter.capabilities(probe_gpu=False)
        if not next(f for f in caps["formats"] if f["id"] == "ajxl")["available"]:
            self.skipTest("cjxl and djxl required")
        result, output = self.convert("animation.gif", "ajxl")
        self.assertEqual(result["frames"], 3)
        self.assertAlmostEqual(result["duration"], 0.6)
        result, _ = self.convert(output.name, "apng")
        self.assertEqual(result["frames"], 3)

    def test_fast_gif_to_jxl_preserves_frame_delays(self):
        if not (shutil.which("cjxl") and shutil.which("djxl")):
            self.skipTest("cjxl and djxl required")
        from PIL import Image
        frames = [Image.new("RGB", (32, 32), ((i * 17) % 256, (i * 31) % 256, (i * 47) % 256)) for i in range(20)]
        source = self.root / "fast.gif"
        frames[0].save(source, save_all=True, append_images=frames[1:], duration=20, loop=0)
        result, output = self.convert(source.name, "ajxl", hardware="cpu")
        self.assertEqual(result["frames"], 20)
        self.assertAlmostEqual(result["duration"], 0.4, delta=0.011)
        decoded_dir = self.root / "fast-jxl-decoded"
        decoded_dir.mkdir()
        decoded = converter.prepare_input(output, decoded_dir)
        timing = converter.animation_metadata(decoded)
        self.assertEqual(timing["frames"], 20)
        self.assertAlmostEqual(timing["duration"], 0.4, delta=0.011)
        for delay in timing["durations"]:
            self.assertAlmostEqual(delay, 0.02, delta=0.011)

    def test_gif_to_jxl_average_rate_includes_final_hold(self):
        if not (shutil.which("cjxl") and shutil.which("djxl")):
            self.skipTest("cjxl and djxl required")
        from PIL import Image
        frames = [Image.new("RGB", (32, 32), ((i * 13) % 256, (i * 31) % 256, (i * 47) % 256)) for i in range(120)]
        for name, delays in (("constant", [40] * 120), ("final-hold", [40] * 119 + [260])):
            with self.subTest(timing=name):
                source = self.root / (name + ".gif")
                frames[0].save(source, save_all=True, append_images=frames[1:], duration=delays, loop=0)
                before = converter.probe(source)
                result, output = self.convert(source.name, "ajxl", hardware="cpu")
                decoded_dir = self.root / name
                decoded_dir.mkdir()
                after = converter.animation_metadata(converter.prepare_input(output, decoded_dir))
                self.assertEqual(after["durations"], before["durations"])
                expected_rate = 120 / (sum(delays) / 1000)
                self.assertAlmostEqual(before["frameRate"], expected_rate)
                self.assertAlmostEqual(result["frameRate"], expected_rate)
                self.assertAlmostEqual(after["duration"], before["duration"])
                output.unlink()

    def test_jxl_quality_100_preserves_pixels(self):
        if not (shutil.which("cjxl") and shutil.which("djxl")):
            self.skipTest("cjxl and djxl required")
        from PIL import Image
        source = Image.new("RGB", (128, 128))
        source.putdata([((x * 17 + y) % 256, (y * 29 + x) % 256, (x * y) % 256)
                        for y in range(128) for x in range(128)])
        source.save(self.root / "pixels.png")
        _, output = self.convert("pixels.png", "jxl", quality=100)
        decoded_dir = self.root / "decoded"
        decoded_dir.mkdir()
        decoded = converter.prepare_input(output, decoded_dir)
        with Image.open(decoded) as image:
            self.assertEqual(source.tobytes(), image.convert("RGB").tobytes())

    def test_fractional_apng_timing_does_not_accumulate_jxl_rounding(self):
        if not (shutil.which("cjxl") and shutil.which("djxl")):
            self.skipTest("cjxl and djxl required")
        from PIL import Image
        frames = [Image.new("RGB", (32, 32), ((i * 11) % 256, (i * 23) % 256, (i * 7) % 256)) for i in range(120)]
        source = self.root / "fractional.png"
        frames[0].save(source, save_all=True, append_images=frames[1:], duration=33, loop=0)
        raw = source.read_bytes()
        chunks, position = [raw[:8]], 8
        while position < len(raw):
            length = int.from_bytes(raw[position:position + 4], "big")
            chunk = bytearray(raw[position + 4:position + 8 + length])
            position += length + 12
            if chunk[:4] == b"fcTL":
                chunk[24:28] = struct.pack(">HH", 1, 30)
            chunks.append(struct.pack(">I", length) + chunk + struct.pack(">I", zlib.crc32(chunk)))
        source.write_bytes(b"".join(chunks))
        original = source.read_bytes()
        result, _ = self.convert(source.name, "ajxl", hardware="cpu")
        self.assertEqual(result["frames"], 120)
        self.assertAlmostEqual(result["duration"], 4, delta=0.001)
        self.assertEqual(source.read_bytes(), original)

    def test_video_duration_excludes_trailing_audio(self):
        source = self.root / "trailing-audio.mkv"
        converter.run(converter.ffmpeg_prefix() + ["-f", "lavfi", "-i", "testsrc2=size=128x128:rate=25:duration=0.6",
                      "-f", "lavfi", "-i", "sine=frequency=440:duration=1.2", "-c:v", "libx264", "-c:a", "pcm_s16le", str(source)])
        result, _ = self.convert(source.name, "av1-mp4", hardware="cpu")
        self.assertEqual(result["frames"], 15)
        self.assertEqual(result["audioStreams"], 1)
        self.assertAlmostEqual(result["duration"], 0.6, delta=0.002)

    def test_optional_upscaling_verifies_size_and_rejects_animation(self):
        from PIL import Image
        def enlarge(source, output, options, width, height, run, cancelled):
            with Image.open(source) as image:
                image.resize((width * 2, height * 2)).save(output)
        with patch.object(converter.upscaler, "upscale", side_effect=enlarge):
            result, _ = self.convert("still.png", "webp", upscaler="waifu2x", upscaleScale=2)
            self.assertEqual((result["width"], result["height"], result["frames"]), (256, 256, 1))
            self.assertEqual(result["upscaler"], "waifu2x")
            with self.assertRaisesRegex(ValueError, "still images only"):
                converter.convert(self.root / "animation.gif", self.root / "upscaled.gif", {"format": "gif", "upscaler": "seedvr2"})
            with self.assertRaisesRegex(RuntimeError, "expected"):
                converter.convert(self.root / "still.png", self.root / "wrong-size.png", {"format": "png", "upscaler": "waifu2x", "upscaleScale": 4})
            self.assertFalse((self.root / "wrong-size.png").exists())

    @unittest.skipUnless(os.name == "posix", "executable CLI fixture requires POSIX")
    def test_waifu_cli_cpu_fallback_and_codec_pipeline(self):
        executable = self.root / "waifu fixture"
        executable.write_text("#!/usr/bin/env python3\nimport sys\nfrom PIL import Image\na=sys.argv[1:]\n"
                              "if '-g' not in a: sys.exit(1)\n"
                              "assert a[a.index('-g')+1]=='-1'\n"
                              "im=Image.open(a[a.index('-i')+1]); s=int(a[a.index('-s')+1])\n"
                              "im.resize((im.width*s,im.height*s)).save(a[a.index('-o')+1])\n")
        executable.chmod(0o700)
        models = self.root / "fixture models"
        models.mkdir()
        (models / "fixture.param").write_text("test fixture, not model weights")
        (models / "fixture.bin").write_bytes(b"test fixture")
        with patch.dict(os.environ, {"STASH_WAIFU2X": str(executable), "STASH_WAIFU2X_MODELS": str(models)}):
            result, _ = self.convert("still.png", "png", upscaler="waifu2x", upscaleScale=2, hardware="auto")
            self.assertEqual((result["width"], result["height"]), (256, 256))

    def test_seed_cli_requires_installed_models_and_runs_offline(self):
        cli = self.root / "inference_cli.py"
        cli.write_text("# CLI fixture\n")
        models = self.root / "seed-models"
        models.mkdir()
        with patch.dict(os.environ, {"STASH_SEEDVR2_CLI": str(cli), "STASH_SEEDVR2_MODELS": str(models), "STASH_SEEDVR2_MODEL": "test.safetensors"}):
            opts = converter.options({"upscaler": "seedvr2", "upscaleScale": 2})
            with self.assertRaisesRegex(ValueError, "downloaded"):
                converter.upscaler.upscale(self.root / "still.png", self.root / "seed.png", opts, 128, 128, converter.run)
            for name in ("test.safetensors", "ema_vae_fp16.safetensors"):
                (models / name).write_bytes(b"test fixture")
            calls = []
            def record(args, cancelled, **kwargs):
                calls.append((args, kwargs))
            converter.upscaler.upscale(self.root / "still.png", self.root / "seed.png", opts, 128, 128, record)
            self.assertEqual(len(calls), 1)
            self.assertTrue(calls[0][1]["offline_models"])
            self.assertEqual(calls[0][0][calls[0][0].index("--resolution") + 1], "256")

    @unittest.skipUnless(os.name == "posix" and Path("/proc").exists(), "Linux process-tree assertion")
    def test_http_cancellation_stops_child_processes(self):
        pid_file = self.root / "child.pid"
        script = "import subprocess,sys,time; from pathlib import Path; p=subprocess.Popen([sys.executable,'-c','import time; time.sleep(30)']); Path(sys.argv[1]).write_text(str(p.pid)); time.sleep(30)"
        with self.assertRaisesRegex(RuntimeError, "cancelled"):
            converter.run([sys.executable, "-c", script, str(pid_file)], cancelled=pid_file.exists, timeout=5)
        pid = int(pid_file.read_text())
        status = Path(f"/proc/{pid}/stat")

        def process_state():
            try:
                return status.read_text().split()[2]
            except (FileNotFoundError, ProcessLookupError):
                # A process can disappear between exists() and read_text().
                return None

        deadline = time.monotonic() + 2
        state = process_state()
        while state not in (None, "Z") and time.monotonic() < deadline:
            time.sleep(0.02)
            state = process_state()
        self.assertIn(state, (None, "Z"))

    def test_finite_loop_count_is_preserved_or_output_rejected(self):
        from PIL import Image
        self.frames[0].save(self.root / "finite.gif", save_all=True, append_images=self.frames[1:],
                            duration=[100, 200, 300], loop=2)
        for fmt in ("gif", "apng", "webp"):
            with self.subTest(format=fmt):
                _, output = self.convert("finite.gif", fmt)
                with Image.open(output) as image:
                    self.assertEqual(image.info["loop"], 2 if fmt == "gif" else 3)
        if shutil.which("cjxl") and shutil.which("djxl"):
            try:
                self.convert("finite.gif", "ajxl")
            except RuntimeError as error:
                self.assertIn("loop count changed", str(error))
                self.assertFalse((self.root / "out-ajxl.jxl").exists())

    def test_refuses_to_flatten_animation_or_overwrite(self):
        original = (self.root / "animation.gif").read_bytes()
        with self.assertRaisesRegex(ValueError, "discard frames"):
            self.convert("animation.gif", "jpeg")
        self.assertEqual((self.root / "animation.gif").read_bytes(), original)
        with self.assertRaisesRegex(ValueError, "already exists"):
            converter.convert(self.root / "animation.gif", self.root / "still.png", {"format": "png"})

    def test_audio_preservation_and_explicit_drop(self):
        source = self.root / "audio.mp4"
        converter.run(converter.ffmpeg_prefix() + ["-f", "lavfi", "-i", "testsrc2=size=128x128:rate=10:duration=0.6",
                      "-f", "lavfi", "-i", "sine=frequency=400:duration=0.6", "-c:v", "libx264", "-c:a", "aac", str(source)])
        result, _ = self.convert(source.name, "av1-mp4")
        self.assertEqual(result["audioStreams"], 1)
        with self.assertRaisesRegex(ValueError, "cannot contain audio"):
            self.convert(source.name, "apng")

    def test_no_network_playlists(self):
        source = self.root / "playlist.m3u8"
        source.write_text("#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:1,\nhttp://127.0.0.1/should-not-be-read\n#EXT-X-ENDLIST\n")
        with self.assertRaises(RuntimeError):
            self.convert(source.name, "h264")

    def test_auto_uses_cpu_when_hardware_cannot_keep_bit_depth(self):
        source = self.root / "ten-bit.mkv"
        converter.run(converter.ffmpeg_prefix() + ["-f", "lavfi", "-i",
                      "testsrc2=size=128x128:rate=10:duration=0.6,format=yuv420p10le",
                      "-c:v", "ffv1", str(source)])
        caps = {"formats": [{"id": "h264", "cpu": ["libx264"], "gpu": ["h264_nvenc"]}]}
        with patch.object(converter, "capabilities", return_value=caps):
            result, _ = self.convert(source.name, "h264", hardware="auto")
            self.assertEqual(result["encoder"], "libx264")
            self.assertIn("10", result["pixelFormat"])
            with self.assertRaisesRegex(ValueError, "cannot preserve high bit depth"):
                converter.convert(source, self.root / "gpu.mp4", {"format": "h264", "hardware": "gpu"})

    def test_remote_uses_existing_auth_and_streams_verified_output(self):
        # ML dependencies are irrelevant to the converter HTTP contract.
        stub = types.SimpleNamespace(_log=lambda message: None)
        with patch.dict(sys.modules, {"visual_embedding_worker": stub, "camie_tagger_worker": stub}):
            server_module = importlib.import_module("remote_worker_server")
        with patch.object(server_module, "SERVER_TOKEN", "test-secret"):
            server = server_module.RemoteWorkerHTTPServer(("127.0.0.1", 0), 1024 * 1024)
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            self.addCleanup(server.server_close)
            self.addCleanup(server.shutdown)
            with contextlib.closing(http.client.HTTPConnection("127.0.0.1", server.server_port)) as client:
                client.request("GET", "/v1/convert/capabilities")
                response = client.getresponse()
                self.assertEqual(response.status, 401)
                response.read()
            with contextlib.closing(http.client.HTTPConnection("127.0.0.1", server.server_port)) as client:
                client.request("POST", "/v1/convert", (self.root / "still.png").read_bytes(), {
                    "Authorization": "Bearer test-secret", "X-Stash-Conversion-Options": json.dumps({"format": "webp"})})
                response = client.getresponse()
                self.assertEqual(response.status, 200)
                self.assertTrue(response.getheader("X-Stash-Content-MD5"))
                self.assertEqual(len(response.read()), int(response.getheader("Content-Length")))


class PixelLimitTests(unittest.TestCase):
    @staticmethod
    def png_header(path, width, height):
        # A valid PNG signature and IHDR are all Pillow reads on open, so huge
        # dimensions can be tested without allocating their pixels.
        def chunk(name, data):
            return struct.pack(">I", len(data)) + name + data + struct.pack(">I", zlib.crc32(name + data) & 0xFFFFFFFF)
        ihdr = struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0)
        path.write_bytes(converter.PNG_SIGNATURE + chunk(b"IHDR", ihdr) +
                         chunk(b"IDAT", zlib.compress(b"")) + chunk(b"IEND", b""))

    def test_limit_setting_defaults_clamps_and_cannot_be_disabled(self):
        self.assertEqual(converter.configured_max_image_pixels(""), 256 * 1024 * 1024)
        self.assertEqual(converter.configured_max_image_pixels("0"), 256 * 1024 * 1024)
        self.assertEqual(converter.configured_max_image_pixels("-5"), 256 * 1024 * 1024)
        self.assertEqual(converter.configured_max_image_pixels("lots"), 256 * 1024 * 1024)
        self.assertEqual(converter.configured_max_image_pixels("500000000"), 500_000_000)
        self.assertEqual(converter.configured_max_image_pixels(str(10 ** 12)), 1024 * 1024 * 1024)

    def test_187_megapixel_image_opens_past_pillow_default(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / "scan.png"
            self.png_header(path, 15000, 12490)  # 187.35 MP, the size that failed
            with converter.open_image(path) as image:
                self.assertEqual(image.size, (15000, 12490))

    def test_image_over_the_cap_gets_a_clear_error_before_decoding(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / "bomb.png"
            self.png_header(path, 20000, 20000)
            with self.assertRaisesRegex(ValueError, "400 MP.*limit is 268 MP.*STASH_CONVERTER_MAX_IMAGE_PIXELS"):
                converter.open_image(path)
            with patch.object(converter, "MAX_IMAGE_PIXELS", 100):
                small = Path(temporary) / "small.png"
                self.png_header(small, 20, 20)
                with self.assertRaises(ValueError):
                    converter.open_image(small)
                with self.assertRaises(ValueError):
                    converter.check_image_pixels(20, 20)

    def test_animation_metadata_skips_rgba_copy_for_opaque_stills(self):
        from PIL import Image
        with tempfile.TemporaryDirectory() as temporary:
            opaque = Path(temporary) / "opaque.png"
            Image.new("RGB", (8, 8), (1, 2, 3)).save(opaque)
            clear = Path(temporary) / "clear.png"
            Image.new("RGBA", (8, 8), (1, 2, 3, 0)).save(clear)
            solid = Path(temporary) / "solid.png"
            Image.new("RGBA", (8, 8), (1, 2, 3, 255)).save(solid)
            self.assertEqual(converter.animation_metadata(opaque), {"alpha": False})
            self.assertEqual(converter.animation_metadata(clear), {"alpha": True})
            self.assertEqual(converter.animation_metadata(solid), {"alpha": False})


if __name__ == "__main__":
    unittest.main()
