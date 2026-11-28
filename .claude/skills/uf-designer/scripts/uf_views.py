#!/usr/bin/env python3
"""Generate/check optional, read-only per-IF views of one canonical uf.md.

Standard library only. See references/uf_views.md for the accepted Markdown,
manifest contract, conflict protection and exit semantics. Never writes the source.
CLI stdout and stderr use UTF-8, including when inherited Windows pipes use cp949.
"""

import argparse
import hashlib
import json
import os
import re
import shutil
import sys
import tempfile
from pathlib import Path


MANIFEST = "manifest.json"
GENERATOR = "uf-designer/uf_views.py"
VERSION = 1
VIEW_NAME = re.compile(r"uf_if[0-9]{2}\.md\Z", re.IGNORECASE)
UF_START = re.compile(r"^- UF-ID: (UF-([0-9]{2})-([0-9]{2}))[ \t]*$")
OWNER = re.compile(r"^[ \t]*(?:- )?(?:Ownership|Verification Owner|VerificationOwner):[ \t]*(.*?)[ \t]*$")
HEX = re.compile(r"[0-9a-f]{64}\Z")


class ViewError(ValueError):
    """An unsafe write or an invalid/stale view set."""


def sha(data):
    return hashlib.sha256(data).hexdigest()


def json_bytes(value):
    return (json.dumps(value, ensure_ascii=False, sort_keys=True, indent=2) + "\n").encode("utf-8")


def relative_source(source, output):
    try:
        return os.path.relpath(source, output).replace("\\", "/")
    except ValueError as exc:
        raise ViewError("source and output must share a drive for a portable relative source path") from exc


def is_link(path):
    return path.is_symlink() or (hasattr(path, "is_junction") and path.is_junction())


def configure_output():
    """Keep CLI diagnostics UTF-8 independently of the console/pipe code page."""
    for stream in (sys.stdout, sys.stderr):
        reconfigure = getattr(stream, "reconfigure", None)
        if reconfigure is not None:
            reconfigure(encoding="utf-8", errors="backslashreplace")


def active_lines(data):
    """Yield byte offsets and text outside fenced code and HTML comments."""
    try:
        data.decode("utf-8-sig")
    except UnicodeDecodeError as exc:
        raise ViewError("canonical source must be UTF-8 (optional BOM)") from exc
    offset, fence, comment = 0, None, False
    for index, raw in enumerate(data.splitlines(keepends=True)):
        line = raw.decode("utf-8").rstrip("\r\n")
        if index == 0:
            line = line.lstrip("\ufeff")
        if fence:
            marker = re.match(r"^ {0,3}(`{3,}|~{3,})(.*)$", line)
            if marker and marker[1][0] == fence[0] and len(marker[1]) >= len(fence) and not marker[2].strip():
                fence = None
            offset += len(raw)
            continue
        visible = line
        if comment:
            if "-->" not in visible:
                offset += len(raw)
                continue
            visible = visible.split("-->", 1)[1]
            comment = False
        while "<!--" in visible:
            before, after = visible.split("<!--", 1)
            if "-->" in after:
                visible = before + after.split("-->", 1)[1]
            else:
                visible, comment = before, True
                break
        marker = re.match(r"^ {0,3}(`{3,}|~{3,})(.*)$", visible)
        if marker:
            fence = marker[1]
        else:
            yield offset, visible
        offset += len(raw)
    if fence or comment:
        raise ViewError("unclosed fenced code block or HTML comment in canonical source")


def parse_blocks(data):
    """Only template bullet declarations define a UF; references do not."""
    lines = list(active_lines(data))
    starts = []
    for offset, line in lines:
        match = UF_START.fullmatch(line)
        if match:
            starts.append((offset, match[1], match[2]))
        elif re.match(r"^\s*-\s*UF-ID\b", line) or re.match(r"^#{1,6}\s+UF-[0-9]", line):
            raise ViewError(f"unsupported UF declaration: {line!r}; use '- UF-ID: UF-01-01'")
    if not starts:
        raise ViewError("no template UF declarations found; expected '- UF-ID: UF-01-01'")
    blocks, seen = [], set()
    for i, (start, uf_id, parent_number) in enumerate(starts):
        end = starts[i + 1][0] if i + 1 < len(starts) else len(data)
        end = min([end] + [offset for offset, line in lines
                           if start < offset < end and re.match(r"^#{1,6}\s", line)])
        block_lines = [text for offset, text in lines if start <= offset < end]
        if uf_id in seen:
            raise ViewError(f"duplicate UF-ID: {uf_id}")
        seen.add(uf_id)
        parents = [m[1] for line in block_lines if (m := re.fullmatch(r"- Parent IF: (IF-[0-9]{2})[ \t]*", line))]
        parent_declarations = [line for line in block_lines if re.match(r"^- Parent IF\b", line)]
        if len(parents) != 1 or len(parent_declarations) != 1 or parents[0] != f"IF-{parent_number}":
            raise ViewError(f"{uf_id}: exactly one Parent IF matching IF-{parent_number} is required")
        owners = [m[1] for line in block_lines if (m := OWNER.fullmatch(line))]
        if len(owners) > 1 or (owners and not owners[0]):
            raise ViewError(f"{uf_id}: ambiguous or empty verification ownership")
        blocks.append({"uf_id": uf_id, "parent_if": parents[0],
                       "verification_owner": owners[0] if owners else None,
                       "source_start_byte": start, "source_end_byte": end,
                       "raw": data[start:end]})
    return blocks


def expected_files(source, output, data):
    groups = {}
    for block in parse_blocks(data):
        groups.setdefault(block["parent_if"], []).append(block)
    relative = relative_source(source, output)
    source_info = {"path": relative, "sha256": sha(data), "size_bytes": len(data)}
    payload = {"generator": GENERATOR, "schema_version": VERSION,
               "source": source_info, "views": []}
    files = {}
    for parent, blocks in sorted(groups.items()):
        name = f"uf_if{parent[3:]}.md"
        header = (f"<!-- Generated by {GENERATOR}; READ ONLY. Edit the canonical source. -->\n"
                  f"# UF Blocks — {parent}\n\n"
                  f"Canonical source: `{relative}`\n"
                  f"Source SHA-256: `{source_info['sha256']}`\n\n").encode("utf-8")
        # The raw source spans, including their original line endings, are never rewritten.
        files[name] = header + b"".join(block["raw"] for block in blocks)
        payload["views"].append({"path": name, "parent_if": parent,
                                 "sha256": sha(files[name]),
                                 "blocks": [{key: value for key, value in block.items() if key != "raw"}
                                            for block in blocks]})
    payload["manifest_sha256"] = sha(json_bytes(payload))
    files[MANIFEST] = json_bytes(payload)
    return files


def read_owned_manifest(data, source_relative):
    try:
        payload = json.loads(data.decode("utf-8"))
        if not isinstance(payload, dict):
            raise ValueError("manifest must be an object")
        checksum = payload.pop("manifest_sha256")
        if checksum != sha(json_bytes(payload)):
            raise ValueError("manifest checksum mismatch")
        payload["manifest_sha256"] = checksum
        if data != json_bytes(payload):
            raise ValueError("manifest serialization was modified")
        if set(payload) != {"generator", "schema_version", "source", "views", "manifest_sha256"}:
            raise ValueError("unexpected manifest fields")
        if payload["generator"] != GENERATOR or type(payload["schema_version"]) is not int or payload["schema_version"] != VERSION:
            raise ValueError("unknown generator or manifest version")
        source_info = payload["source"]
        if not isinstance(source_info, dict) or set(source_info) != {"path", "sha256", "size_bytes"}:
            raise ValueError("invalid source metadata")
        if source_info["path"] != source_relative or not HEX.fullmatch(source_info["sha256"]):
            raise ValueError("manifest belongs to a different canonical source or has an invalid hash")
        if type(source_info["size_bytes"]) is not int or source_info["size_bytes"] < 1:
            raise ValueError("invalid source byte length")
        if not isinstance(payload["views"], list):
            raise ValueError("views must be a list")
        owned = {}
        seen_ids = set()
        for view in payload["views"]:
            if not isinstance(view, dict) or set(view) != {"path", "parent_if", "sha256", "blocks"}:
                raise ValueError("invalid view metadata")
            name, digest = view["path"], view["sha256"]
            if not VIEW_NAME.fullmatch(name) or name != name.lower() or name in owned or not HEX.fullmatch(digest):
                raise ValueError("unsafe/duplicate view path or invalid view hash")
            if view["parent_if"] != "IF-" + name[5:7] or not isinstance(view["blocks"], list) or not view["blocks"]:
                raise ValueError("invalid parent IF or empty block metadata")
            for block in view["blocks"]:
                if not isinstance(block, dict) or set(block) != {"uf_id", "parent_if", "verification_owner", "source_start_byte", "source_end_byte"}:
                    raise ValueError("invalid UF block metadata")
                uf_id = block["uf_id"]
                if not UF_START.fullmatch("- UF-ID: " + uf_id) or uf_id in seen_ids or block["parent_if"] != view["parent_if"] or uf_id[3:5] != name[5:7]:
                    raise ValueError("duplicate/mismatched UF block metadata")
                seen_ids.add(uf_id)
                owner = block["verification_owner"]
                if owner is not None and (not isinstance(owner, str) or not owner):
                    raise ValueError("invalid verification ownership metadata")
                start, end = block["source_start_byte"], block["source_end_byte"]
                if type(start) is not int or type(end) is not int or not 0 <= start < end <= source_info["size_bytes"]:
                    raise ValueError("invalid source byte range")
            owned[name] = digest
        if not owned:
            raise ValueError("manifest contains no views")
        return owned
    except (ValueError, KeyError, TypeError, UnicodeError) as exc:
        raise ViewError(f"invalid or modified {MANIFEST}: {exc}") from exc


def snapshot(output, names):
    state = {}
    for name in names:
        path = output / name
        if is_link(path) or (path.exists() and not path.is_file()):
            raise ViewError(f"refusing non-regular managed path: {path}")
        state[name] = path.read_bytes() if path.exists() else None
    return state


def view_names(output):
    return {path.name for path in output.iterdir() if VIEW_NAME.fullmatch(path.name)} if output.exists() else set()


def preflight(source, output, expected, prune):
    if is_link(output) or (output.exists() and not output.is_dir()):
        raise ViewError(f"output must be a regular directory: {output}")
    if not output.parent.is_dir():
        raise ViewError(f"output parent must already exist: {output.parent}")
    for name in expected:
        if (output / name).resolve() == source:
            raise ViewError("output would overwrite the canonical source")
    manifest_path = output / MANIFEST
    if is_link(manifest_path) or (manifest_path.exists() and not manifest_path.is_file()):
        raise ViewError(f"refusing non-regular manifest: {manifest_path}")
    owned = {}
    if manifest_path.exists():
        relative = relative_source(source, output)
        owned = read_owned_manifest(manifest_path.read_bytes(), relative)
    actual = view_names(output)
    unknown = actual - set(owned)
    if unknown:
        raise ViewError("unmanaged view file(s); preserve/move them before generation: " + ", ".join(sorted(unknown)))
    names = set(expected) | set(owned)
    before = snapshot(output, names)
    unowned_targets = [name for name in expected if name != MANIFEST and
                       before[name] is not None and name not in owned]
    if unowned_targets:
        raise ViewError("unmanaged output target(s): " + ", ".join(sorted(unowned_targets)))
    changed = [name for name, digest in owned.items() if before[name] is not None and sha(before[name]) != digest]
    if changed:
        raise ViewError("modified generated file(s); preserve edits before regeneration: " + ", ".join(sorted(changed)))
    obsolete = {name for name in owned if name not in expected and before[name] is not None}
    if obsolete and not prune:
        raise ViewError("obsolete intact generated view(s): " + ", ".join(sorted(obsolete)) +
                        "; preserve/move them or rerun with --prune")
    return before, actual, obsolete


def apply_batch(source, source_data, output, expected, before, actual, obsolete):
    """Stage the whole plan; recheck inputs; roll back ordinary write failures."""
    with tempfile.TemporaryDirectory(prefix=".uf-views-", dir=output.parent) as work:
        stage = Path(work)
        for name, data in expected.items():
            (stage / name).write_bytes(data)
        for name, data in before.items():
            if data is not None:
                (stage / (name + ".backup")).write_bytes(data)
        if source.read_bytes() != source_data or snapshot(output, before) != before or view_names(output) != actual:
            raise ViewError("source/views changed after preflight; nothing applied")
        created = not output.exists()
        output.mkdir(exist_ok=True)
        applied = []
        try:
            # Manifest last: a concurrent reader either sees a complete old set or detects drift.
            for name in sorted(set(expected) - {MANIFEST}):
                if before[name] != expected[name]:
                    os.replace(stage / name, output / name)
                    applied.append(name)
            for name in sorted(obsolete):
                (output / name).unlink()
                applied.append(name)
            if before[MANIFEST] != expected[MANIFEST]:
                os.replace(stage / MANIFEST, output / MANIFEST)
                applied.append(MANIFEST)
        except OSError:
            for name in reversed(applied):
                if before[name] is None:
                    (output / name).unlink()
                else:
                    shutil.copyfile(stage / (name + ".backup"), output / name)
            if created and not any(output.iterdir()):
                output.rmdir()
            raise


def run(source, output=None, check=False, required=False, prune=False):
    source = Path(source).resolve(strict=True)
    if not source.is_file():
        raise ViewError(f"canonical source is not a file: {source}")
    output = Path(output).absolute() if output is not None else source.parent / "uf_split"
    if check and not output.exists() and not is_link(output):
        if required:
            raise ViewError(f"required views are absent: {output}")
        return "SKIP — optional uf_split views are absent"
    data = source.read_bytes()
    expected = expected_files(source, output, data)
    if check:
        if is_link(output) or not output.is_dir():
            raise ViewError(f"view directory is not a regular directory: {output}")
        observed = snapshot(output, set(expected) | view_names(output))
        failures = [name for name, value in expected.items() if observed.get(name) != value]
        extra = view_names(output) - (set(expected) - {MANIFEST})
        if failures or extra:
            raise ViewError("views differ from canonical source (missing/modified/stale): " +
                            ", ".join(sorted(set(failures) | extra)))
        return f"PASS — {len(expected) - 1} view(s) and manifest match canonical source"
    before, actual, obsolete = preflight(source, output, expected, prune)
    apply_batch(source, data, output, expected, before, actual, obsolete)
    return f"GENERATED — {len(expected) - 1} view(s); canonical source unchanged"


def main(argv=None):
    configure_output()
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="the single canonical uf.md")
    parser.add_argument("--output-dir", type=Path, help="default: source parent / uf_split")
    parser.add_argument("--check", action="store_true", help="read-only drift check; absent optional views SKIP")
    parser.add_argument("--required", action="store_true", help="with --check: absent views FAIL")
    parser.add_argument("--prune", action="store_true", help="remove only obsolete, hash-verified generated views")
    args = parser.parse_args(argv)
    if args.required and not args.check:
        parser.error("--required is only valid with --check")
    if args.prune and args.check:
        parser.error("--prune cannot be combined with --check")
    try:
        print(run(args.source, args.output_dir, args.check, args.required, args.prune))
        return 0
    except (ViewError, OSError) as exc:
        print(f"FAIL — {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
