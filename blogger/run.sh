#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

# Local model (ollama)
# MODEL="${PI_MODEL:-blogger-gemma4-12}"
# MODEL="${PI_MODEL:-blogger-gemma4}"
# PROVIDER="${PI_PROVIDER:-ollama}"
# THINKING="${PI_THINKING:-medium}"

# Remote model — uncomment these two lines (and comment the local block above) to use Gemini:
MODEL="${PI_MODEL:-gemini-3.1-flash-lite-preview}"
PROVIDER="${PI_PROVIDER:-google}"
THINKING="${PI_THINKING:-off}"
OUT="${BLOG_OUT:-output}"

# ollama is built-in; disable extensions to skip MCP startup delay.
# Other providers (nvidia-nim, etc.) may be extension-registered — keep extensions on.
[[ "$PROVIDER" == "ollama" ]] && NO_EXT="--no-extensions" || NO_EXT=""

# ── Terminal helpers ──────────────────────────────────────────────────────────
log_step() { printf "\n\033[1;36m==> %s\033[0m\n" "$*" >&2; }
log_done() { printf "\033[1;32m✓\033[0m  %s\n" "$*" >&2; }
log_info() { printf "\033[2m    %s\033[0m\n" "$*" >&2; }

_SPIN_PID=""
start_spinner() {
    local msg="$1" i=0
    local -a f=('⠋' '⠙' '⠹' '⠸' '⠼' '⠴' '⠦' '⠧' '⠇' '⠏')
    ( while true; do
          printf "\r   \033[36m%s\033[0m  %s" "${f[$((i % 10))]}" "$msg" >&2
          i=$((i+1)); sleep 0.08
      done ) &
    _SPIN_PID=$!
}
stop_spinner() {
    [[ -z "${_SPIN_PID:-}" ]] && return
    kill "$_SPIN_PID" 2>/dev/null; wait "$_SPIN_PID" 2>/dev/null || true
    printf "\r\033[K" >&2; _SPIN_PID=""
}

# Kill the spinner and exit cleanly on Ctrl+C or termination.
# Background subshells are in a separate process group and do not receive
# SIGINT from the terminal, so without this trap they keep running orphaned.
_cleanup() { stop_spinner; exit 130; }
trap '_cleanup' INT TERM

# ── Core helpers ──────────────────────────────────────────────────────────────

# Run pi in RPC mode. /skill:name commands are expanded by Pi before reaching the LLM.
# Streams text deltas to stdout. If the model doesn't call write, saves captured output.
run_pi() {
    local message="$1" output_file="$2"
    PI_MODEL="$MODEL" PI_PROVIDER="$PROVIDER" PI_THINKING="$THINKING" \
    PI_OUT="$output_file" PI_NO_EXT="$NO_EXT" python3 - "$message" <<'PYEOF'
import subprocess, json, sys, os, re, threading, time

message     = sys.argv[1]
output_file = os.environ["PI_OUT"]
no_ext      = os.environ.get("PI_NO_EXT", "").split()  # empty list or ["--no-extensions"]

# Snapshot mtime so we can tell whether the agent actually wrote the file
# during this run, vs. a pre-existing file from a previous run.
pre_run_mtime = os.path.getmtime(output_file) if os.path.exists(output_file) else 0.0

proc = subprocess.Popen(
    ["pi", "--mode", "rpc",
     "--provider", os.environ["PI_PROVIDER"],
     "--model",    os.environ["PI_MODEL"],
     "--thinking", os.environ["PI_THINKING"],
     "--no-session"] + no_ext,
    stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True
)

proc.stdin.write(json.dumps({"type": "prompt", "message": message}) + "\n")
proc.stdin.flush()

# Spinner runs until the first text delta arrives from the model.
_spinning = True
def _spin():
    frames = ['⠋','⠙','⠹','⠸','⠼','⠴','⠦','⠧','⠇','⠏']
    i = 0
    while _spinning:
        print(f"\r   \033[36m{frames[i % 10]}\033[0m  Model thinking...",
              end='', file=sys.stderr, flush=True)
        i += 1
        time.sleep(0.08)
    print('\r\033[K', end='', file=sys.stderr, flush=True)

threading.Thread(target=_spin, daemon=True).start()

accumulated = []
for line in proc.stdout:
    line = line.strip()
    if not line:
        continue
    try:
        event = json.loads(line)
    except json.JSONDecodeError:
        continue
    if event.get("type") == "message_update":
        delta = event.get("assistantMessageEvent", {})
        if delta.get("type") == "text_delta":
            if _spinning:
                _spinning = False
                time.sleep(0.1)  # let spinner thread clear its line
            text = delta["delta"]
            accumulated.append(text)
            print(text, end="", flush=True)
    if event.get("type") == "agent_end":
        _spinning = False
        break

print()
proc.stdin.close()
proc.terminate()
try:
    proc.wait(timeout=5)
except Exception:
    proc.kill()
    proc.wait()

# If the model used its write tool the file will have been created/updated
# during this run (mtime > pre_run_mtime). A pre-existing file from a
# previous run has the same mtime, so we skip it and fall through to the
# streamed-text fallback below.
# Also skip files that were touched but left empty — fall through so the
# text-stream content can be used instead.
if os.path.exists(output_file) and os.path.getmtime(output_file) > pre_run_mtime:
    written = open(output_file).read()
    if written.strip():
        lines = written.count('\n') + 1
        print(f"\nSaved: {output_file} ({lines} lines)", file=sys.stderr)
        sys.exit(0)
    print(f"\n  Write-tool file is empty — falling back to streamed text.", file=sys.stderr)

# Otherwise extract markdown from streamed text (from first # heading).
full_text = "".join(accumulated)

if not full_text.strip():
    print(f"\nERROR: Model returned empty output for {output_file}.", file=sys.stderr)
    print("       The model may have failed silently. Check that it is installed and", file=sys.stderr)
    print("       responding correctly (run: ollama list).", file=sys.stderr)
    sys.exit(1)

match = re.search(r'^# ', full_text, re.MULTILINE)
if not match:
    preview = full_text[:400].replace('\n', ' ↵ ')
    print(f"\nERROR: No markdown heading found in model output for {output_file}.", file=sys.stderr)
    print(f"       Model output ({len(full_text)} chars): {preview!r}", file=sys.stderr)
    sys.exit(1)

content = full_text[match.start():]
os.makedirs(os.path.dirname(output_file) or ".", exist_ok=True)
with open(output_file, "w") as f:
    f.write(content)
lines = content.count("\n") + 1
print(f"\nSaved from stdout: {output_file} ({lines} lines)", file=sys.stderr)
sys.exit(0)
PYEOF
}

ensure_model_warm() {
    [[ "$PROVIDER" != "ollama" ]] && return 0

    # Verify the model is installed before trying to load it.
    if ! ollama list 2>/dev/null | awk 'NR>1 {print $1}' | grep -q "^${MODEL}"; then
        printf "\n\033[1;31m✗  Model '%s' is not installed in ollama.\033[0m\n" "$MODEL" >&2
        printf "   Installed models:\n" >&2
        ollama list 2>/dev/null | awk 'NR>1 {printf "     %s\n", $1}' >&2 || true
        printf "\n   Fix: ollama pull %s\n\n" "$MODEL" >&2
        exit 1
    fi

    if ollama ps 2>/dev/null | awk 'NR>1 {print $1}' | grep -q "^${MODEL}"; then
        log_info "${MODEL}: already in memory."
    else
        start_spinner "${MODEL}: loading into memory..."
        curl -sf http://localhost:11434/api/generate \
            -d "{\"model\":\"${MODEL}\",\"prompt\":\"\",\"keep_alive\":\"30m\"}" \
            > /dev/null
        stop_spinner
        log_done "${MODEL} loaded."
    fi
}

activate_venv() { source venv/bin/activate; }

render_visuals() {
    activate_venv
    log_info "Rendering visuals for $(basename "$1")..."
    python3 .pi/skills/publish-draft/preprocess.py --input "$1" --render-only
    log_info "Validating diagrams and image references..."
    python3 .pi/skills/validate-diagrams/validate_diagrams.py "$1" 2>&1 | \
        grep -v "^$" | while IFS= read -r line; do log_info "$line"; done
    log_done "Visuals done."
}

ingest_source() {
    activate_venv
    local src="${1:?Usage: ingest_source <file.pdf|url>}"
    mkdir -p "${OUT}"
    log_step "Ingesting: $src"
    if [[ "$src" == http* ]]; then
        python3 .pi/skills/ingest-content/extract_webpage.py "$src" --output "${OUT}/extracted-source.md"
    else
        python3 .pi/skills/ingest-content/extract_pdf.py "$src" --output "${OUT}/extracted-source.md"
    fi
    log_done "Ingestion complete → ${OUT}/extracted-source.md"
}

# ── Review helpers ────────────────────────────────────────────────────────────

# Run the review skill on an article file.
# Returns 0 (PASS) or 1 (NEEDS_REVISION or agent failure).
# Calls ensure_model_warm itself so it stays self-sufficient whether invoked
# standalone or from inside article_pipeline. ensure_model_warm is a no-op
# when the model is already in memory, so repeated calls are cheap.
run_review() {
    local article_file="$1"
    local article_type="$2"
    local review_file="${OUT}/review-${article_type}.md"

    ensure_model_warm
    log_step "Reviewing ${article_type} article..."
    if ! run_pi "/skill:review-article Review the article at ${article_file}. Article type: ${article_type}. Save the review to ${review_file}." \
                "$review_file"; then
        log_info "Review agent failed. Treating as NEEDS_REVISION."
        return 1
    fi
    log_done "Review report → ${review_file}"

    if grep -q "REVIEW_VERDICT: PASS" "$review_file" 2>/dev/null; then
        log_done "Review PASSED — no critical/high/medium issues."
        return 0
    else
        log_info "Review returned NEEDS_REVISION. See ${review_file} for details."
        return 1
    fi
}

# Generate an article then run up to 3 review+revise cycles.
# Usage: article_pipeline <type> <output_file> <initial_prompt> <revision_skill> <revision_source>
article_pipeline() {
    local article_type="$1"
    local article_file="$2"
    local initial_prompt="$3"
    local revision_skill="$4"    # skill name to invoke for revision (re-enters generate mode)
    local revision_source="$5"   # source file the skill should read for revision
    local review_file="${OUT}/review-${article_type}.md"

    # ── Staleness check ───────────────────────────────────────────────────────
    if [[ "${FORCE:-0}" != "1" && -f "$article_file" && -s "$article_file" ]]; then
        log_info "${article_file} exists — skipping generation. Set FORCE=1 to regenerate."
        return 0
    fi

    # ── Initial generation with up to 3 attempts ──────────────────────────────
    local gen_ok=false gen_attempt=0
    while [[ $gen_attempt -lt 3 ]]; do
        gen_attempt=$((gen_attempt + 1))
        log_step "Generating ${article_type} article (attempt ${gen_attempt}/3)..."
        if run_pi "$initial_prompt" "$article_file"; then
            gen_ok=true
            break
        fi
        log_info "Generation attempt ${gen_attempt}/3 failed."
        [[ $gen_attempt -lt 3 ]] && log_info "Retrying in 3 s..." && sleep 3
    done

    if ! $gen_ok; then
        log_info "All generation attempts failed. Aborting ${article_type} pipeline."
        return 1
    fi

    render_visuals "$article_file"
    log_done "${article_type} → ${article_file}"

    # ── Review + revise loop (max 3 review passes) ────────────────────────────
    local iter=0
    while [[ $iter -lt 3 ]]; do
        iter=$((iter + 1))

        if run_review "$article_file" "$article_type"; then
            break
        fi

        if [[ $iter -ge 3 ]]; then
            log_info "Max review iterations (3) reached. Proceeding with current version."
            break
        fi

        log_step "Revising ${article_type} article (revision ${iter}/3)..."
        if run_pi "/skill:${revision_skill} Source is at ${revision_source}. A previous attempt at ${article_file} was reviewed and has issues listed at ${review_file}. Read the source AND the review. Generate a new, improved article that fully addresses every Critical, High, and Medium issue from the review. Save to ${article_file}." \
                  "$article_file"; then
            render_visuals "$article_file"
            log_done "Revision ${iter} complete → ${article_file}"
        else
            log_info "Revision ${iter} failed. Keeping current version."
        fi
    done
}

# ── Commands ──────────────────────────────────────────────────────────────────
case "${1:-}" in
  ingest)   # ./run.sh ingest <file.pdf|url>
    ingest_source "${2:?Usage: ./run.sh ingest <file.pdf|url>}"
    ;;
  teaching) # ./run.sh teaching [file.pdf|url]
    [[ -n "${2:-}" ]] && ingest_source "$2"
    ensure_model_warm
    article_pipeline "teaching" "${OUT}/teaching-article.md" \
        "/skill:generate-teaching-article Source is at ${OUT}/extracted-source.md. Read it and generate the article now. Save to ${OUT}/teaching-article.md." \
        "generate-teaching-article" "${OUT}/extracted-source.md"
    ;;
  substack) # ./run.sh substack [file.pdf|url]
    [[ -n "${2:-}" ]] && ingest_source "$2"
    ensure_model_warm
    article_pipeline "substack" "${OUT}/substack-article.md" \
        "/skill:generate-substack-article Input is at ${OUT}/teaching-article.md. Read it and generate the article now. Save to ${OUT}/substack-article.md." \
        "generate-substack-article" "${OUT}/teaching-article.md"
    ;;
  linkedin) # ./run.sh linkedin [file.pdf|url]
    [[ -n "${2:-}" ]] && ingest_source "$2"
    THINKING="${PI_THINKING:-off}"
    ensure_model_warm
    article_pipeline "linkedin" "${OUT}/linkedin-post.md" \
        "/skill:generate-linkedin-post Input is at ${OUT}/substack-article.md. Read it and generate the post now. Save to ${OUT}/linkedin-post.md." \
        "generate-linkedin-post" "${OUT}/substack-article.md"
    ;;
  review)   # ./run.sh review <teaching|substack|linkedin>
    ensure_model_warm
    case "${2:-}" in
      teaching)
        run_review "${OUT}/teaching-article.md" "teaching"
        ;;
      substack)
        run_review "${OUT}/substack-article.md" "substack"
        ;;
      linkedin)
        run_review "${OUT}/linkedin-post.md" "linkedin"
        ;;
      *)
        printf "\nUsage: ./run.sh review <teaching|substack|linkedin>\n" >&2
        exit 1
        ;;
    esac
    ;;
  render)   # ./run.sh render <markdown-file>
    render_visuals "${2:?Usage: ./run.sh render <markdown-file>}"
    ;;
  all)      # ./run.sh all <file.pdf|url>
    ingest_source "${2:?Usage: ./run.sh all <file.pdf|url>}"
    ensure_model_warm
    article_pipeline "teaching" "${OUT}/teaching-article.md" \
        "/skill:generate-teaching-article Source is at ${OUT}/extracted-source.md. Read it and generate the article now. Save to ${OUT}/teaching-article.md." \
        "generate-teaching-article" "${OUT}/extracted-source.md"
    article_pipeline "substack" "${OUT}/substack-article.md" \
        "/skill:generate-substack-article Input is at ${OUT}/teaching-article.md. Read it and generate the article now. Save to ${OUT}/substack-article.md." \
        "generate-substack-article" "${OUT}/teaching-article.md"
    THINKING="${PI_THINKING:-off}"
    article_pipeline "linkedin" "${OUT}/linkedin-post.md" \
        "/skill:generate-linkedin-post Input is at ${OUT}/substack-article.md. Read it and generate the post now. Save to ${OUT}/linkedin-post.md." \
        "generate-linkedin-post" "${OUT}/substack-article.md"
    ;;
  draft)    # ./run.sh draft [markdown-file]
    activate_venv
    log_step "Preparing Substack draft..."
    python3 -u .pi/skills/publish-draft/preprocess.py \
      --input "${2:-${OUT}/substack-article.md}" \
      --output "${OUT}/draft-preprocessed.json"
    python3 -u .pi/skills/publish-draft/publish_substack.py \
      --preprocessed "${OUT}/draft-preprocessed.json"
    log_done "Draft created."
    ;;
  draft-linkedin)  # ./run.sh draft-linkedin [markdown-file]
    activate_venv
    log_step "Preparing LinkedIn draft..."
    python3 -u .pi/skills/publish-linkedin-draft/publish_linkedin.py \
      --input "${2:-${OUT}/linkedin-post.md}"
    log_done "Draft ready — follow the instructions above."
    ;;
esac
