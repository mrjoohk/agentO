#!/usr/bin/env bash
# package_check.sh - can the managed run build be made from scratch?
#
# Makes a clean work tree of the AO base commit, applies every patch made for
# that base in order (upstream/patches-v0.16.2 for AO v0.16.2, the default;
# upstream/patches for AO v0.14.7), puts the managedrun module beside it, builds
# ao.exe and runs go vet and the managed run service and httpd tests there.
# With a second argument (a commit of the same repository) it also compares
# the patched tree with that commit's tree.
#
# Run from Git Bash:
#   managedrun/scripts/package_check.sh [base-commit] [tree-to-compare]
#
# The work tree is made under $TMPDIR (default /c/Users/<user>/AppData/Local/Temp)
# and removed at the end unless KEEP=1. Nothing in the AO checkout's files is
# changed; only its list of work trees gains and loses one entry. AO=<folder>
# names another checkout than upstream/agent-orchestrator.
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
AGENTO="$(cd "$HERE/../.." && pwd)"
AO="${AO:-$AGENTO/upstream/agent-orchestrator}"
BASE="${1:-d3eb90a81d}"   # AO v0.16.2; e16e6f002 is AO v0.14.7
COMPARE="${2:-}"
TMP="${TMPDIR:-/c/Users/$USERNAME/AppData/Local/Temp}"
DIR="$TMP/ao-pkg-check-$(date +%Y%m%d-%H%M%S)"
G="git -c safe.directory=* -c core.autocrlf=false -c core.safecrlf=false -c user.name=pkg -c user.email=pkg@example.invalid"

# Which patches belong to the base.
case "$(cd "$AO" && $G rev-parse "$BASE^{commit}")" in
  d3eb90a81d179d9814e5ad280face59c8a16aed4) PATCHES="$AGENTO/upstream/patches-v0.16.2" ;;
  e16e6f002*) PATCHES="$AGENTO/upstream/patches" ;;
  *) echo "FAIL: no patches were made for $BASE"; exit 1 ;;
esac

# The order the patches were made in. For v0.16.2 they are numbered p01, p02
# and so on. For v0.14.7, b18 and later are numbered (b100
# comes after b99: sorted by number, not by name); the first seven are not.
if [ "$PATCHES" = "$AGENTO/upstream/patches-v0.16.2" ]; then
  ORDER="$(ls "$PATCHES" | grep -E '^p[0-9]+_.*\.patch$' | sed 's/\.patch$//' | sort -V)"
else
  ORDER="b01_managedrun_sqlite b15a_managedrun_session_port b15b_managedrun_rotation_prompter b16_managedrun_daemon_api b12prep_worker_permission_mode f14_managedrun_no_escalation b17_managedrun_host_capacity"
  ORDER="$ORDER $(ls "$PATCHES" | grep -E '^b(1[89]|[2-9][0-9]|[1-9][0-9]{2})_' | sed 's/\.patch$//' | sort -V)"
fi

cleanup() {
  if [ "${KEEP:-0}" != "1" ] && [ -d "$DIR" ]; then
    (cd "$AO" && $G worktree remove --force "$DIR") || true
  fi
}
trap cleanup EXIT

cd "$AO"
$G worktree add -q --detach "$DIR" "$BASE"
cd "$DIR"
n=0
for p in $ORDER; do
  if ! $G apply --index "$PATCHES/$p.patch"; then
    echo "FAIL: patch $p does not apply on top of the ones before it"
    exit 1
  fi
  $G commit -q -m "$p"
  n=$((n + 1))
done
echo "applied $n patches on $BASE"
echo "tree: $($G rev-parse 'HEAD^{tree}')"
if [ -n "$COMPARE" ]; then
  if [ "$($G rev-parse 'HEAD^{tree}')" = "$($G rev-parse "$COMPARE^{tree}")" ]; then
    echo "same tree as $COMPARE"
  else
    echo "FAIL: the tree differs from $COMPARE"
    $G diff --stat "$COMPARE" HEAD | tail -5
    exit 1
  fi
fi

cp -r "$AGENTO/managedrun" "$DIR/managedrun"
rm -f "$DIR"/managedrun/scripts/*.log
cd "$DIR/backend"
go build -buildvcs=false -o "$DIR/ao-pkg.exe" ./cmd/ao
echo "built ao.exe: $(wc -c < "$DIR/ao-pkg.exe") bytes, $("$DIR/ao-pkg.exe" --version | head -1)"
go vet ./internal/service/managedrun/ ./internal/httpd/controllers/ ./internal/daemon/ ./internal/adapters/managedrunsession/
go test -buildvcs=false ./internal/service/managedrun/ ./internal/httpd/
echo "PACKAGE CHECK OK"
