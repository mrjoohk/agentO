#!/usr/bin/env python3
"""
validate_requirements.py — req-elicitor output validator

Usage:
    python validate_requirements.py requirements.md

Exit codes:
    0 — all checks pass
    1 — one or more checks failed
"""

import re
import sys
from pathlib import Path


def declared_req_ids(content: str) -> list[str]:
    """Return declared REQ-### IDs, excluding headings and cross-references."""
    return re.findall(r"^[ \t]*-[ \t]+ID:[ \t]*(REQ-\d{3})\b(?!\d)", content, re.MULTILINE)


def acceptance_issues(criteria: str) -> list[str]:
    """Check filled Given/When/Then clauses, not whether every result is numeric.

    Boolean outcomes, declared formats and sets can be observable without a
    number. Whether a criterion actually meets the project's quantitative goal
    still needs review; a structural validator cannot establish that fact.
    """
    if not criteria.strip():
        return ["Acceptance Criteria is empty"]

    markers = list(re.finditer(r"\b(Given|When|Then)\b", criteria))
    issues = []
    for name in ("Given", "When", "Then"):
        if not any(marker.group() == name for marker in markers):
            issues.append(f"Acceptance Criteria missing '{name}'")
    if issues:
        return issues

    if [marker.group() for marker in markers] != ["Given", "When", "Then"] * (
        len(markers) // 3
    ):
        return ["Acceptance Criteria must use complete Given/When/Then sequences"]

    for index, marker in enumerate(markers):
        end = markers[index + 1].start() if index + 1 < len(markers) else len(criteria)
        body = criteria[marker.end():end].strip(" \t\r\n-:*`.;")
        placeholder = re.fullmatch(
            r"(?:<[^>]*>|\[[^\]]*\]|TBD|TODO|N/?A|to be (?:defined|determined)|"
            r"미정|추후(?:\s*결정)?|작성\s*예정)",
            body,
            re.IGNORECASE,
        )
        if not re.search(r"\w", body) or placeholder:
            issues.append(f"Acceptance Criteria '{marker.group()}' clause is empty or a placeholder")
        elif marker.group() == "Then" and re.fullmatch(
            r"(?:(?:the\s+)?(?:response|result|output|system)\s+(?:is|are)\s+)?"
            r"(?:fast|good|correct|appropriate|as expected)",
            body,
            re.IGNORECASE,
        ):
            issues.append("Acceptance Criteria 'Then' clause needs an observable result")

    return issues


def validate(path: str) -> list[str]:
    failures = []
    content = Path(path).read_text(encoding="utf-8")

    # 1. File must be non-trivial
    if len(content.strip()) < 300:
        failures.append("requirements.md appears too short (< 300 chars) — likely incomplete")
        return failures  # no point checking further

    # 2. Must contain at least one declared REQ block, not just a reference.
    req_ids = declared_req_ids(content)
    if not req_ids:
        failures.append("No declared REQ-### IDs found — write at least one '- ID: REQ-###' block")
    else:
        # 3. Preserve existing allocation gaps; declarations must be unique.
        if len(req_ids) != len(set(req_ids)):
            duplicates = [r for r in set(req_ids) if req_ids.count(r) > 1]
            failures.append(f"Duplicate REQ IDs: {duplicates}")

    # 4. Every REQ block must have required fields
    req_blocks = re.split(r"(?=- ID: REQ-\d{3})", content)
    required_fields = ["- ID:", "- Title:", "- Context:", "- Inputs:", "- Outputs:",
                       "- Constraints:", "- Acceptance Criteria:", "- Tests:", "- Evidence:"]

    for block in req_blocks:
        if "- ID: REQ-" not in block:
            continue
        req_id = re.search(r"REQ-\d{3}", block)
        req_label = req_id.group() if req_id else "UNKNOWN"
        for field in required_fields:
            if field not in block:
                failures.append(f"{req_label}: missing field '{field}'")

    # 5–6. Filled Given/When/Then criteria; non-numeric observable results are valid.
    ac_blocks = re.findall(
        r"- Acceptance Criteria:(.*?)(?=- Tests:)", content, re.DOTALL
    )
    for i, ac in enumerate(ac_blocks):
        failures.extend(f"REQ block #{i+1}: {issue}" for issue in acceptance_issues(ac))

    # 7. Inputs/Outputs must not be empty or just whitespace
    io_fields = re.findall(r"- (Inputs|Outputs):\s*\n(.*?)(?=\n-)", content, re.DOTALL)
    for field_name, field_body in io_fields:
        stripped = field_body.strip()
        if not stripped or stripped.startswith("-"):
            failures.append(f"A '{field_name}' field appears to be empty — add type/unit/range")

    # 8. Tests field must name all three test levels
    test_blocks = re.findall(r"- Tests:(.*?)(?=- Evidence:)", content, re.DOTALL)
    for i, tb in enumerate(test_blocks):
        for level in ["Unit:", "Integration:", "E2E:"]:
            if level not in tb:
                failures.append(f"REQ block #{i+1}: Tests field missing '{level}'")

    # 9. Must have both Functional and Non-Functional sections (warn only)
    if "Functional Requirements" not in content:
        failures.append("Missing '## Functional Requirements' section heading")
    if "Non-Functional Requirements" not in content:
        failures.append("WARNING: No '## Non-Functional Requirements' section — add performance/reliability REQs")

    return failures


def main():
    if len(sys.argv) < 2:
        print("Usage: python validate_requirements.py requirements.md")
        sys.exit(1)

    path = sys.argv[1]
    if not Path(path).exists():
        print(f"❌ File not found: {path}")
        sys.exit(1)

    failures = validate(path)

    if not failures:
        req_count = len(declared_req_ids(Path(path).read_text(encoding="utf-8")))
        print(f"✅ requirements.md passed all checks ({req_count} REQ blocks found)")
        sys.exit(0)
    else:
        print(f"❌ {len(failures)} issue(s) found in {path}:\n")
        for f in failures:
            prefix = "⚠️ " if f.startswith("WARNING") else "  ✗ "
            print(f"{prefix}{f}")
        sys.exit(1)


if __name__ == "__main__":
    main()
