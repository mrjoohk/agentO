# Example canonical UF design

This fixture uses the template bullet declarations. IDs mentioned in prose, such
as UF-01-01, are references and do not define additional blocks.

## IF-01 — Normalize values

- UF-ID: UF-01-01
- Parent IF: IF-01
- Goal: Validate normalized scalar input
- I/O Contract:
    Input: value: float64, scalar, finite range [0, 1]
    Output: value: float64, scalar, finite range [0, 1]
- Algorithm Summary:
    Reject non-finite and out-of-range values before returning the scalar.
- Edge Cases:
    - None: raise TypeError
    - NaN or infinity: raise ValueError
    - Outside [0, 1]: raise ValueError
- Verification Plan:
    Ownership: UF-local
    Unit Verification:
      - tests/unit/test_values.py::test_reject_invalid_values (PLANNED)
      - Coverage target: >= 90%
    Chain Verification: N/A — ownership: UF-local
- Evidence Pack Fields: scenario_id, run_id, metrics, environment, commit_sha

- UF-ID: UF-01-02
- Parent IF: IF-01
- Goal: Return validated scalar in the IF result
- I/O Contract:
    Input: value: float64, scalar, finite range [0, 1]
    Output: value: float64, scalar, finite range [0, 1]
- Algorithm Summary:
    Return the validated scalar as the IF result without numeric conversion.
- Edge Cases:
    - Missing upstream result: propagate the upstream error
    - Wrong scalar type: fail the guard check
    - Unexpected non-finite value: fail the guard check
- Verification Plan:
    Ownership: guard-rail+chain
    Unit Verification:
      - tests/unit/test_values.py::test_scalar_guard (PLANNED)
    Chain Verification:
      - tests/integration/test_if01.py::test_validated_scalar_result (PLANNED)
- Evidence Pack Fields: scenario_id, run_id, metrics, environment, commit_sha

## IF-02 — Publish the accepted value

- UF-ID: UF-02-01
- Parent IF: IF-02
- Goal: Publish the scalar as an accepted IF result
- I/O Contract:
    Input: value: float64, scalar, finite range [0, 1]
    Output: result: float64, scalar, finite range [0, 1]
- Algorithm Summary:
    Pass the accepted scalar to the configured output boundary.
- Edge Cases:
    - Missing boundary: raise RuntimeError
    - Boundary failure: propagate the boundary exception
    - Missing scalar: reject before invoking the boundary
- Verification Plan:
    Ownership: IF-acceptance
    Unit Verification: N/A — ownership: IF-acceptance
    Chain Verification:
      - tests/integration/test_if02.py::test_publish_result (PLANNED)
- Evidence Pack Fields: scenario_id, run_id, metrics, environment, commit_sha
