"""Non-ML fixtures are valid evaluation inputs; missing inputs still fail."""
import contextlib
import importlib.util
import io
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location("eval_plan_check", Path(__file__).with_name("validate_eval_plan.py"))
checker = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checker)


class EvaluationInputsTests(unittest.TestCase):
    def check(self, heading):
        content = f"""# Evaluation Plan
## Metadata
Source: REQ-001
Domain: document conversion
Date: 2026-10-27
## Metrics by Task
| Metric | Role | Target |
|---|---|---|
| Original preservation | Primary | original bytes remain identical |
## Acceptance Criteria
Given an existing file, When conversion conflicts, Then original bytes remain unchanged.
## {heading}
Valid document and conflicting output fixture with recorded original hashes.
## REQ/UF Mapping
REQ-001 uses direct file-byte comparison.
"""
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / "evaluation_plan.md"
            path.write_text(content, encoding="utf-8")
            with contextlib.redirect_stdout(io.StringIO()):
                return checker.check_eval_plan(str(path))

    def test_boolean_contract_with_fixtures(self):
        for heading in ("Evaluation Fixtures", "Evaluation Inputs", "Evaluation Dataset"):
            with self.subTest(heading=heading):
                self.assertEqual(self.check(heading), 0)

    def test_missing_evaluation_inputs_fails(self):
        self.assertEqual(self.check("Notes"), 1)


if __name__ == "__main__":
    unittest.main()
