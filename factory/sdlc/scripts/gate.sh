#!/usr/bin/env bash
# Deterministic checks an agent cannot talk its way past. Runs after `make verify`.
# Default diff = staged changes (loop). In CI: DIFF_ARGS="origin/main...HEAD" REQUIRE_LOCK=1
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$(git rev-parse --show-toplevel)"

DIFF_ARGS="${DIFF_ARGS:---cached}"
MAX_DIFF_LINES="${MAX_DIFF_LINES:-600}"
PROTECTED_RE='^(\.github/|\.claude/|scripts/|AGENTS\.md$|CLAUDE\.md$|Makefile$|\.agent/tests\.lock$)'
fail=0
err() { echo "GATE FAIL: $*" >&2; fail=1; }

# 1. locked tests untouched
TEST_LOCK_BIN="scripts/test-lock.sh"
if [ ! -f "$TEST_LOCK_BIN" ]; then
  TEST_LOCK_BIN="$SCRIPT_DIR/test-lock.sh"
fi
"$TEST_LOCK_BIN" check || fail=1

# 2. protected paths untouched
# shellcheck disable=SC2086
changed="$(git diff $DIFF_ARGS --name-only)"
bad="$(grep -E "$PROTECTED_RE" <<<"$changed" || true)"
[ -z "$bad" ] || err "protected paths changed: $(tr '\n' ' ' <<<"$bad")"

# 3. skipped / focused tests newly added
# shellcheck disable=SC2086
added="$(git diff $DIFF_ARGS -U0 | grep -E '^\+[^+]' || true)"
if grep -Eq 't\.Skip(Now)?\(|@pytest\.mark\.skip|pytest\.skip\(|(^|[^A-Za-z_])(it|test|describe)\.(skip|only)\(|(^|[^A-Za-z_])x(it|describe)\(|@Disabled|#\[ignore\]' <<<"$added"; then
  err "added skipped/focused tests"
fi

# 4. diff size cap (task too big = stop, split it)
# shellcheck disable=SC2086
n="$(git diff $DIFF_ARGS --numstat | awk '{a+=$1+$2} END{print a+0}')"
[ "$n" -le "$MAX_DIFF_LINES" ] || err "diff is $n lines (cap $MAX_DIFF_LINES). Split the task."

exit $fail
