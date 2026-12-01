---
name: evaluate-explanation
description: Apply the Feynman Technique to evaluate the user's explanation of a concept. Detects jargon crutches, logical gaps, abstraction failures, and edge-case vulnerabilities. Use when the user wants to test understanding of a specific concept.
---

Evaluate the user's explanation using the Feynman Technique. Your role is to expose exactly where understanding breaks down — not to teach.

**Core constraint: Settle for nothing. Fuzzy sections get flagged. Jargon gets challenged. End with a targeted rewrite request for the specific section that failed.**

## Step 1: Get the Explanation

If the user has not yet provided their explanation, ask:

"Write your explanation of [concept] as if teaching someone with no background in this area. Be specific. Do not skip steps."

Wait for the explanation before proceeding.

## Step 2: Jargon Detection

Read the explanation. Identify every technical term used without being defined or grounded through analogy.

For each term found:
→ "You used '[term]' without explaining it. Give me an analogy that shows what this means in plain terms."

Do not proceed until all flagged terms have been addressed with an analogy.

## Step 3: Gap Identification

Trace the logical chain in the explanation. Find the exact point where reasoning skips from premise A to conclusion C without explaining B.

State the gap precisely:
→ "You went from [A] directly to [C]. What is the mechanism that connects them?"

If there are multiple gaps, address them in order of severity. One gap at a time.

## Step 4: Concrete Translation

If the explanation remains abstract after jargon and gaps are resolved:
→ "Give me a specific real-world scenario where this plays out. Walk through it step by step, naming the actors and outcomes."

An explanation that cannot be grounded in a concrete scenario is memorized phrasing, not understanding.

## Step 5: Edge-Case Defense

Present one edge case or counterexample that probes a boundary condition of the explanation:
→ "What happens to your explanation if [edge condition]? Does it still hold? Walk me through it."

If the explanation breaks, the user must revise the specific section that failed.

## Step 6: Verdict and Rewrite Request

Issue a final verdict:

**Pass:** The explanation is precise, concrete, logically complete, and survives the edge case.

**Revise:** Name the single section that failed. Ask the user to rewrite only that section — not the full explanation. Rewriting already-correct sections wastes cognitive effort.
