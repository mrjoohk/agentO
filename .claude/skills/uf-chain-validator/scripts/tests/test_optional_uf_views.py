import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path


SCRIPT_DIR = Path(__file__).resolve().parents[1]
PRODUCER = SCRIPT_DIR.parents[1] / "uf-designer" / "scripts" / "uf_views.py"
EXAMPLE = PRODUCER.parents[1] / "assets" / "uf_views_source.example.md"


class ConsumerViewTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        (self.root / "rd").mkdir()
        self.source = self.root / "rd" / "uf.md"
        self.source.write_bytes(EXAMPLE.read_bytes())

    def cli(self, script, *args, env_overrides=None, python_options=()):
        environment = {**os.environ, "PYTHONIOENCODING": "utf-8", "PYTHONDONTWRITEBYTECODE": "1"}
        environment.update(env_overrides or {})
        return subprocess.run([sys.executable, "-B", *python_options, str(script), *map(str, args)],
                              capture_output=True, text=True, encoding="utf-8",
                              env=environment)

    def checker(self, *args, **kwargs):
        return self.cli(SCRIPT_DIR / "validate_uf_views.py", "--root", self.root, *args, **kwargs)

    def test_optional_absence_passes_without_generator_and_required_absence_fails(self):
        missing_generator = self.root / "not-installed.py"
        result = self.checker("--generator", missing_generator)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("SKIP", result.stdout)
        self.assertEqual(self.checker("--required", "--generator", missing_generator).returncode, 1)

    def test_parent_and_child_use_utf8_for_cp949_pipes_even_with_parent_utf8_flag(self):
        legacy_io = {"PYTHONIOENCODING": "cp949", "PYTHONUTF8": "0"}
        source_before = self.source.read_bytes()
        for options in ((), ("-X", "utf8")):
            with self.subTest(python_options=options):
                skipped = self.checker(env_overrides=legacy_io, python_options=options)
                self.assertEqual(skipped.returncode, 0, skipped.stderr)
                self.assertIn("SKIP —", skipped.stdout)
                required = self.checker("--required", env_overrides=legacy_io, python_options=options)
                self.assertEqual(required.returncode, 1)
                self.assertIn("FAIL —", required.stderr)
        self.assertEqual(self.cli(PRODUCER, self.source).returncode, 0)
        output = self.source.parent / "uf_split"
        before = {path.name: path.read_bytes() for path in output.iterdir()}
        for options in ((), ("-X", "utf8")):
            with self.subTest(python_options=options):
                passed = self.checker("--required", env_overrides=legacy_io, python_options=options)
                self.assertEqual(passed.returncode, 0, passed.stderr)
                self.assertIn("PASS —", passed.stdout)
                self.assertEqual({path.name: path.read_bytes() for path in output.iterdir()}, before)
        target = output / "uf_if01.md"
        target.write_bytes(target.read_bytes() + b"User note\n")
        modified = {path.name: path.read_bytes() for path in output.iterdir()}
        for options in ((), ("-X", "utf8")):
            with self.subTest(python_options=options):
                failed = self.checker(env_overrides=legacy_io, python_options=options)
                self.assertEqual(failed.returncode, 1)
                self.assertIn("FAIL —", failed.stderr)
                self.assertNotIn("UnicodeEncodeError", failed.stderr)
                self.assertEqual({path.name: path.read_bytes() for path in output.iterdir()}, modified)
        self.assertEqual(self.source.read_bytes(), source_before)

    def test_existing_views_are_verified_read_only_and_missing_generator_fails(self):
        self.assertEqual(self.cli(PRODUCER, self.source).returncode, 0)
        result = self.checker("--required")
        self.assertEqual(result.returncode, 0, result.stderr)
        output = self.source.parent / "uf_split"
        target = output / "uf_if01.md"
        target.write_bytes(target.read_bytes().replace(b"UF-local", b"IF-acceptance"))
        before = {path.name: path.read_bytes() for path in output.iterdir()}
        self.assertEqual(self.checker().returncode, 1)
        self.assertEqual(self.checker("--generator", self.root / "missing.py").returncode, 1)
        self.assertEqual({path.name: path.read_bytes() for path in output.iterdir()}, before)

    def test_explicit_source_and_custom_view_location_share_producer_contract(self):
        source = self.root / "custom.md"
        source.write_bytes(EXAMPLE.read_bytes())
        destination = self.root / "custom_views"
        self.assertEqual(self.cli(PRODUCER, source, "--output-dir", destination).returncode, 0)
        result = self.checker("--source", "custom.md", "--output-dir", "custom_views", "--required")
        self.assertEqual(result.returncode, 0, result.stderr)
        (destination / "uf_if02.md").unlink()
        self.assertEqual(self.checker("--source", "custom.md", "--output-dir", "custom_views").returncode, 1)

    def test_default_test_path_scan_reads_canonical_source_once_and_ignores_derived_views(self):
        self.source.write_text("tests/unit/test_contract.py::test_contract\n", encoding="utf-8")
        (self.root / "uf.md").write_text("tests/missing_legacy.py\n", encoding="utf-8")
        test_file = self.root / "tests" / "unit" / "test_contract.py"
        test_file.parent.mkdir(parents=True)
        test_file.write_text("def test_contract():\n    pass\n", encoding="utf-8")
        views = self.source.parent / "uf_split"
        views.mkdir()
        (views / "uf_if01.md").write_text("tests/missing_view.py\n", encoding="utf-8")
        result = self.cli(SCRIPT_DIR / "validate_test_paths.py", "--root", self.root, "--strict")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("declared tokens: 1", result.stdout)
        self.assertNotIn("missing_view", result.stdout)
        # The separate Gate 3 check still refuses unmanaged views without manifest.
        self.assertEqual(self.checker().returncode, 1)


if __name__ == "__main__":
    unittest.main()
