import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path


SKILL = Path(__file__).resolve().parents[2]
SCRIPT = SKILL / "scripts" / "validate_uf_design.py"
EXAMPLE = SKILL / "assets" / "uf_views_source.example.md"


class DesignValidationTests(unittest.TestCase):
    def validate(self, data):
        with tempfile.TemporaryDirectory() as folder:
            source = Path(folder) / "uf.md"
            source.write_bytes(data)
            result = subprocess.run([sys.executable, "-B", str(SCRIPT), str(source)],
                                    capture_output=True, text=True, encoding="utf-8",
                                    env={**os.environ, "PYTHONIOENCODING": "utf-8"})
            self.assertEqual(source.read_bytes(), data)
            return result

    def test_current_template_ownership_variants_pass_without_forced_standalone_acceptance_test(self):
        result = self.validate(EXAMPLE.read_bytes())
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("3 UF blocks", result.stdout)

    def test_missing_ownership_fails_without_rewriting_legacy_source(self):
        result = self.validate(EXAMPLE.read_bytes().replace(b"    Ownership: UF-local\n", b""))
        self.assertEqual(result.returncode, 1)
        self.assertIn("Ownership", result.stdout)

    def test_duplicate_declarations_fail_and_references_do_not_create_extra_ufs(self):
        result = self.validate(EXAMPLE.read_bytes().replace(b"UF-ID: UF-01-02", b"UF-ID: UF-01-01"))
        self.assertEqual(result.returncode, 1)
        self.assertIn("duplicate", result.stdout)


if __name__ == "__main__":
    unittest.main()
