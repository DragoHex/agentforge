#!/usr/bin/env bash
# tax-agent-toolkit installer.
#
#   ./install.sh              fetch the pinned tax engine + refresh SBI FX rates
#   ./install.sh --schema     also download the official ITR-2 JSON schema
#   ./install.sh --check      verify an existing install without changing anything
#
# The tax engine is fetched at a PINNED COMMIT and checksummed. After the first
# run everything works offline; if upstream is renamed or deleted, existing
# installs keep working. A checksum mismatch is a hard failure, not a warning:
# compute_tax.py injects rates into specific module constants, so a changed
# engine could silently compute with the wrong ones.

set -euo pipefail
cd "$(dirname "$0")"
LOCK=config/dependencies.lock
CHECK_ONLY=0; WANT_SCHEMA=0
for a in "$@"; do
  case "$a" in
    --check) CHECK_ONLY=1 ;;
    --schema) WANT_SCHEMA=1 ;;
    -h|--help) sed -n '2,14p' "$0"; exit 0 ;;
    *) echo "unknown option: $a" >&2; exit 2 ;;
  esac
done

py() { command -v python3 >/dev/null || { echo "python3 is required" >&2; exit 1; }; }
py
jq_get() { python3 -c "import json,sys;d=json.load(open('$LOCK'));print(d$1)"; }
sha() { python3 -c "import hashlib,sys;print(hashlib.sha256(open(sys.argv[1],'rb').read()).hexdigest())" "$1"; }

echo "tax-agent-toolkit installer"
echo "python: $(python3 --version 2>&1)"
PYV=$(python3 -c 'import sys;print(1 if sys.version_info>=(3,9) else 0)')
[ "$PYV" = "1" ] || { echo "ERROR: Python 3.9+ required" >&2; exit 1; }

# ---------------------------------------------------------------- tax engine
ENGINE_URL=$(jq_get "['itr_wala']['raw_url']")
ENGINE_SHA=$(jq_get "['itr_wala']['sha256']")
ENGINE_DST=$(jq_get "['itr_wala']['cache_path']")
COMMIT=$(jq_get "['itr_wala']['commit']")
mkdir -p "$(dirname "$ENGINE_DST")"

if [ -f "$ENGINE_DST" ] && [ "$(sha "$ENGINE_DST")" = "$ENGINE_SHA" ]; then
  echo "  [ok]   tax engine already cached at pinned commit ${COMMIT:0:12}"
elif [ "$CHECK_ONLY" = "1" ]; then
  echo "  [FAIL] tax engine missing or checksum mismatch" >&2; exit 1
else
  echo "  ...    fetching tax engine @ ${COMMIT:0:12}"
  curl -fsSL "$ENGINE_URL" -o "$ENGINE_DST.tmp" || {
    echo "  [FAIL] download failed. The engine is a soft dependency fetched at a" >&2
    echo "         pinned commit; if upstream is gone, place tax_engine.py at" >&2
    echo "         $ENGINE_DST manually." >&2; exit 1; }
  GOT=$(sha "$ENGINE_DST.tmp")
  if [ "$GOT" != "$ENGINE_SHA" ]; then
    rm -f "$ENGINE_DST.tmp"
    echo "  [FAIL] checksum mismatch (expected $ENGINE_SHA, got $GOT)." >&2
    echo "         Refusing to install: rate injection targets specific module" >&2
    echo "         constants and a changed engine may have moved them." >&2; exit 1
  fi
  mv "$ENGINE_DST.tmp" "$ENGINE_DST"
  echo "  [ok]   tax engine installed and checksum verified"
fi

cat > scripts/.cache/THIRD-PARTY-LICENSES.md <<EOF
# Third-party components

Fetched at install time; not redistributed with this toolkit.

## itr-wala (MIT)
$(jq_get "['itr_wala']['repo']") @ $COMMIT
File: $(jq_get "['itr_wala']['path']")

Used as the domestic tax engine (slab tax, 87A and surcharge marginal relief,
234A/B/C, 234F, s.89, ITR form selection). Rate constants are overwritten at
runtime from config/rates-AY<ay>.json, so slab values are never taken from the
vendored code. It does not cover foreign tax credit, Schedule FSI/TR/FA or
foreign-share capital gains - those are implemented in this toolkit.

## sbi-fx-ratekeeper (MIT)
$(jq_get "['sbi_fx_ratekeeper']['repo']")
File: $(jq_get "['sbi_fx_ratekeeper']['path']")

Historical SBI TT buying rates. Each row carries the archived source-PDF URL,
which supplies per-figure provenance for Rule 115 conversions.
EOF
echo "  [ok]   wrote scripts/.cache/THIRD-PARTY-LICENSES.md"

# ---------------------------------------------------------------- FX rates
FX_DST=$(jq_get "['sbi_fx_ratekeeper']['cache_path']")
if [ "$CHECK_ONLY" = "1" ]; then
  [ -f "$FX_DST" ] && echo "  [ok]   SBI FX rates present" || { echo "  [FAIL] FX rates missing" >&2; exit 1; }
else
  echo "  ...    refreshing SBI TT buying rates"
  if python3 scripts/fx_lookup.py --refresh >/dev/null 2>&1; then
    COVER=$(python3 -c "
import csv
rows=[r['DATE'][:10] for r in csv.DictReader(open('$FX_DST')) if len(r['DATE'].strip())>=10]
print(min(rows),'to',max(rows))")
    echo "  [ok]   SBI FX rates: $COVER"
  else
    [ -f "$FX_DST" ] && echo "  [warn] refresh failed; using the bundled snapshot" \
                     || { echo "  [FAIL] no FX data and refresh failed" >&2; exit 1; }
  fi
fi

# ---------------------------------------------------------------- optional deps
if python3 -c "import pdfplumber" 2>/dev/null; then
  echo "  [ok]   pdfplumber available"
elif [ "$(uname)" = "Darwin" ]; then
  echo "  [warn] pdfplumber not installed - falling back to macOS PDFKit."
  echo "         Works here; install for portability:  pip install pdfplumber"
else
  echo "  [warn] pdfplumber not installed and no PDFKit fallback on this platform."
  echo "         PDF parsing will fail:  pip install pdfplumber"
fi
python3 -c "import jsonschema" 2>/dev/null \
  && echo "  [ok]   jsonschema available (ITR JSON validation enabled)" \
  || echo "  [warn] jsonschema not installed - ITR JSON emits but is not validated:  pip install jsonschema"

# ---------------------------------------------------------------- ITR-2 schema
if [ "$WANT_SCHEMA" = "1" ]; then
  AY=$(jq_get "['itr2_schema']['assessment_year']")
  echo "  ...    ITR-2 schema for AY $AY"
  echo "  [note] The portal serves the schema inside a zip behind a session, so it"
  echo "         cannot be fetched non-interactively. Download it from:"
  echo "           $(jq_get "['itr2_schema']['source']")"
  echo "         and save the ITR-2 schema JSON to schema/itr2/ITR2_AY${AY}.json"
  mkdir -p schema/itr2
fi

# ---------------------------------------------------------------- verify
echo
echo "verifying rate configuration..."
python3 scripts/verify_rates.py --ay 2026-27 >/dev/null 2>&1 \
  && echo "  [ok]   AY 2026-27 rates and obligations verified, consistent with the engine" \
  || { echo "  [FAIL] run: python3 scripts/verify_rates.py --ay 2026-27" >&2; exit 1; }

cat <<'EOF'

Done.

Optional, for interactive pause points under pi-agent:
    pi install npm:@juicesharp/rpiv-ask-user-question

Quick start:
    python3 scripts/inventory.py --dir ~/tax-docs --ay 2026-27 --taxpack pack.json
    python3 scripts/parse_doc.py --taxpack pack.json --auto --dir ~/tax-docs
    ... see README.md for the full chain

Note: AY 2027-28 ships as unverified stubs and every script will refuse it until
both config/rates-AY2027-28.json and config/obligations-AY2027-28.json have been
checked against primary sources and set verified=true. Compliance thresholds move
as readily as rates - the Schedule AL trigger went from Rs 50 lakh to Rs 1 crore.
EOF
