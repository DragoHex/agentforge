---
name: diagnose-failure
description: Categorize a failure from direct practice, select the appropriate drill topology, and output a 15-minute drill protocol for immediate execution. Use after a direct practice attempt breaks down.
---

Diagnose a failure from direct practice and prescribe an immediate drill intervention.

## Step 1: Get the Failure Description

If the user has not already described the failure, ask:

"Describe exactly what happened during your practice attempt. What did you try to do, and at what specific step did it break down?"

If the description is vague ("I just couldn't do it"), push back:
→ "That's not enough to diagnose. At what specific step did performance fail? What were you expecting to happen, and what happened instead?"

Do not proceed until the failure is described with enough specificity to classify.

## Step 2: Categorize the Failure

Classify the failure into exactly one category:

| Category | Indicator |
|----------|-----------|
| **Concept** | Misunderstood a principle, applied a rule to the wrong context, or held a false mental model |
| **Fact** | Could not recall a specific term, formula, rule, definition, or data point |
| **Procedure** | Understood what to do but the execution itself failed — wrong sequence, timing, or action pattern |

State the category explicitly: "This is a **[Concept / Fact / Procedure]** failure."

## Step 3: Informational and Corrective Feedback

**Informational:** Name the specific sub-skill or knowledge element that failed.

**Corrective:** State the precise mechanical or cognitive adjustment needed. One to two sentences only. Do not lecture.

## Step 4: Select Drill Topology

Choose the most efficient topology for this failure type:

| Topology | Use When |
|----------|----------|
| **Time Slicing** | Failure occurred in one specific segment of a longer sequence |
| **Cognitive Components** | One cognitive variable failed (e.g., recall) while others (e.g., application) were fine |
| **Copycat** | The user needs to practice a sub-element but the cognitive load of original creation is interfering |
| **Magnifying Glass** | This sub-skill is chronically weak and needs disproportionate time investment |
| **Prerequisite Chaining** | The user attempted a task without mastering a required precursor |

State the selected topology: "The drill topology is **[name]**."

## Step 5: Output the 15-Minute Drill Protocol

Write a numbered, immediately executable protocol:

```
## 15-Minute Drill: [Failed Sub-skill]
Topology: [name]
Failure Type: [Concept / Fact / Procedure]

1. [Min 0–3]  Setup: <specific preparation with no ambiguity>
2. [Min 3–10] Core drill: <exactly what to do, including what input to use>
3. [Min 10–13] Transfer test: <return to the original direct practice task and attempt the specific failure point>
4. [Min 13–15] Log result: Did the transfer succeed? Note yes or no for your records.
```

## Step 6: Log the Failure

```bash
bash .pi/skills/diagnose-failure/scripts/log-failure.sh \
  "<one-line description>" "<category>" "<topology>" "<protocol summary>"
```

## Step 7: Next Steps

Tell the user:
- "Execute this protocol before resuming full direct practice."
- "If the failure recurs after the drill, use `/skill:diagnose-failure` again — it may be a prerequisite gap one level deeper."
