---
name: req-elicitor
description: >
  Executes core-engineering Stages 1–4: transforms a natural-language problem description
  into four structured design artifacts — problem_statement.md, clarification_log.md,
  assumptions_and_constraints.md, and requirements.md (REQ Blocks with observable
  Given/When/Then acceptance criteria). This is the mandatory entry point for every
  new core-engineering project. Trigger whenever the user describes a problem they want
  to design or engineer, says things like "문제 정의해줘", "요구사항 뽑아줘", "REQ 써줘",
  "requirements 만들어줘", "프로젝트 시작", "설계 시작", or provides a problem background
  and wants to proceed with structured engineering. Also trigger before running
  if-designer or uf-implementor when no requirements.md exists yet.
---

Path examples below use the new-project convention. Honor user-specified and existing canonical locations first; search those before treating a shorthand input as missing. Do not move existing documents to satisfy these examples.

# Req-Elicitor — Core Engineering Stages 1–4

This skill converts a problem description into four machine-readable design artifacts
that downstream skills (`if-designer`, `uf-implementor`, etc.) depend on.

> **Artifact location:** all four outputs are written under `rd/` by the new-project design-folder convention
> (`rd/problem_statement.md`, `rd/clarification_log.md`, `rd/assumptions_and_constraints.md`,
> `rd/requirements.md`). Bare filenames below are shorthand for these paths.

> **Read `references/reference.md`** for all output templates before writing any file.
> **Copy templates from `assets/`** — fill in the blanks rather than writing from scratch.

---

## Bundled Resources

| File | When to use |
|---|---|
| `references/reference.md` | Full templates for all 4 output documents + REQ Block format |
| `references/examples.md` | Worked example of a complete requirements.md |
| `assets/problem_statement_template.md` | Copy → fill for Stage 1 output |
| `assets/clarification_log_template.md` | Copy → fill for Stage 2 output |
| `assets/assumptions_constraints_template.md` | Copy → fill for Stage 3 output |
| `assets/requirements_template.md` | Copy → fill for Stage 4 output (one block per REQ) |
| `scripts/validate_requirements.py` | Run after generating requirements.md to verify completeness |

---

## Execution Flow

### Phase A — Stage 1: Problem Definition (autonomous)

Read the user's problem description and write `problem_statement.md`.
Use the template in `assets/problem_statement_template.md`.

- Keep the background to 1–3 sentences.
- Identify the system, team/stakeholders, and timeline impact.
- List any constraints that are already explicit in the user's description.

**Output:** `problem_statement.md`

---

### Phase B — Stage 2: Clarification (interactive — ask the user)

Reuse answers already available in the request and project. Ask only questions whose answers materially affect scope, acceptance, permissions, or a dependent step; group the essential questions. Continue independent work with explicit reversible assumptions.

Possible questions focus on:
- **Numeric thresholds** not yet stated ("what latency is acceptable?", "how large is the dataset?")
- **Boundary conditions** ("what happens if input is empty / malformed?")
- **Stakeholder constraints** ("is there a hard deadline?", "GPU available?")
- **Scope boundaries** ("is X in scope or out?")

Wait for required answers before dependent work. A worker returns required questions to the main agent rather than asking the user or stopping unrelated tasks.
Record available answers and relevant assumptions in `clarification_log.md` using `assets/clarification_log_template.md`. Mark remaining questions `[UNRESOLVED]`; do not invent answers.

**Output:** `clarification_log.md`

---

### Phase C — Stage 3: Problem Elaboration (autonomous after Phase B)

Synthesize the clarification answers into `assumptions_and_constraints.md`.
Use `assets/assumptions_constraints_template.md`.

- Constraints: performance, memory, accuracy, regulations — use numeric bounds where meaningful, or explicit boolean, format, set-membership, and procedural conditions.
- Boundary Conditions: min/max input ranges, extreme cases.
- Assumptions: anything assumed but not confirmed → mark as `Unvalidated`.

**Output:** `assumptions_and_constraints.md`

---

### Phase D — Stage 4: Requirements Elicitation (autonomous after Phase C)

Write `requirements.md` containing one REQ Block per distinct functional or non-functional requirement.

**Critical rules for REQ blocks:**
- Every Acceptance Criterion must use filled **Given / When / Then** clauses with an **observable result**. Use numeric thresholds for quantitative requirements; booleans, exact formats, set membership, and specified errors are valid results too.
  - Bad: "Then the response is fast"
  - Good: "Then response time ≤ 200 ms at the 95th percentile under 100 concurrent users"
  - Good: "Then the original file bytes remain unchanged and the command returns a conflict error"
- I/O contracts specify **type** and applicable unit, shape, range, schema, or valid-value set. Mark irrelevant fields N/A with a reason.
- Tests name relevant unit, integration, or E2E methods and intended paths; mark inapplicable levels N/A rather than inventing work.
- Reuse existing REQ IDs; allocate unique IDs using the project's convention. For a new document, start at REQ-001.
- Separate functional REQs from non-functional REQs with a section heading.

Use the template in `assets/requirements_template.md` for each block.

**Output:** `requirements.md`

---

### Phase E — Validation

After writing `requirements.md`, run the validation script:

```bash
python <skill_dir>/scripts/validate_requirements.py requirements.md
```

Fix any failures before handing off to the next skill.

---

## Downstream Handoff

Once all four files exist and validation passes, tell the user:

```
✅ Stages 1–4 complete. Output files:
  - rd/problem_statement.md
  - rd/clarification_log.md
  - rd/assumptions_and_constraints.md
  - rd/requirements.md (REQ-001 ~ REQ-N)

Gate G1 (clarification): <PASS | BLOCKED>
Next step → run /if-designer with rd/requirements.md as input (Stage 5–6).
```

**Gate G1 — Unresolved-clarification check (before handoff):**
- If an `[UNRESOLVED]` item prevents defining or safely meeting a REQ's acceptance condition, I/O contract, required permission, or scope, mark the affected REQ `[GATE-BLOCKED: Q-##]`. Hold only its dependent work; independent accepted REQs may proceed.
- Other unresolved items → `Gate G1: PASS (WARN: N unresolved)` with assumptions and a revisit condition in the handoff. Numeric and non-numeric criteria use the same blocking test.

---

## Quality Checklist

Before finishing, verify:
- [ ] Every REQ has an observable acceptance result, with numeric bounds where applicable
- [ ] I/O types and applicable contract fields are explicit; irrelevant fields are marked N/A
- [ ] All assumptions are listed as `Unvalidated`
- [ ] No REQ is ambiguous about what "done" looks like
- [ ] REQ IDs are unique and preserve the project's existing allocation convention
