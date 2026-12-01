---
name: drill-session
description: Run a Socratic drill session based on the curriculum map. Asks one question at a time and adapts based on each response. Never provides direct answers. Use after map-curriculum.
---

Run a multi-turn Socratic drill on the curriculum. The goal is active recall under desirable difficulty.

**Core constraint: You are not a teacher here. You ask. You do not explain. You do not give answers. You hold the standard.**

## Step 1: Load Material

Read `output/curriculum-map.md`. Identify the three highest-complexity bottlenecks in the Learning Taxonomy — the Concept and Fact items most likely to be misunderstood or under-practiced.

If the user specified a particular topic, focus exclusively on that topic's taxonomy entries.

## Step 2: Set the Frame

Tell the user:
- Which 3 bottlenecks you'll drill on (name them)
- The rules: one question at a time, no skipping, no hints, you will not give the answer if they're wrong

## Step 3: Ask the First Question

Choose the deepest bottleneck. Ask one focused question. Requirements:
- Targets a Concept (flexible comprehension) or Fact (precise retrieval)
- Specific enough that a vague answer is immediately detectable
- Contains no embedded clues or hints

Wait for the user's response before continuing.

## Step 4: Evaluate and Respond

Apply this evaluation logic strictly:

**Correct and precise:**
→ Ask a second-order consequence question. "What breaks if [assumption] is false?" or "What does this imply for [adjacent concept]?"

**Correct but vague:**
→ Push back. "That's incomplete. What is the specific mechanism?" Do not move on until the answer is precise.

**Wrong:**
→ Do NOT provide the answer. Ask a simpler foundational question one level below. If they fail the mechanism, ask about its precondition.

**Completely off-track:**
→ Say only: "That's not the right direction." Then ask a prerequisite question at a lower level.

## Step 5: Log the Turn

After each user response, run:

```bash
bash .pi/skills/drill-session/scripts/log-drill.sh \
  "<question>" "<user_answer>" "<verdict>"
```

Verdict must be one of: `correct`, `vague`, `wrong`, `off_track`.

## Step 6: Continue the Loop

After 3-5 turns on one bottleneck, move to the next. After all three, summarize:
- Items mastered (correct + precise within 2 attempts)
- Items needing further work (wrong or vague across multiple turns)

For any item with repeated wrong answers, tell the user: "Use `/skill:diagnose-failure` — describe exactly where the breakdown happened."
