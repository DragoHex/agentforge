---
name: generate-teaching-article
description: Create a detailed educational deep-dive from source content. Includes explanations, mermaid diagrams, data visualizations, benchmark tables, glossary, and practice exercises for classroom or self-study use.
---

Create a teaching article and save to `output/teaching-article.md`.

## Step 1: Resolve Input

**NEVER read a `.pdf` file directly — PDF files are binary. Use `output/extracted-source.md` (already extracted text).**

Check in order. Use the first that exists:
1. `output/extracted-source.md` — read it section by section using the read tool (read in chunks of ~100 lines at a time to avoid context overflow)
2. A `.md` or `.txt` file the user specified directly
3. No text source found: use `/skill:ingest-content` first to extract to `output/extracted-source.md`

## Step 2: Write the Article

Save to `output/teaching-article.md`. Adhere to every writing constraint in the system prompt.

**Hard rules — enforce throughout every sentence:**
- No semicolons. No em-dashes (—). Periods and commas only.
- Vary sentence length drastically: short punchy sentences mixed with longer ones.
- Active voice. No intro filler. End each section abruptly when the point is made.

### Required Structure

```
# [Topic]: A Complete Teaching Guide

## Learning Objectives
2-4 specific, measurable objectives.

## Prerequisites
What the reader must know first.

## Core Concept
Define it from first principles. State why it matters with one concrete real-world consequence.

## Algorithm / Mechanism Walkthrough
Step-by-step breakdown of every named component in the source. No component omitted.
Include a mermaid flowchart of the full process.

## Technical Deep Dive  (3-5 subsections)
Layer complexity progressively. Each subsection: explain the idea, show a concrete example,
note edge cases or failure modes. Cover every technique mentioned in the source.

## Benchmark Results
Reproduce every quantitative result from the source as a markdown table.
Format: | Method | Metric | Value | Notes |
Do not paraphrase numbers. Copy exact figures.

## Practical Example
One worked example from start to finish, tracing through the full mechanism.

## Visual Walkthrough
Embed all diagrams here. Reference Python-generated charts by their saved path.
Visual paths must be relative to output/: e.g. teaching-visuals/chart.png

## Ablations & Analysis
Cover every ablation or sensitivity study in the source. What breaks when each component is removed?

## Glossary
One-line definition for every technical term introduced. Alphabetical order.

## Key Takeaways
5-7 bullet points. Each one a complete, precise sentence.

## Practice Exercises
3-5 exercises ranging from recall to application to design.
```

## Step 3: Generate Visuals

Use `/skill:create-visualization` for:
- 1 mermaid architecture or process diagram (embed in Algorithm section)
- 1 mermaid flowchart or sequence diagram (embed in Deep Dive)
- 1 Python chart (Plotly/Seaborn) for any numeric benchmark data → save to `output/teaching-visuals/`
- AI image placeholder for any complex conceptual illustration: `<!-- AI-IMAGE: [detailed prompt] -->`

**Image rule:** Mermaid diagrams must be embedded as fenced ` ```mermaid ``` ` code blocks — never as `.mermaid` file references. Only reference a `![...](path.png)` if you actually ran a script in this session that created that file. If you cannot run a script, use `<!-- AI-IMAGE: [prompt] -->` instead.

## Step 4: Validate Diagrams and Image References

Run this after generating visuals:

```bash
source venv/bin/activate && python3 .pi/skills/validate-diagrams/validate_diagrams.py output/teaching-article.md
```

The validator now checks three things:
- Mermaid syntax rules (unquoted parens, reserved node IDs, non-ASCII chars)
- Live mermaid.ink render test — actually renders each mermaid block to confirm validity
- All local `![...](path)` references point to files that exist on disk

If `broken-img-refs` is non-zero or mermaid issues are reported:
- For broken PNG refs: either run the chart script to produce the file, or replace with `<!-- AI-IMAGE: [prompt] -->`
- For invalid mermaid: fix the syntax following `/skill:create-visualization` rules, then re-validate
- Re-run validation until `[OK]` with `0 broken-img-refs`

**Never reference a local image path that does not exist on disk.**

## Step 5: Chain

If the user asked for all 3 formats, use `/skill:generate-substack-article` next.
