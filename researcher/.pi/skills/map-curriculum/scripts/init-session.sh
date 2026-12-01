#!/usr/bin/env bash
# Initialize a study session record.
# Usage: init-session.sh <topic> <goal> <total_hours>
set -euo pipefail

TOPIC="${1:?Usage: init-session.sh <topic> <goal> <total_hours>}"
GOAL="${2:?}"
TOTAL_HOURS="${3:?}"
RESEARCH_HOURS=$(awk "BEGIN {printf \"%.1f\", $TOTAL_HOURS * 0.1}")
CREATED_AT=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
OUTPUT_FILE="output/session.json"

mkdir -p output

cat > "$OUTPUT_FILE" <<EOF
{
  "topic": "$TOPIC",
  "goal": "$GOAL",
  "total_hours": $TOTAL_HOURS,
  "research_hours": $RESEARCH_HOURS,
  "created_at": "$CREATED_AT",
  "status": "active"
}
EOF

printf "Session initialized: %s\n" "$OUTPUT_FILE"
printf "  Topic: %s\n" "$TOPIC"
printf "  Goal:  %s\n" "$GOAL"
printf "  Total hours: %s  (research phase: %s)\n" "$TOTAL_HOURS" "$RESEARCH_HOURS"
