---
name: ingest-source
description: Extract text from PDF files, webpages, and text documents. Use this first when the user provides source material — a URL, a PDF path, or a markdown file.
---

Extract raw content from the source and save to disk. Do not load the full extracted text into context.

**CRITICAL: PDF files are binary. NEVER use the `read` tool on a `.pdf` file. ALWAYS run the bash extraction script below.**

## Step 1: Resolve Source

Check what the user provided:
- **URL** (starts with `http`): use `extract_webpage.py`
- **PDF file path**: use `extract_pdf.py`
- **Text or Markdown file**: copy or rename to `output/extracted-source.md`

## Step 2: Run Extraction

**Webpage:**
```bash
source venv/bin/activate 2>/dev/null || true
python3 .pi/skills/ingest-source/extract_webpage.py "<url>" --output output/extracted-source.md
```

**PDF:**
```bash
source venv/bin/activate 2>/dev/null || true
python3 .pi/skills/ingest-source/extract_pdf.py "<path>" --output output/extracted-source.md
```

## Step 3: Verify

Confirm the script printed a success message and `output/extracted-source.md` exists. Read only the `## Metadata` block (first ~15 lines) to verify source type and page/word count. Do not read the full file into context.

## Step 4: Generate Topic Summary

Read `output/extracted-source.md` in chunks of ~100 lines. Write a 5-bullet topic overview to `output/source-summary.md`:

1. What this source is about (one sentence)
2. The primary question or problem it addresses
3. Key concepts or mechanisms covered (name them)
4. Target audience and domain context
5. How this fits the user's stated learning goal (if known; otherwise note "goal not yet stated")

## Step 5: Chain

Tell the user extraction is complete, then prompt:
"Use `/skill:map-curriculum` to build your curriculum map. I'll ask for your specific learning goal before generating it."
