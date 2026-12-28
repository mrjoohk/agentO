#!/usr/bin/env bash
# package_check.sh - can the managed run build be made from scratch?
#
# Makes a clean work tree of the AO base commit, applies every patch of
# upstream/patches in order, puts the managedrun module beside it, builds
# ao.exe and runs go vet and the managed run service and httpd tests there.
# With a second argument (a commit of the same repository) it also compares
# the patched tree with that commit's tree.
#
# Run from Git Bash:
#   managedrun/scripts/package_check.sh [base-commit] [tree-to-compare]
#
# The work tree is made under $TMPDIR (default /c/Users/<user>/AppData/Local/Temp)
# and removed at the end unless KEEP=1. Nothing in the AO checkout's files is
# changed; only its list of work trees gains and loses one entry.
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
AGENTO="$(cd "$HERE/../.." && pwd)"
AO="$AGENTO/upstream/agent-orchestrator"
PATCHES="$AGENTO/upstream/patches"
BASE="${1:-e16e6f002}"   # AO v0.14.7
COMPARE="${2:-}"
TMP="${TMPDIR:-/c/Users/$USERNAME/AppData/Local/Temp}"
DIR="$TMP/ao-pkg-check-$(date +%Y%m%d-%H%M%S)"
G="git -c safe.directory=* -c core.autocrlf=false -c core.safecrlf=false -c user.name=pkg -c user.email=pkg@example.invalid"

# The order the patches were made in. b18 and later are numbered (b100
# comes after b99: sorted by number, not by name); the first seven are not.
ORDER="b01_managedrun_sqlite b15a_managedrun_session_port b15b_managedrun_rotation_prompter b16_managedrun_daemon_api b12prep_worker_permission_mode f14_managedrun_no_escalation b17_managedrun_host_capacity"
ORDER="$ORDER $(ls "$PATCHES" | grep -E '^b(1[89]|[2-9][0-9]|[1-9][0-9]{2})_' | sed 's/\.patch$//' | sort -V)"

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
