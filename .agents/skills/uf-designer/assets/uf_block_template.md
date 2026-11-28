- UF-ID: UF-##-##
- Parent IF: IF-##
- Goal: <single verb phrase: e.g., "normalize input frame to float32 range [0, 1]">
- I/O Contract:
    Input:  <name>: <type>, <unit/shape>, <range>
    Output: <name>: <type>, <unit/shape>, <range>
- Algorithm Summary:
    <1–3 lines: algorithm name + core logic — no code, pseudocode is fine>
- Edge Cases:
    - <scenario>: <expected behavior — raise / return / log>
    - <scenario>: <expected behavior>
    - <scenario>: <expected behavior>
- Verification Plan:
    Ownership: <UF-local | guard-rail+chain | IF-acceptance>
    Unit Verification:
      - <standalone test path::test_func for UF-local; guard test for guard-rail+chain; N/A for IF-acceptance>
      - Coverage target: <>= 90% for UF-local; N/A for other owners>
    Chain Verification:
      - <IF-chain/acceptance test path::test_func for chain owners; N/A for UF-local>
- Evidence Pack Fields: scenario_id, run_id, metrics, environment, commit_sha

---
<!-- Copy the block above for each UF. Replace all <...> placeholders. -->
<!-- UF-IDs follow the pattern UF-[parent_IF_num]-[seq]: UF-01-01, UF-01-02, UF-02-01, ... -->
