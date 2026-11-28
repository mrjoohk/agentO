# Examples: Core Engineering

## Test Prompt 1: Problem → Requirements Elicitation
```
"A real-time image processing pipeline is experiencing frame drops.
 Perform Stages 1–4 and write problem_statement.md, clarification_log.md,
 assumptions_and_constraints.md, and requirements.md.
 Include numeric acceptance criteria (Given/When/Then + thresholds) in REQ blocks."
```

**Expected Output:**
- `problem_statement.md` — background and scope of impact
- `clarification_log.md` — ambiguity Q&A
- `assumptions_and_constraints.md` — constraints, boundaries, assumptions
- `requirements.md` — REQ-001 through REQ-N (with numeric acceptance criteria)

---

## Test Prompt 2: IF Identification → UF Decomposition
```
"Using requirements.md as input, perform Stages 5–7.
 Write the Integration Function (IF) list and IF→UF decomposition results.
 Include I/O contracts and verification plans in each UF block."
```

**Expected Output:**
- `if_list.md` — IF-01 through IF-N (with system boundary diagram)
- `if_decomposition.md` — subfunctions tree per IF
- `uf.md` — UF-01 through UF-N (with I/O contracts and verification plans)

---

## Test Prompt 3: Write Verification Plan
```
"Based on uf.md, perform Stage 8.
 Propose unit/integration/e2e test plans and evidence_pack/ structure.
 Specify regression thresholds numerically."
```

**Expected Output:**
- `evaluation_plan.md` — staged test plan with coverage goals
- Proposed `evidence_pack/` structure

---

## Test Prompt 4: Minimal Diff Refactoring
```
"Remove redundant assignments in src/pipeline/processor.py.
 Do not change behavior; output only in diff format.
 Add unit tests that guarantee output equivalence."
```

**Expected Output:**
- `git diff`-format patch
- Behavioral equivalence unit tests

---

## Output Quality Checklist
- [ ] Requirements have observable acceptance criteria; quantitative goals use numeric thresholds, other goals use boolean, format or set criteria
- [ ] I/O contracts specify type and applicable constraints; irrelevant unit/shape/range fields are N/A with a reason
- [ ] All Assumptions are explicitly recorded
- [ ] UF-ID and IF-ID linkage is clear
- [ ] Material acceptance/performance/accuracy claims cite relevant evidence; missing evidence and assumptions are explicit
- [ ] Required predecessor artifacts are accepted before dependent work starts; independent work respects one writer per file and total runtime capacity
- [ ] Existing mandatory project controls are preserved
