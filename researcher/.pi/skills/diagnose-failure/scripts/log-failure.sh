#!/usr/bin/env bash
# Append a failure entry to the failure log.
# Usage: log-failure.sh <description> <category> <topology> <protocol_summary>
set -euo pipefail

DESCRIPTION="${1:?Usage: log-failure.sh <description> <category> <topology> <protocol_summary>}"
CATEGORY="${2:?}"
TOPOLOGY="${3:?}"
PROTOCOL="${4:?}"
TIMESTAMP=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
LOG_FILE="output/failure-log.json"

mkdir -p output

if [[ ! -f "$LOG_FILE" ]]; then
    printf "[]" > "$LOG_FILE"
fi

python3 - "$LOG_FILE" "$TIMESTAMP" "$DESCRIPTION" "$CATEGORY" "$TOPOLOGY" "$PROTOCOL" <<'EOF'
import json, sys

log_file, timestamp, description, category, topology, protocol = sys.argv[1:7]

with open(log_file) as f:
    log = json.load(f)

log.append({
    "timestamp": timestamp,
    "description": description,
    "category": category,
    "topology": topology,
    "protocol_summary": protocol
})

with open(log_file, "w") as f:
    json.dump(log, f, indent=2)

print(f"Failure logged (entry {len(log)}) → {log_file}")
EOF
