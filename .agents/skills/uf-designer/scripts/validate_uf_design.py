#!/usr/bin/env python3
"""
validate_uf_design.py — uf-designer output validator

Usage:
    python -B validate_uf_design.py uf.md

Exit codes:
    0 — all checks pass
    1 — one or more checks failed
"""

import re
import sys
from pathlib import Path

from uf_views import ViewError, parse_blocks


def validate_uf_blocks(content: str) -> list[str]:
    failures = []

    if len(content.strip()) < 200:
        return ["uf.md appears too short — likely incomplete"]

    # Only actual template declarations count; prose references are not definitions.
    try:
        definitions = parse_blocks(content.encode("utf-8"))
    except ViewError as exc:
        return [str(exc)]

    # 2. UF-IDs must follow UF-[parent_IF_num]-[seq] pattern and be sequential per IF
    all_ids = [re.fullmatch(r"UF-(\d{2})-(\d{2})", block["uf_id"]).groups()
               for block in definitions]
    by_if: dict[str, list[int]] = {}
    for if_num, uf_seq in all_ids:
        by_if.setdefault(if_num, []).append(int(uf_seq))
    for if_num, seqs in by_if.items():
        seqs_sorted = sorted(set(seqs))
        expected = list(range(1, len(seqs_sorted) + 1))
        if seqs_sorted != expected:
            failures.append(
                f"UF-{if_num}-XX sequence is not contiguous starting from 01: {seqs_sorted}"
            )

    # 3. Split content into individual UF blocks
    blocks = [block["raw"].decode("utf-8-sig").replace("\r\n", "\n") for block in definitions]

    required_fields = [
        "- UF-ID:",
        "- Parent IF:",
        "- Goal:",
        "- I/O Contract:",
        "- Algorithm Summary:",
        "- Edge Cases:",
        "- Verification Plan:",
        "- Evidence Pack Fields:",
    ]

    for definition, block in zip(definitions, blocks):
        uf_match = re.search(r"UF-\d{2}-\d{2}", block)
        label = uf_match.group() if uf_match else "UNKNOWN"

        # 4. Required fields
        for field in required_fields:
            if field not in block:
                failures.append(f"{label}: missing field '{field}'")

        # 5. Goal must be a single verb phrase (non-empty, not placeholder)
        goal_match = re.search(r"- Goal:\s*(.+)", block)
        if goal_match:
            goal = goal_match.group(1).strip()
            if not goal or goal.startswith("<"):
                failures.append(f"{label}: Goal is empty or still a placeholder")
        else:
            failures.append(f"{label}: Goal field missing or malformed")

        # 6. I/O Contract must specify Input and Output (not just a blank line)
        io_section = re.search(
            r"- I/O Contract:\s*\n(.*?)(?=\n- Algorithm Summary:)", block, re.DOTALL
        )
        if io_section:
            io_body = io_section.group(1)
            if "Input:" not in io_body:
                failures.append(f"{label}: I/O Contract missing 'Input:' line")
            if "Output:" not in io_body:
                failures.append(f"{label}: I/O Contract missing 'Output:' line")
            # Warn if type/shape/range look like placeholders
            if "<type>" in io_body or "<name>" in io_body:
                failures.append(f"{label}: I/O Contract still contains placeholders")
        else:
            failures.append(f"{label}: I/O Contract section not found")

        # 7. Algorithm Summary: must have content, 1–3 lines
        alg_section = re.search(
            r"- Algorithm Summary:\s*\n(.*?)(?=\n- Edge Cases:)", block, re.DOTALL
        )
        if alg_section:
            alg_body = alg_section.group(1).strip()
            if not alg_body or alg_body.startswith("<"):
                failures.append(f"{label}: Algorithm Summary is empty or placeholder")
            lines = [l for l in alg_body.splitlines() if l.strip()]
            if len(lines) > 3:
                failures.append(
                    f"{label}: Algorithm Summary is {len(lines)} lines — keep to 1–3"
                )
        else:
            failures.append(f"{label}: Algorithm Summary section not found")

        # 8. Edge Cases: must have at least 3 entries
        edge_section = re.search(
            r"- Edge Cases:\s*\n(.*?)(?=\n- Verification Plan:)", block, re.DOTALL
        )
        if edge_section:
            edge_body = edge_section.group(1)
            edge_entries = re.findall(r"^\s*-\s+\S", edge_body, re.MULTILINE)
            if len(edge_entries) < 3:
                failures.append(
                    f"{label}: only {len(edge_entries)} edge case(s) — minimum 3 required"
                )
        else:
            failures.append(f"{label}: Edge Cases section not found")

        # 9. Verification ownership controls which verification paths are required.
        verif_section = re.search(
            r"- Verification Plan:\s*\n(.*?)(?=\n- Evidence Pack Fields:|\Z)",
            block,
            re.DOTALL,
        )
        if verif_section:
            verif_body = verif_section.group(1)
            owner = definition["verification_owner"]
            if owner not in {"UF-local", "guard-rail+chain", "IF-acceptance"}:
                failures.append(f"{label}: Verification Plan missing or invalid Ownership")
            unit = re.search(r"(?:Unit Verification|Unit):\s*(.*?)(?=\n\s*(?:Chain Verification|Integration):|\Z)",
                             verif_body, re.DOTALL)
            chain = re.search(r"(?:Chain Verification|Integration):\s*(.*)", verif_body, re.DOTALL)
            if owner in {"UF-local", "guard-rail+chain"}:
                if not unit or not re.search(r"tests/[^\s]+::[A-Za-z_]\w*", unit[1]):
                    failures.append(f"{label}: {owner} requires a named Unit Verification path::test_func")
            if owner in {"guard-rail+chain", "IF-acceptance"}:
                if not chain or not re.search(r"tests/[^\s]+::[A-Za-z_]\w*", chain[1]):
                    failures.append(f"{label}: {owner} requires a named Chain Verification path::test_func")
            if owner == "UF-local":
                coverage = re.search(r"Coverage(?: target)?:\s*>=?\s*(\d+)%", verif_body)
                if not coverage or int(coverage[1]) < 90:
                    failures.append(f"{label}: UF-local requires a coverage target >= 90%")
            if unit is None:
                failures.append(f"{label}: Verification Plan missing Unit Verification declaration (N/A allowed for IF-acceptance)")
            if chain is None:
                failures.append(f"{label}: Verification Plan missing Chain Verification declaration (N/A allowed for UF-local)")
        else:
            failures.append(f"{label}: Verification Plan section not found")

    return failures


def check_io_chain(content: str) -> list[str]:
    """
    Heuristic chain-continuity check: within each IF group, verify that
    the output type token of UF-N appears as the input type token of UF-(N+1).
    Flags known chain-break patterns.
    """
    warnings = []

    known_breaks = [
        ("uint8", "float32"),
        ("(H, W, C)", "(C, H, W)"),
        ("(H,W,C)", "(C,H,W)"),
        ("List[dict]", "ndarray"),
        ("pixel", "normalized"),
    ]

    # Group UF blocks by parent IF
    try:
        blocks = [block["raw"].decode("utf-8-sig") for block in parse_blocks(content.encode("utf-8"))]
    except ViewError:
        return []  # Report malformed declarations once, in the structural gate.

    by_if: dict[str, list[tuple[str, str, str]]] = {}
    for block in blocks:
        uf_match = re.search(r"(UF-(\d{2})-\d{2})", block)
        if not uf_match:
            continue
        uf_id = uf_match.group(1)
        if_num = uf_match.group(2)

        # Extract output type from I/O Contract
        out_match = re.search(r"Output:\s+\S+:\s+(\S+)", block)
        in_match = re.search(r"Input:\s+\S+:\s+(\S+)", block)
        out_type = out_match.group(1).rstrip(",") if out_match else ""
        in_type = in_match.group(1).rstrip(",") if in_match else ""

        by_if.setdefault(if_num, []).append((uf_id, in_type, out_type))

    for if_num, uf_list in by_if.items():
        # Sort by UF sequence number
        uf_list_sorted = sorted(uf_list, key=lambda x: x[0])
        for i in range(len(uf_list_sorted) - 1):
            cur_id, _, cur_out = uf_list_sorted[i]
            nxt_id, nxt_in, _ = uf_list_sorted[i + 1]
            if cur_out and nxt_in and cur_out != nxt_in:
                warnings.append(
                    f"[CHAIN BREAK: {cur_id} → {nxt_id}: output '{cur_out}' ≠ input '{nxt_in}']"
                )
            # Check known problematic patterns
            for bad_out, bad_in in known_breaks:
                if bad_out in cur_out and bad_in in nxt_in:
                    warnings.append(
                        f"[KNOWN ANTI-PATTERN: {cur_id} → {nxt_id}: {bad_out} → {bad_in} — add explicit conversion UF]"
                    )

    return warnings


def main():
    if len(sys.argv) < 2:
        print("Usage: python -B validate_uf_design.py uf.md")
        sys.exit(1)

    uf_path = sys.argv[1]
    if not Path(uf_path).exists():
        print(f"❌ File not found: {uf_path}")
        sys.exit(1)

    content = Path(uf_path).read_text(encoding="utf-8")

    block_failures = validate_uf_blocks(content)
    chain_warnings = check_io_chain(content)

    all_issues = (
        [f"[structure] {f}" for f in block_failures]
        + [f"[chain]     {w}" for w in chain_warnings]
    )

    if not all_issues:
        uf_count = len(parse_blocks(content.encode("utf-8")))
        print(f"✅ UF design passed all checks ({uf_count} UF blocks validated)")
        sys.exit(0)
    else:
        print(f"❌ {len(all_issues)} issue(s) found:\n")
        for issue in all_issues:
            print(f"  ✗ {issue}")
        sys.exit(1)


if __name__ == "__main__":
    main()
