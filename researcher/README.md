# Researcher

An ultralearning Pi agent for accelerated skill acquisition. Based on the 9-mechanism framework in `../research/ultralearning.md`.

## Setup

```bash
cd researcher
python3 -m venv venv
source venv/bin/activate
pip install requests readability-lxml newspaper3k pymupdf pdfplumber pypdf
```

## Usage

### Launch the chat interface
```bash
./run.sh
```

Once in chat, use Pi skills to drive the session:

| Type in chat | What happens |
|--------------|--------------|
| `/skill:ingest-source <url>` | Extract webpage/PDF to `output/extracted-source.md` |
| `/skill:map-curriculum` | Build curriculum map (Concepts/Facts/Procedures) |
| `/skill:drill-session` | Start Socratic Q&A drill |
| `/skill:evaluate-explanation <concept>` | Feynman-technique self-test |
| `/skill:diagnose-failure <description>` | Categorize failure + get 15-min drill protocol |
| `/skill:track-retention` | Generate spaced-repetition flashcard deck |

### Pre-process a source before chatting
```bash
./run.sh ingest <url>          # Extract a webpage
./run.sh ingest <file.pdf>     # Extract a PDF
```

### Spaced repetition (run outside chat)
```bash
./run.sh review                # List flashcards due today
./run.sh score <card_id> <0-5> # Record recall quality after reviewing a card
```

Quality scale for `score`: 5=perfect, 4=correct after hesitation, 3=correct with difficulty, 2=wrong but recalled when shown, 1=wrong and hard even after, 0=complete blackout.

## Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `PI_MODEL` | `blogger-gemma4` | Ollama model name |
| `PI_PROVIDER` | `ollama` | Provider: `ollama` or `google` |
| `PI_THINKING` | `medium` | Reasoning depth: `off`, `low`, `medium`, `high`, `xhigh` |

Override for remote model:
```bash
PI_MODEL=claude-sonnet-4-6 PI_PROVIDER=anthropic ./run.sh
```

## Output Files

All files land in `output/`:

| File | Created by | Contents |
|------|------------|----------|
| `extracted-source.md` | `ingest-source` | Raw extracted text |
| `source-summary.md` | `ingest-source` | 5-bullet topic overview |
| `session.json` | `map-curriculum` | Study session metadata |
| `curriculum-map.md` | `map-curriculum` | Full curriculum with taxonomy |
| `drill-log.json` | `drill-session` | Running log of Q&A turns |
| `failure-log.json` | `diagnose-failure` | Log of failures and drill protocols |
| `deck.json` | `track-retention` | SM-2 flashcard deck |
