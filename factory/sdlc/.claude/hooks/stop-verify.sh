#!/usr/bin/env bash
# Stop hook: agent cannot finish while `make verify` is red. One retry only (loop guard).
input="$(cat)"
[ "$(jq -r '.stop_hook_active // false' <<<"$input")" = "true" ] && exit 0
cd "${CLAUDE_PROJECT_DIR:-$PWD}" || exit 0
if ! out="$(make verify 2>&1)"; then
  echo "make verify is failing. Fix before finishing. Tail:" >&2
  tail -40 <<<"$out" >&2
  exit 2
fi
exit 0
