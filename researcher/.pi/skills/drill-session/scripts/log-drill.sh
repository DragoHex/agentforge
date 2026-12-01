#!/usr/bin/env bash
# Append a Q&A turn to the drill log.
# Usage: log-drill.sh <question> <answer> <verdict>
# Verdict: correct | vague | wrong | off_track
set -euo pipefail

QUESTION="${1:?Usage: log-drill.sh <question> <answer> <verdict>}"
ANSWER="${2:?}"
VERDICT="${3:?}"
TIMESTAMP=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
LOG_FILE="output/drill-log.json"

mkdir -p output

if [[ ! -f "$LOG_FILE" ]]; then
    printf "[]" > "$LOG_FILE"
fi

python3 - "$LOG_FILE" "$TIMESTAMP" "$QUESTION" "$ANSWER" "$VERDICT" <<'EOF'
import json, sys

log_file, timestamp, question, answer, verdict = sys.argv[1:6]

with open(log_file) as f:
    log = json.load(f)

log.append({
    "timestamp": timestamp,
    "question": question,
    "answer": answer,
    "verdict": verdict
})

with open(log_file, "w") as f:
    json.dump(log, f, indent=2)

print(f"Turn {len(log)} logged ({verdict}) → {log_file}")
EOF
