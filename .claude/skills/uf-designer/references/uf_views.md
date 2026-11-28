# Optional UF views: producer and consumer contract

`uf.md` is the single canonical source. `uf_split/` is an optional, generated,
read-only view beside that source. Create views only for an explicit user request
or a project workflow that needs them. A directory absent from an ordinary
canonical-only workflow is `SKIP`, never a failure caused by missing views.
Keep that selection in the existing project/task instructions; no new mandatory
tracking document is needed. If a project uses a custom output directory, pass the
same `--output-dir` to generation and validation.

## Accepted source syntax

The parser follows the actual `assets/uf_block_template.md` and the legacy
`validate_uf_design.py` list format. A complete source is provided in
`assets/uf_views_source.example.md`.

```markdown
- UF-ID: UF-01-01
- Parent IF: IF-01
- Goal: Validate normalized scalar input
- I/O Contract:
    Input: value: float64, scalar, finite range [0, 1]
    Output: value: float64, scalar, finite range [0, 1]
- Verification Plan:
    Ownership: UF-local
    Unit Verification:
      - tests/unit/test_values.py::test_reject_invalid_values
    Chain Verification: N/A — ownership: UF-local
```

- Source encoding: UTF-8 with optional BOM; LF and CRLF are accepted and preserved.
- A definition starts at an unindented `- UF-ID: UF-NN-NN` line. Both numbers have
  exactly two digits. Exactly one unindented `- Parent IF: IF-NN` must occur in the
  block and agree with its UF prefix. Duplicate UF declarations fail. Prose/table
  references to an ID do not create a block.
- A block ends at the next definition, an intervening ATX Markdown heading, or EOF.
  Headings can separate IF groups. UF headings such as `## UF-01-01`, table-only
  definitions and YAML definitions are unsupported and require an explicit
  canonical-format migration outside this tool. They are never silently converted.
- Fenced examples and HTML comments do not declare blocks/ownership. Unclosed
  fences/comments fail. Inline comments must not split a declaration line.
- The metadata parser accepts one ownership label: `Ownership`, `Verification Owner`
  or `VerificationOwner` (optionally preceded by `- `), with the original value
  retained. Multiple ownership declarations or an empty value fail as ambiguous.
- Legacy `Unit`/`Integration`/`Coverage` plans without ownership can still be viewed:
  the manifest records `verification_owner: null`. The generator does not infer an
  owner or change a legacy plan. Ownership/completeness gates still apply to the
  canonical document; generation is not a replacement for design validation.
- Block contents are opaque original byte spans. No IDs, ownership, contracts,
  names, test paths or formatting are rewritten. Non-UF preamble/IF group headings
  are not duplicated. Within each IF, source order is retained. This tool does not
  renumber gaps or repair broken chain contracts.

## CLI

```bash
# Generate only after a request/project workflow selects views.
python -B <uf-designer_dir>/scripts/uf_views.py rd/uf.md

# Read-only gate: absent directory => exit 0 / SKIP.
python -B <uf-designer_dir>/scripts/uf_views.py rd/uf.md --check

# Project explicitly requires views: absence => exit 1 / FAIL.
python -B <uf-designer_dir>/scripts/uf_views.py rd/uf.md --check --required

# Custom destination, same option for generation and checks.
python -B <uf-designer_dir>/scripts/uf_views.py uf.md --output-dir docs/uf_split

# Explicitly remove obsolete, intact, previously generated views after regrouping.
python -B <uf-designer_dir>/scripts/uf_views.py rd/uf.md --prune
```

Exit 0 means successful generation, a matching view set, or optional absence.
Exit 1 means invalid source, unsafe output/conflict, or missing/stale/modified views.
CLI argument errors use argparse's exit 2. `--required` is a check-only flag;
`--prune` cannot be used with `--check`. An existing empty directory or legacy view
directory without the manifest fails validation rather than counting as absence.
The selected source must exist even when an optional view directory is absent.

## Deterministic manifest and checks

`manifest.json` schema version 1 contains the generator identity, the canonical
source's relative path, SHA-256 and byte length; each generated view's filename,
parent IF and SHA-256; and every UF's ID, parent IF, raw owner value and original
start/end byte offsets. Its deterministic serialization has an additional
`manifest_sha256` over the serialized object without that field. No timestamp or
machine-specific absolute path appears. This checksum guards accidental edits;
it is not an authentication/signature mechanism.

Views contain only a source/hash header and original UF block bytes. One file is
generated for each parent IF that has a UF definition, in lexical parent-IF order.
`--check` reconstructs the entire expected view/manifest set from the selected
canonical source and compares bytes. It detects missing files, missing or changed
UF blocks, ownership/contract edits, reordered blocks, source drift, extra
`uf_ifNN.md` files and manifest changes. It never creates or repairs files.

Consumers use `uf.md` for declarations and gates. Do not enumerate both canonical
UF definitions and views as independent UF/test-plan entries. Before reading an
existing view, run the check; when views are explicitly required, add `--required`.
No view requirement is inferred merely from an IF existing in `if_list.md`.

## Safe regeneration and recovery

Generation validates all source declarations, ownership ambiguities, output
targets, manifest and previously generated hashes before changing any output.
Unknown `uf_ifNN.md` files, edited managed views, modified manifests, symbolic-link
output directories/managed files and canonical/output collisions block the entire
batch. All expected files are staged, inputs are rechecked, then the set is applied
with the manifest last. Ordinary write failures restore the preceding file bytes.
Avoid concurrent writers; an OS/process crash during multi-file replacement is not
an atomic directory transaction, and the read-only check detects an incomplete set.

Only files owned by a valid previous manifest may be replaced. A missing managed
view can be regenerated. Obsolete views remain protected unless `--prune` is
explicitly selected; pruning only removes named managed views whose current hashes
still match that manifest. All other files, such as `notes.md`, remain untouched.

For a legacy/manual view set or edits that must be kept, move the affected view set
and manifest to a separate location outside the generation directory before
regeneration. Reconcile intended definition changes into `uf.md` yourself, validate
the canonical design, then generate anew. The tool offers no force-overwrite flag
and never merges view edits back into the canonical source.

## Regression checks

```bash
python -B -m unittest discover -s <uf-designer_dir>/scripts/tests -v
```

The suite covers determinism, original byte/ID/owner preservation, source drift,
missing/extra files, manifest edits, duplicate IDs, parent mismatch, unsupported
syntax, optional/required absence, preflight conflicts, explicit safe pruning,
unrelated-file preservation and rollback after an injected write failure.
