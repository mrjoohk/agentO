# Reference: uf-designer

## UF Block Template

```markdown
- UF-ID: UF-##-##
- Parent IF: IF-##
- Goal: <single verb phrase: "normalize input frame to float32 range [0, 1]">
- I/O Contract:
    Input:  <name>: <type>, <unit/shape>, <range>
    Output: <name>: <type>, <unit/shape>, <range>
- Algorithm Summary:
    (1–3 lines: algorithm name + core logic, no code)
- Edge Cases:
    - <scenario>: <expected behavior (raise/return/log)>
    - <scenario>: <expected behavior>
    - <scenario>: <expected behavior>
- Verification Plan:
    Ownership: <UF-local | guard-rail+chain | IF-acceptance>
    Unit Verification:
      - <UF-local standalone or guard-rail test path::test_func; N/A for IF-acceptance>
      - Coverage target: <>= 90% for UF-local; N/A for other owners>
    Chain Verification:
      - <IF-chain/acceptance test path::test_func; N/A for UF-local>
- Evidence Pack Fields: scenario_id, run_id, metrics, environment, commit_sha
```

---

## Algorithm Summary Patterns

| UF Type | Good Algorithm Summary |
|---|---|
| Preprocessing | "Letterbox resize: compute uniform scale to fit 416×416, pad shorter dimension with value 114" |
| Normalization | "Divide each channel by 255.0 (uint8→float32); result range [0.0, 1.0]" |
| Inference | "Forward pass through ONNX session; return output tensor at index 0" |
| NMS | "Greedy NMS: sort by confidence desc, suppress boxes with IoU > threshold" |
| Parsing | "Split fixed-width binary header into named fields using struct.unpack" |

---

## Edge Case Taxonomy

Cover at least one from each applicable category:

**Null / empty input**
- `input is None` → raise `ValueError("input cannot be None")`
- `len(input) == 0` → return empty output of correct type

**Shape / type mismatch**
- `input.shape != expected_shape` → raise `ValueError(f"expected {expected}, got {actual}")`
- `input.dtype != expected_dtype` → cast or raise, document which

**Out-of-range values**
- `input contains NaN` → raise or replace with 0.0, document
- `input contains Inf` → clip to float32 max, log warning
- `input < min_valid` or `input > max_valid` → clip and log

**Resource limits**
- OOM on large input → raise `MemoryError`, do not suppress
- Disk full → propagate `IOError`

**Boundary conditions**
- Single-element input (N=1)
- Maximum-size input (stress test values)
- All-zero input

---

## I/O Chain Continuity Rules

For a sequence UF-A → UF-B → UF-C within an IF:

```
UF-A Output type == UF-B Input type   ✅
UF-A Output shape == UF-B Input shape ✅ (or transformation is explicit)
```

Common chain break patterns to watch for:
- `uint8` → function expects `float32`
- `(H, W, C)` → function expects `(C, H, W)` (channel-first vs channel-last)
- `List[dict]` → function expects `ndarray`
- Coordinate system: pixel vs normalized vs world

When a chain break is unavoidable, create an explicit conversion UF between them.

---

## Verification Plan Format

```
Ownership: UF-local
Unit Verification:
  - tests/unit/test_normalize_frame.py::test_output_range_is_01
  - tests/unit/test_normalize_frame.py::test_none_input_raises
  - tests/unit/test_normalize_frame.py::test_zero_input
  - Coverage target: >= 90%
Chain Verification: N/A — ownership: UF-local
```

Each unit test name should describe the scenario being tested, not just the function name.
For `guard-rail+chain`, name guard tests under Unit Verification and the IF-chain
test under Chain Verification; standalone functional coverage is not required.
For `IF-acceptance`, Unit Verification is N/A and the IF-acceptance test is required.

## Canonical source and optional views

`uf.md` is the only canonical UF definition. Generate per-IF `uf_split/` views only
when requested or required by the project, using `scripts/uf_views.py`. Existing or
required views are checked against source/view hashes and original blocks with
`--check` (`--required` when required). Optional absence is not a gate failure.
See `uf_views.md` for the supported bullet declaration syntax, legacy plans,
manifest and protections against overwriting user edits.
