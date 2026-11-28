"""Acceptance criteria regression checks without project or Office side effects."""

import importlib.util
from pathlib import Path
import tempfile
import unittest


SPEC = importlib.util.spec_from_file_location(
    "validate_requirements", Path(__file__).with_name("validate_requirements.py")
)
validator = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(validator)


class AcceptanceCriteriaTests(unittest.TestCase):
    def validate_criterion(self, criterion, transform=None):
        document = f"""# Requirements

## Functional Requirements

- ID: REQ-001
- Title: Validate an incoming message
- Context: A consumer needs a definite result for each incoming message.
- Inputs:
    message: str, unit N/A (text), range N/A (schema validated)
- Outputs:
    accepted: bool, unit N/A (boolean), range {{true, false}}
- Constraints: Preserve the declared schema and avoid changing external state.
- Acceptance Criteria:
    {criterion}
- Tests:
    Unit: tests/test_message.py::test_validation
    Integration: N/A (isolated validation)
    E2E: N/A (isolated validation)
- Evidence: Local validation log or documented inspection result.

## Non-Functional Requirements

No additional quantitative goal is introduced by this isolated contract.
"""
        if transform is not None:
            document = transform(document)
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "requirements.md"
            path.write_text(document, encoding="utf-8")
            return validator.validate(str(path))

    def test_non_numeric_observable_results_pass(self):
        for result in (
            "accepted is true",
            "accepted is false",
            "output matches the declared JSON schema",
            "output is valid UTF-8 text",
            "output keys equal {id, status}",
            "status belongs to {open, closed}",
            "결과는 참이다",
        ):
            with self.subTest(result=result):
                self.assertEqual(
                    [], self.validate_criterion(f"Given a message, When validated, Then {result}")
                )

    def test_existing_quantitative_criteria_pass(self):
        for result in ("latency ≤ 200 ms", "accuracy ≥ 0.85", "peak memory < 4GB"):
            with self.subTest(result=result):
                self.assertEqual(
                    [], self.validate_criterion(f"Given a valid message, When validated, Then {result}")
                )

    def test_empty_and_placeholder_criteria_fail(self):
        for criterion in (
            "",
            "Given When Then",
            "Given a message When validated Then",
            "Given When validated Then latency ≤ 200ms",
            "Given a message When Then accepted is true",
            "Given <situation> When <action> Then <result>",
            "Given a message When validated Then TBD",
            "Given a message When validated Then ...",
            "Given a message When validated Then the response is fast",
        ):
            with self.subTest(criterion=criterion):
                failures = self.validate_criterion(criterion)
                self.assertTrue(failures)
                self.assertTrue(all("Acceptance Criteria" in failure for failure in failures), failures)

    def test_multiple_complete_criteria_pass(self):
        criterion = (
            "Given valid text, When parsed, Then accepted is true\n"
            "    Given invalid text, When parsed, Then accepted is false"
        )
        self.assertEqual([], self.validate_criterion(criterion))

    def test_incomplete_or_out_of_order_sequences_fail(self):
        for criterion in (
            "Given text When parsed Then accepted is true\nGiven bad text Then accepted is false",
            "When parsed Given text Then accepted is true",
            "Given text Then accepted is true",
        ):
            with self.subTest(criterion=criterion):
                self.assertTrue(self.validate_criterion(criterion))

    @staticmethod
    def add_requirement(document, identifier):
        block = document.split("## Functional Requirements\n\n", 1)[1].split(
            "## Non-Functional Requirements", 1
        )[0]
        block = block.replace("- ID: REQ-001", f"- ID: {identifier}")
        return document.replace("## Non-Functional Requirements", block + "## Non-Functional Requirements")

    def test_existing_identifier_gaps_are_preserved(self):
        self.assertEqual(
            [],
            self.validate_criterion(
                "Given a valid message, When validated, Then latency ≤ 200ms",
                lambda document: self.add_requirement(document, "REQ-003"),
            ),
        )

    def test_heading_and_cross_references_are_not_duplicate_declarations(self):
        self.assertEqual(
            [],
            self.validate_criterion(
                "Given a valid message, When validated, Then latency ≤ 200ms",
                lambda document: document.replace(
                    "- ID: REQ-001", "### REQ-001\n\n- ID: REQ-001"
                ).replace(
                    "- Context: A consumer", "- Context: REQ-001 links to REQ-001. A consumer"
                ),
            ),
        )

    def test_duplicate_declarations_still_fail(self):
        failures = self.validate_criterion(
            "Given a valid message, When validated, Then latency ≤ 200ms",
            lambda document: self.add_requirement(document, "REQ-001"),
        )
        self.assertEqual(["Duplicate REQ IDs: ['REQ-001']"], failures)

    def test_references_do_not_replace_a_requirement_declaration(self):
        failures = self.validate_criterion(
            "Given a valid message, When validated, Then latency ≤ 200ms",
            lambda document: document.replace("- ID: REQ-001", "### REQ-001"),
        )
        self.assertTrue(any("No declared REQ-### IDs" in failure for failure in failures), failures)


if __name__ == "__main__":
    unittest.main()
