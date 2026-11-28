# Reference: UF/IF Debug Map Template

Update the user-selected or existing canonical debug map with this structure. `docs/uf_if_debug_map.md` is an example
for a project without an established location; do not create a second canonical copy under `reports/`.

---

## 0. Scope & Assumptions
```
- Project:
- Commit:
- Date:
- UF Scope:
- IF Scope:
- Runtime Constraints:
- Hardware Constraints (GPU/CPU/RAM):
```

---

## 1. UF → Code Mapping (Primary Table)

| UF-ID | Goal | Core Modules | Entry Point (path::symbol) | Data In/Out | Invariants | Tests | Evidence |
|------:|------|---------|-----------------|------------|-----------------|------|------|

**Column descriptions:**
- **Core Modules:** Minimal file list related to UF
- **Entry Point:** Exact function/class name where execution starts
- **Invariants:** Applicable conditions that must be maintained (units, shape, monotonic index, buffer size, etc.); use N/A with a reason for irrelevant fields.
- **Evidence:** Report/log paths

---

## 2. IF → Code Mapping (Interface/Integration Table)

| IF-ID | Interface Contract | Producer | Consumer | Communication (Wire/IPC/ABI) | Failure Modes | Debug Hooks |
|------:|-----------------|----------|----------|----------------------|---------|---------|

**Common failure modes:**
- Schema mismatch (missing fields)
- Serialization alignment/endianness errors
- Timing/latency jitter
- Shared memory ring buffer delays
- Network multicast join/drop

---

## 3. Symptom → Root Cause → Debug Location

| Symptom | Expected Root Cause | First Check Location (path::symbol) | Quick Verification | Repro Command |
|-----|-------------|------------------------|------------|---------|

**Common symptoms:**
- OOM / VRAM spike
- Numerical error or divergence
- Performance degradation (throughput/latency targets missed)
- Interface contract mismatch (schema error, null values)
- Test coverage gate failure
- Non-deterministic output (different results per run)

---

## 4. Debug Playbooks (Copy/Paste)

### 4.1 Quick Triage (5-10 minutes)
1. Verify repro steps
2. Collect logs and environment snapshots
3. Identify related UF/IF
4. Navigate to mapped entry point

Pause only affected changes and dependent work; continue independent work. Escalate a wider stop to the main agent when
shared-state corruption, permission or data risk can propagate. Separate observed causes from hypotheses.

### 4.2 Minimal Instrumentation
- Structured log keys: `uf_id, if_id, shape, dtype, units, frame, timestamp`
- Add invariant validation assertions (controlled by debug flag)
- Save logs: `reports/debug/<timestamp>/`

### 4.3 Breakpoints & Watchpoints
- Recommended breakpoints per UF/IF:
  - `file::function` + line hints
- Watch items:
  - Shape change points
  - Unit conversion points
  - Buffer/ring index boundaries

### 4.4 Profiling / Performance Analysis
- **GPU:** `nvidia-smi` snapshots; Nsight Systems/Compute (if needed)
- **CPU:** `cProfile`, `perf`, `py-spy`
- **Memory:** `memory_profiler`, `tracemalloc`
- **Metrics:** peak memory, throughput, latency/jitter

---

## 5. Minimal Fix Patterns
- Fix from narrowest scope first (single module, single contract).
- Provide in patch (diff) format.
- Keep refactoring and behavior changes in separate commits.

---

## 6. Evidence Outputs (Select by Claim and Risk)
- Canonical debug map path (for example `docs/uf_if_debug_map.md`)
- Existing check results or `reports/debug/<run>/logs.txt` when a reproduction was executed
- Measurement results with conditions/units; `evidence_pack/metrics.yaml` when the project uses an evidence pack
- `coverage.xml` when required by the project's coverage gate

Use the project's actual runner and installed options. For pytest, a selected test can run with
`python -B -m pytest tests/test_example.py::test_failure -v` after substituting the real path and name. Confirm fresh
processes, fixture cleanup and external state separately. Reproducible bug fixes should demonstrate failure before and
success after the fix; record any limitation. Existing mandatory gates remain in force.
