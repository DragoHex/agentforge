#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

MODEL="${PI_MODEL:-gemma4:e4b}"
PROVIDER="${PI_PROVIDER:-ollama}"
THINKING="${PI_THINKING:-medium}"
OUT="${RESEARCHER_OUT:-output}"

log_step() { printf "\n\033[1;36m==> %s\033[0m\n" "$*" >&2; }
log_done() { printf "\033[1;32m✓\033[0m  %s\n" "$*" >&2; }
log_info() { printf "\033[2m    %s\033[0m\n" "$*" >&2; }

activate_venv() {
    [[ -d venv ]] && source venv/bin/activate || true
}

ingest_source() {
    local src="${1:?Usage: ./run.sh ingest <file.pdf|url>}"
    activate_venv
    mkdir -p "${OUT}"
    log_step "Ingesting: $src"
    if [[ "$src" == http* ]]; then
        python3 .pi/skills/ingest-source/extract_webpage.py "$src" \
            --output "${OUT}/extracted-source.md"
    else
        python3 .pi/skills/ingest-source/extract_pdf.py "$src" \
            --output "${OUT}/extracted-source.md"
    fi
    log_done "Ingestion complete → ${OUT}/extracted-source.md"
}

case "${1:-}" in
  ingest)
    ingest_source "${2:?Usage: ./run.sh ingest <file.pdf|url>}"
    ;;
  review)
    log_step "Cards due today..."
    python3 .pi/skills/track-retention/scripts/srm-due.py "${OUT}/deck.json"
    ;;
  score)
    card_id="${2:?Usage: ./run.sh score <card_id> <0-5>}"
    quality="${3:?Usage: ./run.sh score <card_id> <0-5>}"
    python3 .pi/skills/track-retention/scripts/srm-update.py \
        "${OUT}/deck.json" "$card_id" "$quality"
    log_done "Card ${card_id} updated."
    ;;
  ""|chat)
    log_step "Starting researcher session..."
    log_info "Model: ${MODEL} (${PROVIDER})"
    log_info "Skills: /skill:ingest-source, /skill:map-curriculum, /skill:drill-session,"
    log_info "        /skill:evaluate-explanation, /skill:diagnose-failure, /skill:track-retention"
    printf "\n"
    exec env PI_MODEL="$MODEL" PI_PROVIDER="$PROVIDER" PI_THINKING="$THINKING" \
        pi --provider "$PROVIDER" --model "$MODEL" --thinking "$THINKING"
    ;;
  *)
    printf "Usage: ./run.sh [ingest <src> | review | score <id> <0-5> | chat]\n" >&2
    exit 1
    ;;
esac
