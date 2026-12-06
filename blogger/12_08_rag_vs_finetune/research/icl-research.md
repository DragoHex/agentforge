# In-Context Learning Research

ICL is the strongest first experiment when the task is new, examples are scarce, or the desired behavior may change soon. It is a conditioning mechanism, not a weight update.

## What ICL Buys

ICL needs no training job. You provide instructions and demonstrations in the prompt, then evaluate. That makes it attractive for early experiments, user-specific behavior, and tasks where the schema changes often.

The fair-comparison papers matter here. [[sources/2305.16938]] shows why earlier conclusions were unstable. Prior work often compared a large ICL model with a much smaller fine-tuned model. Using matched OPT models from 125M to 30B, matched examples, multiple prompt patterns, and ten seeds, the authors find that FT and ICL often perform similarly. FT frequently generalizes as well as or better than ICL on MNLI, RTE, HANS, QQP, and PAWS-QQP. [[sources/acl-2023-findings-779]] provides an independent comparison that also finds task and setup dependence.

Short version: ICL is not just a toy baseline.

## Formal Language Perspective

[[sources/2604.23267]] provides the cleanest controlled result in this package. Across 18 models from six families, FT has higher in-distribution formal-language proficiency. FT and ICL are similar on out-of-distribution languages, but only when the new language is close to the training language. ICL varies by family, size, and token vocabulary. FT is more robust across those changes. The paper measures valid-versus-invalid string discrimination rather than comparing raw loss, because raw loss is confounded by model priors and different input formats.

That difference can show up sharply when tasks require algorithmic generalization, compositional rules, or pattern induction from demonstrations.

## NER and Structured Extraction

[[sources/2305.11038]] studies MetaNER, an ICL approach for named entity recognition. NER tests whether a model can infer labels, entity boundaries, and schema from examples. ICL is useful when the entity taxonomy changes by customer or project. A fixed taxonomy with sustained labeled traffic is a stronger fine-tuning candidate.

ICL fits NER when label sets change by customer or project. Fine-tuning fits NER when the label set stabilizes and enough annotated examples exist.

## Strengths

- Fast iteration.
- No training pipeline.
- Easy rollback.
- Good for few examples.
- Good for user-specific or task-specific instructions.
- Transparent behavior source, because examples live in the prompt.

## Weaknesses

- Long prompts increase latency and cost.
- Prompt sensitivity can make results brittle.
- Context windows impose a hard budget.
- Behavior can drift when the base model or prompt template changes.
- Repeating examples wastes tokens under high traffic.

## Best Use Cases

Use ICL when you are still discovering the task, when each request carries unique context, or when the label schema changes. Treat demonstration selection, order, formatting, and context occupancy as inputs that require evaluation.
