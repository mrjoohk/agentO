"""Behavioral checks: python -B -m unittest discover -s scripts/tests -v."""

import importlib.util
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock


SCRIPT = Path(__file__).resolve().parents[1] / "uf_views.py"
EXAMPLE = SCRIPT.parents[1] / "assets" / "uf_views_source.example.md"
spec = importlib.util.spec_from_file_location("uf_views", SCRIPT)
views = importlib.util.module_from_spec(spec)
spec.loader.exec_module(views)


class UFViewsTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.source = self.root / "uf.md"
        # Preserve both a UTF-8 BOM and CRLF bytes, as well as Unicode contracts.
        self.original = b"\xef\xbb\xbf" + EXAMPLE.read_bytes().replace(b"\r\n", b"\n").replace(b"\n", b"\r\n")
        self.source.write_bytes(self.original)
        self.output = self.root / "uf_split"

    def cli(self, *arguments, env_overrides=None):
        environment = {**os.environ, "PYTHONIOENCODING": "utf-8", "PYTHONDONTWRITEBYTECODE": "1"}
        environment.update(env_overrides or {})
        return subprocess.run([sys.executable, "-B", str(SCRIPT), str(self.source), *arguments],
                              capture_output=True, text=True, encoding="utf-8",
                              env=environment)

    def tree(self):
        return {path.name: path.read_bytes() for path in self.output.iterdir() if path.is_file()}

    def generate(self):
        result = self.cli()
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_deterministic_generation_retains_ids_owners_and_verbatim_contracts(self):
        self.generate()
        first = self.tree()
        self.generate()
        self.assertEqual(self.tree(), first)
        self.assertEqual(self.source.read_bytes(), self.original)
        manifest = json.loads(first[views.MANIFEST])
        self.assertEqual(manifest["source"]["sha256"], views.sha(self.original))
        self.assertEqual(manifest["source"]["path"], "../uf.md")
        blocks = [block for view in manifest["views"] for block in view["blocks"]]
        self.assertEqual([block["uf_id"] for block in blocks], ["UF-01-01", "UF-01-02", "UF-02-01"])
        self.assertEqual([block["verification_owner"] for block in blocks],
                         ["UF-local", "guard-rail+chain", "IF-acceptance"])
        for view in manifest["views"]:
            self.assertEqual(view["sha256"], views.sha(first[view["path"]]))
            for block in view["blocks"]:
                raw = self.original[block["source_start_byte"]:block["source_end_byte"]]
                self.assertIn(raw, first[view["path"]])
        self.assertNotIn(b"IF-02", first["uf_if01.md"])
        self.assertEqual(self.cli("--check", "--required").returncode, 0)

    def test_absence_skips_optional_check_but_required_check_fails(self):
        optional = self.cli("--check")
        self.assertEqual(optional.returncode, 0, optional.stderr)
        self.assertIn("SKIP", optional.stdout)
        self.assertEqual(self.cli("--check", "--required").returncode, 1)
        self.assertFalse(self.output.exists())

    def test_utf8_stdout_and_stderr_with_cp949_pipes_preserve_source_and_artifact_bytes(self):
        legacy_io = {"PYTHONIOENCODING": "cp949", "PYTHONUTF8": "0"}
        skipped = self.cli("--check", env_overrides=legacy_io)
        self.assertEqual(skipped.returncode, 0, skipped.stderr)
        self.assertIn("SKIP —", skipped.stdout)
        self.assertFalse(self.output.exists())
        missing = self.cli("--check", "--required", env_overrides=legacy_io)
        self.assertEqual(missing.returncode, 1)
        self.assertIn("FAIL —", missing.stderr)
        self.assertNotIn("UnicodeEncodeError", missing.stderr)
        generated = self.cli(env_overrides=legacy_io)
        self.assertEqual(generated.returncode, 0, generated.stderr)
        self.assertIn("GENERATED —", generated.stdout)
        before = self.tree()
        self.assertEqual(before, views.expected_files(self.source, self.output, self.original))
        passed = self.cli("--check", env_overrides=legacy_io)
        self.assertEqual(passed.returncode, 0, passed.stderr)
        self.assertIn("PASS —", passed.stdout)
        (self.output / "uf_if01.md").write_bytes(before["uf_if01.md"] + b"User note\n")
        modified = self.tree()
        failed = self.cli("--check", env_overrides=legacy_io)
        self.assertEqual(failed.returncode, 1)
        self.assertIn("FAIL —", failed.stderr)
        self.assertNotIn("UnicodeEncodeError", failed.stderr)
        self.assertEqual(self.tree(), modified)
        self.assertEqual(self.source.read_bytes(), self.original)

    def test_check_is_read_only_and_detects_source_drift_and_missing_view(self):
        self.generate()
        first = self.tree()
        self.source.write_bytes(self.original.replace(b"float64", b"float32"))
        self.assertEqual(self.cli("--check").returncode, 1)
        self.assertEqual(self.tree(), first)
        self.generate()
        self.assertIn(b"float32", (self.output / "uf_if01.md").read_bytes())
        (self.output / "uf_if02.md").unlink()
        self.assertEqual(self.cli("--check").returncode, 1)
        self.generate()
        self.assertEqual(self.cli("--check").returncode, 0)

    def test_modified_file_blocks_entire_regeneration_before_any_write(self):
        self.generate()
        target = self.output / "uf_if02.md"
        target.write_bytes(target.read_bytes() + b"\nUser notes\n")
        before = self.tree()
        self.source.write_bytes(self.original.replace(b"float64", b"float32"))
        result = self.cli()
        self.assertEqual(result.returncode, 1)
        self.assertIn("modified generated", result.stderr)
        self.assertEqual(self.tree(), before)

    def test_unmanaged_collision_does_not_overwrite_or_partially_generate(self):
        self.output.mkdir()
        (self.output / "uf_if02.md").write_bytes(b"User-authored design")
        before = self.tree()
        result = self.cli()
        self.assertEqual(result.returncode, 1)
        self.assertIn("unmanaged", result.stderr)
        self.assertEqual(self.tree(), before)

    def test_case_variant_unmanaged_view_is_not_overwritten_on_windows(self):
        self.output.mkdir()
        (self.output / "UF_IF01.MD").write_bytes(b"User-authored design")
        before = self.tree()
        self.assertEqual(self.cli().returncode, 1)
        self.assertEqual(self.tree(), before)

    def test_duplicate_ids_parent_mismatch_and_unsupported_declarations_fail_without_writes(self):
        for body in (
            self.original.replace(b"UF-ID: UF-01-02", b"UF-ID: UF-01-01"),
            self.original.replace(b"Parent IF: IF-02", b"Parent IF: IF-09"),
            self.original.replace(b"- UF-ID: UF-02-01", b"## UF-02-01"),
            self.original.replace(b"- UF-ID: UF-02-01", b"- UF-ID UF-02-01"),
            self.original.replace(b"- Parent IF: IF-02", b"- Parent IF: IF-02\r\n- Parent IF: IF-XX"),
            self.original.replace(b"    Ownership: UF-local", b"    Ownership: UF-local\r\n    VerificationOwner: IF-acceptance"),
        ):
            with self.subTest(body=body[-100:]):
                self.source.write_bytes(body)
                self.assertEqual(self.cli().returncode, 1)
                self.assertFalse(self.output.exists())
                self.assertEqual(self.source.read_bytes(), body)

    def test_unrelated_files_are_preserved_and_untracked_views_fail_check(self):
        self.generate()
        notes = self.output / "notes.md"
        notes.write_text("My notes", encoding="utf-8")
        self.generate()
        self.assertEqual(notes.read_text(encoding="utf-8"), "My notes")
        (self.output / "uf_if99.md").write_text("Unmanaged view", encoding="utf-8")
        before = self.tree()
        self.assertEqual(self.cli("--check").returncode, 1)
        self.assertEqual(self.cli().returncode, 1)
        self.assertEqual(self.tree(), before)

    def test_obsolete_files_need_explicit_prune_and_modified_obsolete_file_is_protected(self):
        self.generate()
        self.source.write_bytes(self.original[:self.original.index(b"## IF-02")])
        before = self.tree()
        self.assertEqual(self.cli().returncode, 1)
        self.assertEqual(self.tree(), before)
        obsolete = self.output / "uf_if02.md"
        old = obsolete.read_bytes()
        obsolete.write_bytes(old + b"User edits")
        self.assertEqual(self.cli("--prune").returncode, 1)
        self.assertTrue(obsolete.exists())
        obsolete.write_bytes(old)
        self.assertEqual(self.cli("--prune").returncode, 0)
        self.assertFalse(obsolete.exists())
        self.assertEqual(self.cli("--check").returncode, 0)

    def test_manifest_modification_is_detected_and_never_silently_adopted(self):
        self.generate()
        manifest = self.output / views.MANIFEST
        manifest.write_bytes(manifest.read_bytes().replace(b"UF-local", b"IF-acceptance"))
        before = self.tree()
        self.assertEqual(self.cli("--check").returncode, 1)
        self.assertEqual(self.cli().returncode, 1)
        self.assertEqual(self.tree(), before)

    def test_broken_or_path_manipulated_manifest_blocks_all_writes(self):
        self.generate()
        manifest_path = self.output / views.MANIFEST
        original_manifest = manifest_path.read_bytes()
        outside = self.root / "outside.md"
        outside.write_bytes(b"User-owned outside file")

        def damaged_manifest(change):
            payload = json.loads(original_manifest)
            payload.pop("manifest_sha256")
            change(payload)
            payload["manifest_sha256"] = views.sha(views.json_bytes(payload))
            return views.json_bytes(payload)

        variants = [
            b"{broken json",
            b"[]\n",
            damaged_manifest(lambda p: p["views"][0].update(path="../outside.md")),
            damaged_manifest(lambda p: p["views"][0].update(path=str(outside))),
            damaged_manifest(lambda p: p["views"].append(p["views"][0])),
            damaged_manifest(lambda p: p.update(views="wrong type")),
            damaged_manifest(lambda p: p["source"].update(size_bytes="wrong type")),
            damaged_manifest(lambda p: p["views"][0]["blocks"][0].update(source_end_byte=-1)),
        ]
        for damaged in variants:
            with self.subTest(manifest=damaged[:80]):
                manifest_path.write_bytes(damaged)
                before = self.tree()
                self.assertEqual(self.cli().returncode, 1)
                self.assertEqual(self.cli("--check").returncode, 1)
                self.assertEqual(self.tree(), before)
                self.assertEqual(outside.read_bytes(), b"User-owned outside file")
                self.assertEqual(self.source.read_bytes(), self.original)

    def test_legacy_ownership_is_retained_without_inventing_an_owner(self):
        for label in (b"VerificationOwner", b"Verification Owner", b"Ownership"):
            self.source.write_bytes(self.original.replace(b"Ownership", label))
            expected = views.expected_files(self.source, self.output, self.source.read_bytes())
            manifest = json.loads(expected[views.MANIFEST])
            self.assertEqual(manifest["views"][0]["blocks"][0]["verification_owner"], "UF-local")
        body = b"- UF-ID: UF-01-01\n- Parent IF: IF-01\n- Verification Plan:\n    Unit: tests/a.py::test_a\n"
        expected = views.expected_files(self.source, self.output, body)
        self.assertIsNone(json.loads(expected[views.MANIFEST])["views"][0]["blocks"][0]["verification_owner"])
        self.assertTrue(expected["uf_if01.md"].endswith(body))

    def test_fenced_and_commented_examples_do_not_define_extra_ufs(self):
        sample = b"```markdown\n<!-- example -->\n- UF-ID: UF-99-01\n```\n<!--\n- UF-ID: UF-98-01\n-->\n"
        blocks = views.parse_blocks(sample + self.original[3:])
        self.assertEqual(len(blocks), 3)

    def test_failed_batch_restores_previous_files(self):
        self.generate()
        before = self.tree()
        new_data = self.original.replace(b"float64", b"float32")
        self.source.write_bytes(new_data)
        real_replace = views.os.replace
        calls = []

        def fail_second_replace(a, b):
            calls.append(str(b))
            if len(calls) == 2:
                raise OSError("simulated write failure")
            return real_replace(a, b)

        with mock.patch.object(views.os, "replace", side_effect=fail_second_replace):
            with self.assertRaises(OSError):
                views.run(self.source)
        self.assertEqual(self.tree(), before)
        self.assertEqual(self.source.read_bytes(), new_data)

    def test_source_change_after_preflight_blocks_the_whole_batch(self):
        self.generate()
        before_tree = self.tree()
        expected = views.expected_files(self.source, self.output, self.original)
        before, actual, obsolete = views.preflight(self.source, self.output, expected, False)
        edited_source = self.original.replace(b"float64", b"float32")
        self.source.write_bytes(edited_source)
        with self.assertRaisesRegex(views.ViewError, "changed after preflight"):
            views.apply_batch(self.source, self.original, self.output, expected, before, actual, obsolete)
        self.assertEqual(self.tree(), before_tree)
        self.assertEqual(self.source.read_bytes(), edited_source)

    def test_source_alias_cannot_be_overwritten_by_a_generated_view(self):
        alias_source = self.root / "uf_if01.md"
        alias_source.write_bytes(self.original)
        with self.assertRaisesRegex(views.ViewError, "canonical source"):
            views.run(alias_source, self.root)
        self.assertEqual(alias_source.read_bytes(), self.original)
        self.assertFalse((self.root / views.MANIFEST).exists())


if __name__ == "__main__":
    unittest.main()
