"""Existing package layouts can be checked without creating src/uf."""
import contextlib
import importlib.util
import io
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location("uf_impl_check", Path(__file__).with_name("validate_uf_impl.py"))
checker = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checker)


class LayoutTests(unittest.TestCase):
    def run_check(self, *args):
        with contextlib.redirect_stdout(io.StringIO()):
            return checker.main(list(map(str, args)))

    def test_nested_existing_layout_is_read_only(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            source = root / "src/application/core/normalize.py"
            test = root / "checks/core/test_normalize.py"
            source.parent.mkdir(parents=True)
            test.parent.mkdir(parents=True)
            source.write_text("def normalize(value):\n    return bool(value)\n", encoding="utf-8")
            test.write_text("def test_normalize():\n    assert normalize(1) is True\n", encoding="utf-8")
            before = {p.relative_to(root): p.read_bytes() for p in root.rglob("*") if p.is_file()}
            self.assertEqual(self.run_check(root, "--source-dir", "src/application", "--test-dir", "checks"), 0)
            self.assertEqual(before, {p.relative_to(root): p.read_bytes() for p in root.rglob("*") if p.is_file()})
            self.assertFalse((root / "src/uf").exists())

    def test_unselected_missing_layout_fails(self):
        with tempfile.TemporaryDirectory() as folder:
            self.assertEqual(self.run_check(folder), 1)

    def test_unittest_assertions_are_supported(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            (root / "pkg").mkdir()
            (root / "checks").mkdir()
            (root / "pkg/validation.py").write_text("def accepted(value):\n    return bool(value)\n")
            (root / "checks/test_validation.py").write_text(
                "import unittest\nclass Contract(unittest.TestCase):\n"
                "    def test_acceptance(self):\n        self.assertTrue(True)\n")
            self.assertEqual(self.run_check(root, "--source-dir", "pkg", "--test-dir", "checks"), 0)

    def test_non_test_python_does_not_satisfy_test_requirement(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            (root / "src/uf").mkdir(parents=True)
            (root / "tests/unit").mkdir(parents=True)
            (root / "src/uf/a.py").write_text("def a():\n    return 1\n")
            (root / "tests/unit/helper.py").write_text("def test_a():\n    assert True\n")
            self.assertEqual(self.run_check(root), 1)


if __name__ == "__main__":
    unittest.main()
