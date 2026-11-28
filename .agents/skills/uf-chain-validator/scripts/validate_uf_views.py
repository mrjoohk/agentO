#!/usr/bin/env python3
"""Read-only Gate 3 check for optional UF views, sharing the producer's checker.

CLI stdout/stderr and the producer child diagnostics use UTF-8 on every platform.
"""

import argparse
import subprocess
import sys
from pathlib import Path


def configure_output():
    """Match the producer's output contract even with inherited cp949 pipes."""
    for stream in (sys.stdout, sys.stderr):
        reconfigure = getattr(stream, "reconfigure", None)
        if reconfigure is not None:
            reconfigure(encoding="utf-8", errors="backslashreplace")


def main(argv=None):
    configure_output()
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path("."))
    parser.add_argument("--source", type=Path, help="canonical UF source, relative to --root or absolute")
    parser.add_argument("--output-dir", type=Path, help="views directory, relative to --root or absolute")
    parser.add_argument("--required", action="store_true", help="explicit project requirement: absent views fail")
    parser.add_argument("--generator", type=Path, help="producer uf_views.py, default: sibling uf-designer")
    args = parser.parse_args(argv)
    root = args.root.resolve()
    source = args.source
    if source is None:
        source = next((root / path for path in ("rd/uf.md", "uf.md") if (root / path).is_file()), None)
    elif not source.is_absolute():
        source = root / source
    if source is None or not source.is_file():
        print("FAIL — canonical UF source not found (rd/uf.md, uf.md or --source)", file=sys.stderr)
        return 1
    output = args.output_dir
    if output is None:
        output = source.parent / "uf_split"
    elif not output.is_absolute():
        output = root / output
    output_link = output.is_symlink() or (hasattr(output, "is_junction") and output.is_junction())
    if not output.exists() and not output_link:
        if args.required:
            print(f"FAIL — explicitly required views are absent: {output}", file=sys.stderr)
            return 1
        print("SKIP — optional uf_split views are absent")
        return 0
    generator = args.generator or Path(__file__).resolve().parents[2] / "uf-designer" / "scripts" / "uf_views.py"
    if not generator.is_file():
        print("FAIL — existing views cannot be checked: producer uf_views.py unavailable; "
              "supply --generator or install sibling uf-designer", file=sys.stderr)
        return 1
    # Interpreter flags do not propagate to child processes. The child also
    # configures its streams explicitly because PYTHONIOENCODING can override -X.
    command = [sys.executable, "-B", "-X", "utf8", str(generator), str(source),
               "--output-dir", str(output), "--check"]
    if args.required:
        command.append("--required")
    try:
        return subprocess.run(command, check=False).returncode
    except OSError as exc:
        print(f"FAIL — view checker could not run: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
