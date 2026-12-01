---
name: track-retention
description: Generate a spaced-repetition flashcard deck from the curriculum map. Creates SM-2-compatible JSON cards for all Facts and Procedures in the taxonomy. Use after map-curriculum. Manage reviews with ./run.sh review and ./run.sh score.
---

Generate a flashcard deck for long-term retention using spaced repetition.

## Step 1: Load Taxonomy

Read `output/curriculum-map.md`. Extract every row from the **Learning Taxonomy** table where Category is **Fact** or **Procedure**.

Concepts are excluded from the deck — they belong in Feynman sessions (`/skill:evaluate-explanation`), not rote recall.

## Step 2: Generate Flashcard Content

For each Fact or Procedure, write one flashcard:

**Front (question):** A precise retrieval prompt that forces active recall. Not "What is X?" — instead: "What does X do when Y happens?" or "State the steps to execute X in the context of Z."

**Back (answer):** The precise, minimal answer. No padding. No restating the question.

## Step 3: Build the Deck File

Today's date in YYYY-MM-DD format should be used as the `due_date` for all new cards. Assign IDs sequentially: `card-001`, `card-002`, etc.

Save to `output/deck.json` as a JSON array:

```json
[
  {
    "id": "card-001",
    "category": "Fact",
    "topic": "<item name from taxonomy>",
    "front": "<retrieval question>",
    "back": "<precise answer>",
    "interval": 1,
    "repetitions": 0,
    "ease_factor": 2.5,
    "due_date": "<YYYY-MM-DD>",
    "last_reviewed": null
  }
]
```

SM-2 initial values: `interval=1`, `repetitions=0`, `ease_factor=2.5`.

If `output/deck.json` already exists with cards from a previous session, append new cards rather than overwriting. Preserve existing scheduling data.

## Step 4: Confirm

Report to the user:
- Total cards created (Facts vs Procedures breakdown)
- "Use `./run.sh review` to see cards due today."
- "Use `./run.sh score <card_id> <0-5>` after reviewing each card."
- Quality scale: 5=perfect recall, 4=correct after hesitation, 3=correct with difficulty, 2=wrong but recalled when shown, 1=wrong and hard to recall even after seeing answer, 0=complete blackout.
