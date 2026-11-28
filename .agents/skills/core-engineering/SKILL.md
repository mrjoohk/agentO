---
name: core-engineering
description: "Global rules for requirements, verification, and integration across projects. Defines the end-to-end design process from problem to unit functions."
---

# Core Engineering

This skill defines the **global engineering design process** and rules for requirement clarity, verification, and integration.
Use the stages needed for the current request and reuse accepted project artifacts. The full process applies when the
REQ→IF→UF design pipeline is selected; a small fix or documentation task does not require restarting it.

---

## Design Process

```
Problem Definition
  ↓
Problem Review & Clarification
  ↓
Problem Elaboration (Constraints · Boundaries · Assumptions)
  ↓
Requirements Elicitation  ──→  Write REQ Blocks
  ↓
Integration Function (IF) Identification  ──→  Define system boundaries and interfaces
  ↓
IF Decomposition  ──→  IF → Subfunctions dependency graph
  ↓
Unit Function (UF) Definition  ──→  UF Blocks · I/O Contracts · Verification Plan
  ↓
UF→IF Coverage Review  ──→  Bottom-up integration check · Gap & redundancy detection
  ↓                         (iterate back to Stage 5/7 if gaps found)
Verification & Evidence Planning
```

### Stage 1 — Problem Definition
- Describe problem background and context in 1–3 sentences
- Identify scope of impact (system, team, timeline)
- **Output:** `problem_statement.md`

### Stage 2 — Problem Review & Clarification
- List ambiguous terms and boundary conditions
- Confirm stakeholders and prepare questions list
- Identify overlapping or conflicting goals
- **Output:** `clarification_log.md` (Q&A format)

### Stage 3 — Problem Elaboration
- Constraints: time, memory, accuracy, regulations, etc.
- Boundary Conditions: input ranges, extreme values
- Assumptions: explicit recording for later validation
- **Output:** `assumptions_and_constraints.md`

### Stage 4 — Requirements Elicitation
- Write functional and non-functional requirements
- Format each requirement as a **REQ Block** (see template below)
- Express Acceptance Criteria as observable pass/fail conditions, using Given/When/Then where useful. Use numeric thresholds for quantitative goals; boolean results, formats and set membership are also valid criteria.
- **Output:** `requirements.md`

### Stage 5 — Integration Function (IF) Identification
- Create system boundary diagram
- List external interfaces (inputs/outputs, APIs, hardware interfaces)
- Specify inputs, outputs, constraints, and linked REQs for each IF
- **Output:** `if_list.md`

### Stage 6 — IF Decomposition
- Decompose each IF into subfunctions and create dependency graph
- Decomposition criteria: Single Responsibility Principle (SRP), testability
- Decomposition result becomes candidate UF list
- **Output:** `if_decomposition.md` (with tree/graph visualization)

### Stage 7 — Unit Function (UF) Definition
- Format each UF as a **UF Block** (see template below)
- I/O Contract: specify type and relevant constraints; include unit, coordinate system and tensor shape where applicable, or mark them N/A with a reason.
- List edge cases and failure modes
- **Output:** `uf.md`

### Stage 7.5 — UF→IF Coverage Review
- For each IF, verify that its decomposed UFs collectively satisfy the IF's I/O contract and acceptance criteria (bottom-up integration check)
- Check for coverage gaps: any IF acceptance criterion not covered by at least one UF → flag as `UNCOVERED`
- Check for redundancy: multiple UFs with identical responsibility → flag as `REDUNDANT`
- Check I/O chain continuity: connected UFs must agree on applicable types, units, shapes and other declared constraints, or specify an explicit conversion.
- Iterate: if required criteria have gaps or mismatches, revise `uf.md` or `if_list.md` before starting affected dependent work. Continue independent accepted work.
- **Output:** `uf_if_coverage_review.md` (coverage matrix: IF rows × UF columns, PASS/UNCOVERED/REDUNDANT)

### Stage 8 — Verification & Evidence Planning
- Select unit / integration / E2E checks appropriate to the changed behavior and risk; reuse existing checks when adequate.
- Define the evidence needed for acceptance; an existing test log or direct inspection record may suffice for a small change.
- Set regression thresholds for quantitative goals and observable pass/fail conditions for other goals.
- **Output:** `evaluation_plan.md` (canonical Stage 8 output, produced via `eval-planner`; replaces the legacy name `verification_plan.md`), proposed `evidence_pack/` structure

---

## Execution Rules

1. All acceptance criteria must be **observable and testable**. Numeric thresholds are required for quantitative goals, not for every requirement; boolean, format and set criteria are valid.
2. I/O contracts specify **type and applicable constraints**. Units, shapes, coordinate frames and ranges may be N/A when irrelevant; do not invent values to fill fields.
3. Token economy: prioritize file paths and symbol references. Do not paste large code blocks.
4. Support material acceptance, performance and accuracy claims with relevant evidence (tests, inspection, logs, measurements or sources). Preserve measurement conditions and units. Routine descriptions do not each need a separate artifact.
5. Record assumptions that affect correctness, scope or risk and define when they need validation. Separate an unvalidated assumption from a verified fact.
6. **Honor user-specified outputs and existing canonical locations.** For new projects without a layout, `rd/` for design artifacts and `reports/` for skill reports are optional defaults. Resolve shorthand filenames in this document against the project's chosen layout; do not move existing artifacts merely to adopt these defaults.
7. **Design forks follow the Design Fork Rules below** — choose the depth of comparison by uncertainty, impact and cost; do not impose a harness or mutation testing on every choice.
8. Start work when its predecessor artifacts meet explicit acceptance conditions. Independent work within the same stage may run in parallel. Keep one writer per file and one main writer for shared canonical artifacts and ledgers; other workers return findings or separate fragments. The main agent coordinates fanout within the runtime limit, including itself.
9. Preserve existing mandatory project gates, approvals, schemas and evidence requirements. These defaults do not retroactively weaken established controls.

---

## Design Fork Rules (설계 갈림길 규칙)

A *design fork* is a point where two or more reasonable rules or algorithms trade off differently on real inputs
(e.g., how to split width when content overflows, which floor to keep, how to round, which fallback to take).
A late fork may require rework, so resolve material uncertainty before investing in candidate-specific implementation.

1. **Scope.** Keep optimization and generalization within the authorized request. Record a material choice in the
   project's existing decision system when it uses one; a short rationale is sufficient for a small reversible choice.
2. **Proportionate comparison.** Use direct reasoning, existing tests or a small example for low-risk choices. Build
   a comparison harness when competing algorithms, performance/accuracy claims or expensive rework justify it.
   Prefer representative project data when outcomes depend on it; if unavailable, identify the limit and use suitable
   synthetic or invariant checks without presenting them as real-data validation. Do not access protected data merely
   to satisfy this default.
3. **Optional parallel probes.** Delegate independent candidates only when the benefit exceeds coordination cost.
   The main agent selects the number from ready tasks and available runtime slots, including its own slot. Each worker
   gets a unique probe directory and fixed inputs; the shared main tree is read-only. Return results and a short note.
4. **Decision evidence.** Compare the properties that matter to acceptance, quantitatively where relevant. Record the
   chosen option, rationale, evidence and remaining uncertainty. Reuse useful exploratory tests; apply further testing,
   mutation checks and independent review according to risk and existing project gates.
5. **Review notes.** Treat a design note as input for main-agent triage, not a verdict. Acceptance needs evidence suited
   to the claim: empirical trade-offs need representative measurements when feasible; a logical or format choice may
   use a contract citation, inspection or a small example. See `fresh-eyes-auditor` Delta mode D4.

---

## Output Templates

### REQ Block
```
- ID: REQ-###
- Context: (background and motivation)
- Inputs: (type; unit/range where applicable, otherwise N/A)
- Outputs: (type; unit/range where applicable, otherwise N/A)
- Constraints: (performance, memory, accuracy, etc.)
- Acceptance Criteria: Given <situation>, When <action>, Then <observable result> (numeric threshold / boolean / format / set criterion)
- Tests: unit / integration / e2e
- Evidence: (relevant check results, source or artifact paths; planned/unavailable evidence marked explicitly)
```

### UF Block
```
- UF-ID: UF-##
- Parent IF: IF-##
- Goal: (single responsibility statement)
- I/O Contract:
    Input:  <name>: <type>, <unit/shape or N/A>, <range or N/A>
    Output: <name>: <type>, <unit/shape or N/A>, <range or N/A>
- Algorithm Summary: (core algorithm in 1–3 lines)
- Edge Cases: (extreme values, null, overflow, etc.)
- Verification Plan: (test commands, coverage goals)
- Evidence Pack Fields: (if needed) scenario_id, run_id, metrics, environment, commit_sha (N/A/uncommitted where applicable)
```

---

## MCP Hooks (Optional)
- `mcp.shell`: run lint/tests/bench
- `mcp.filesystem`: create/update requirements, uf, verification_plan files
- `mcp.github`: open issues, link PRs, attach evidence artifacts

---

## Skill Integration

Use these skills for the stages selected by the request. Scheduling follows accepted input dependencies, rather than a
global sequential barrier: downstream work waits for its required predecessor artifacts to be accepted, while independent
items in the same stage can fan out. The main agent owns shared integration, assigns one writer per file and enforces the
total runtime capacity. Reuse completed, accepted stages instead of rerunning the entire pipeline.

| Skill | Stages | Input → Output |
|---|---|---|
| `req-elicitor` | **1–4** (entry point) | problem description → `requirements.md` |
| `if-designer` | **5–6** | `requirements.md` → `if_list.md` + `if_decomposition.md` |
| `uf-designer` | **7** | `if_decomposition.md` → `uf.md` |
| `uf-chain-validator` | **7.5** | `uf.md` + `if_list.md` → coverage review |
| `uf-if-debug-mapper` | **6–7** (debug) | UF/IF artifacts → debug map |
| `uf-implementor` | After Stage 7.5 | `uf.md` → implemented UF code |
| `if-integrator` | After UF implementation | UF code → IF-level modules |
| `eval-planner` | **8** | REQ/UF/IF blocks → `rd/evaluation_plan.md` |
| `eval-runner` | After Stage 8 | evaluation plan + results → metrics report |
| `ci-evidence-automation` | Stage 8+ | test results → evidence pack |
| `agent-orchestration` | All stages | applies agent role distribution |

See `references/reference.md` for full output templates.
