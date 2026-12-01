---
name: map-curriculum
description: Build a metalearning curriculum map from ingested source material. Applies the Emphasize/Exclude strategy and taxonomizes the domain into Concepts, Facts, and Procedures. Use after ingest-source.
---

Build a curriculum map from `output/extracted-source.md` and the user's stated learning goal.

## Step 1: Gather Context

Ask the user (if not already provided):
1. **What is your specific, measurable goal?** (Not "learn Python" — "build a REST API in Python for production use within 4 weeks")
2. **Total hours available for this project?** (Used to compute the 10% metalearning allocation)

Do not proceed until both answers are given.

## Step 2: Initialize Session

```bash
bash .pi/skills/map-curriculum/scripts/init-session.sh \
  "<topic>" "<goal>" "<total_hours>"
```

Confirm `output/session.json` was written.

## Step 3: Read Source

Read `output/extracted-source.md` in sections (~100 lines at a time). Identify:
- All major topics, concepts, and techniques covered
- Any quantitative benchmarks or facts
- Step-by-step processes or procedures

## Step 4: Apply Emphasize/Exclude

Evaluate each topic strictly against the user's specific goal. Topics that do not yield direct return on investment for that goal go in Exclude.

**Constraint: The Exclude column must never be empty. If everything seems relevant, you are not pruning aggressively enough.**

## Step 5: Build the Learning Taxonomy

Classify every Emphasized topic into exactly one category:

| Category | Definition | Acquisition Protocol |
|----------|------------|----------------------|
| Concept | Underlying principles requiring deep comprehension | Feynman Technique, analogies, first-principles reconstruction |
| Fact | Discrete data points requiring automated retrieval | Spaced repetition, active recall, flashcards |
| Procedure | Cognitive or motor actions requiring automated execution | Direct practice, time-slicing drills |

## Step 6: Write the Directness Protocol

Describe one concrete simulation of the real-world deployment context. This must be specific — tools, environment, constraints, feedback mechanism. Not theoretical.

## Step 7: Save Output

Write `output/curriculum-map.md`:

```markdown
# Curriculum Map: <Topic>

## Session Config
- Goal: <user's stated goal>
- Total hours: <N>
- Research phase (10%): <N × 0.1> hours

## Emphasize / Exclude

| Topic | Decision | Reason |
|-------|----------|--------|
| ...   | Emphasize | Directly required for goal |
| ...   | Exclude | Interesting but off-goal |

## Learning Taxonomy

| Item | Category | Acquisition Protocol |
|------|----------|----------------------|
| ...  | Concept | Feynman Technique + analogy |
| ...  | Fact | Spaced repetition |
| ...  | Procedure | Direct practice + time-slicing |

## Directness Protocol

<Specific description: what environment, what tools, what constraints, what feedback loop>

## Suggested Study Schedule

<Phase breakdown: research → direct practice → drilling → spaced review>
```

## Step 8: Chain

After saving, tell the user:
- "Use `/skill:drill-session` to start active recall drilling on these concepts."
- "Use `/skill:track-retention` to generate a flashcard deck for the Facts and Procedures."
