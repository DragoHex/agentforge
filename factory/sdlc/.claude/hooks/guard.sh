#!/usr/bin/env bash
# PreToolUse guard. Exit 2 = block, stderr goes back to the agent. Needs jq.
input="$(cat)"
tool="$(jq -r '.tool_name // ""' <<<"$input")"
root="${CLAUDE_PROJECT_DIR:-$PWD}"

block() { echo "BLOCKED by guard: $1" >&2; exit 2; }

case "$tool" in
  Bash)
    cmd="$(jq -r '.tool_input.command // ""' <<<"$input")"
    if grep -Eq 'rm +-[a-zA-Z]*r[a-zA-Z]*f? +(/|~|\$HOME)|git +push|git +reset +--hard|git +clean +-[a-z]*f|--no-verify|curl[^|]*\|[^|]*(sh|bash)|chmod +-R +777|DROP +(TABLE|DATABASE)' <<<"$cmd"; then
      block "dangerous command. Ask the human if you truly need it."
    fi
    if grep -Eq '(>|tee +|sed +-i|mv +|rm +).*(\.github/|\.claude/|scripts/|AGENTS\.md|Makefile|\.agent/tests\.lock)' <<<"$cmd"; then
      block "shell write to a protected path."
    fi
    ;;
  Edit|Write|MultiEdit)
    f="$(jq -r '.tool_input.file_path // ""' <<<"$input")"
    rel="${f#"$root"/}"
    if grep -Eq '^(\.github/|\.claude/|scripts/|AGENTS\.md$|CLAUDE\.md$|Makefile$|\.agent/tests\.lock$|\.env)' <<<"$rel"; then
      block "protected path: $rel. Write the request in .agent/PROGRESS.md instead."
    fi
    if [ -f "$root/.agent/tests.lock" ] && cut -c42- "$root/.agent/tests.lock" | grep -Fxq -- "$rel"; then
      block "locked test: $rel. Fix the implementation, not the test."
    fi
    ;;
esac
exit 0
