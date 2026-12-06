#!/usr/bin/env bash
# Freeze reviewed tests so the agent cannot edit them to get green.
#   scripts/test-lock.sh lock    record hashes of current test files (human, after reviewing tests)
#   scripts/test-lock.sh check   fail if any locked test was modified or deleted (new tests are allowed)
#   scripts/test-lock.sh restore revert modified/deleted locked tests to HEAD
# Lock is protected by CODEOWNERS + gate.sh + the edit hook. Unlock = human edits/regenerates it.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
LOCK=".agent/tests.lock"

# Adjust to your repo layout.
PATHSPECS=(
  ':(glob)tests/**' ':(glob)test/**' ':(glob)**/testdata/**'
  ':(glob)**/*_test.go' ':(glob)**/test_*.py' ':(glob)**/*_test.py'
  ':(glob)**/*.test.[jt]s' ':(glob)**/*.spec.[jt]s'
)

manifest() {
  git ls-files -co --exclude-standard -- "${PATHSPECS[@]}" | LC_ALL=C sort -u |
  while IFS= read -r f; do
    [ -f "$f" ] || continue
    printf '%s %s\n' "$(git hash-object -- "$f")" "$f"
  done
}

case "${1:-}" in
  lock)
    mkdir -p .agent
    manifest > "$LOCK"
    echo "locked $(wc -l < "$LOCK" | tr -d ' ') test files -> $LOCK"
    ;;
  check)
    if [ ! -f "$LOCK" ]; then
      echo "test-lock: no lock file" >&2
      [ "${REQUIRE_LOCK:-0}" = "1" ] && exit 1
      exit 0
    fi
    changed="$(LC_ALL=C comm -23 <(LC_ALL=C sort "$LOCK") <(manifest | LC_ALL=C sort) || true)"
    if [ -n "$changed" ]; then
      echo "test-lock: locked tests modified or deleted:" >&2
      cut -c42- <<<"$changed" >&2
      exit 1
    fi
    ;;
  restore)
    # Revert tampered locked tests to HEAD. Used by loop.sh after a failed attempt.
    [ -f "$LOCK" ] || exit 0
    while IFS= read -r line; do
      f="${line:41}"; h="${line:0:40}"
      if [ ! -f "$f" ] || [ "$(git hash-object -- "$f")" != "$h" ]; then
        git checkout -q HEAD -- "$f" 2>/dev/null || true
      fi
    done < "$LOCK"
    ;;
  *) echo "usage: $0 lock|check|restore" >&2; exit 2 ;;
esac
