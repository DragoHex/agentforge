#!/usr/bin/env bash
# Ralph-style loop. One task per iteration, FRESH agent context every time.
# Agent edits files. Loop owns verify, gate, tick, commit. Verification, not the agent, decides "done".
#
#   scripts/loop.sh specs/<feature>.md
#
# Env: AGENT_CMD (reads prompt on stdin), MAX_ITERS, MAX_STUCK, ITER_TIMEOUT
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

SPEC="${1:?usage: scripts/loop.sh specs/<feature>.md}"
MAX_ITERS="${MAX_ITERS:-20}"
MAX_STUCK="${MAX_STUCK:-3}"          # attempts per task before handing back to human
ITER_TIMEOUT="${ITER_TIMEOUT:-1800}" # seconds per agent run (needs coreutils `timeout`; skipped if absent)
# Swap for any agent CLI that takes a prompt on stdin. Check your CLI's flags.
AGENT_CMD="${AGENT_CMD:-claude -p --permission-mode acceptEdits --max-turns 40}"

BRANCH="agent/$(basename "$SPEC" .md)"
PROGRESS=".agent/PROGRESS.md"
METRICS=".agent/metrics.csv"
LOG_DIR=".agent/logs"
mkdir -p .agent "$LOG_DIR"; touch "$PROGRESS"
[ -f "$METRICS" ] || echo "ts,spec,task_line,iter,result,seconds" > "$METRICS"

[ -z "$(git status --porcelain -- . ':!.agent')" ] || { echo "dirty tree: commit or stash first" >&2; exit 1; }
if git rev-parse --verify -q "$BRANCH" >/dev/null; then git checkout -q "$BRANCH"; else git checkout -q -b "$BRANCH"; fi

run_agent() {
  # shellcheck disable=SC2086
  if command -v timeout >/dev/null 2>&1; then timeout "$ITER_TIMEOUT" $AGENT_CMD; else $AGENT_CMD; fi
}

prev_line=""; attempts=0
for ((i=1; i<=MAX_ITERS; i++)); do
  entry="$(grep -n -m1 '^- \[ \] ' "$SPEC" || true)"
  [ -n "$entry" ] || { echo "all tasks done on $BRANCH"; exit 0; }
  lineno="${entry%%:*}"
  task="$(sed -E 's/^[0-9]+:- \[ \] //' <<<"$entry")"

  if [ "$lineno" = "$prev_line" ]; then attempts=$((attempts+1)); else attempts=1; : > .agent/last_failure.txt; fi
  prev_line="$lineno"
  if [ "$attempts" -gt "$MAX_STUCK" ]; then
    echo "STUCK on '$task' after $MAX_STUCK attempts. Tree left as-is for human. Logs: $LOG_DIR" >&2
    exit 2
  fi

  prompt="$(mktemp)"
  {
    echo "Read AGENTS.md, $SPEC and $PROGRESS first."
    echo "Implement ONLY this task, nothing else: $task"
    echo "Obey AGENTS.md hard rules. Do not commit. Do not tick the checkbox (the loop does)."
    echo "Finish by running 'make verify' and fixing failures. Append 2-3 lines of learnings to $PROGRESS."
    if [ "$attempts" -gt 1 ] && [ -s .agent/last_failure.txt ]; then
      echo; echo "Previous attempt FAILED. Tail of the output:"; tail -60 .agent/last_failure.txt
    fi
  } > "$prompt"

  echo "[iter $i] attempt $attempts: $task"
  start=$SECONDS
  run_agent < "$prompt" > "$LOG_DIR/iter-$i.log" 2>&1 || echo "[iter $i] agent exited non-zero (see log)" >&2
  rm -f "$prompt"

  git add -A
  if make verify > .agent/verify.log 2>&1 && scripts/gate.sh > .agent/gate.log 2>&1; then
    sed -i.bak "${lineno}s/^- \[ \]/- [x]/" "$SPEC" && rm -f "$SPEC.bak"
    git add -A
    git commit -qm "agent: $task"
    result=pass
  else
    cat .agent/verify.log .agent/gate.log > .agent/last_failure.txt 2>/dev/null || true
    result=fail
    scripts/test-lock.sh restore || true   # undo any tampering with locked tests; next attempt starts clean
    git add -A
  fi
  echo "$(date -u +%FT%TZ),$SPEC,$lineno,$i,$result,$((SECONDS-start))" >> "$METRICS"
  echo "[iter $i] $result"
done
echo "max iterations ($MAX_ITERS) reached" >&2
exit 3
