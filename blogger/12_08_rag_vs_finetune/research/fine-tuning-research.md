# Fine-Tuning Research

Fine-tuning is strongest when the product needs reliable behavior that repeats across many calls and the team can supply representative labeled examples.

## What Fine-Tuning Buys

Fine-tuning updates all or some model parameters using a training objective. SFT learns input-output behavior. Preference methods such as DPO optimize relative preferences. Continued or unsupervised fine-tuning exposes the model to raw domain text, but raw text is not the same as an instruction dataset and is a weak default for factual knowledge injection.

OpenAI frames fine-tuning as one model optimization option, alongside prompt engineering, RAG, and distillation. See [[sources/openai-model-optimization]] and [[sources/openai-fine-tuning-hub]]. Google makes a similar case for supervised fine-tuning of Gemini models in [[sources/google-gemini-sft-blog]] and [[sources/google-models-tuning]].

Fine-tuning helps most when you have a stable task definition, representative examples, an explicit eval, and a reason to move repeated behavior out of the prompt.

## Where Fine-Tuning Wins

- Style transfer.
- Classification with stable labels.
- Structured output with repeated schema.
- Domain-specific phrasing.
- Tool-use patterns that repeat.
- Reducing repeated prompt material in high-volume systems.
- Teaching the model a preference pattern that cannot be captured cleanly with a short prompt.

Hamel Husain emphasizes the practical value of fine-tuning when teams want the model to learn behavior from many examples rather than rely on fragile prompt wording. His course places data curation, failure analysis, validation, and evals at the center of the workflow. See [[sources/hamel-ft-valuable]], [[sources/hamel-ft-notes]], and [[sources/parlance-ft-course]].

## Where Fine-Tuning Fails

Fine-tuning is a poor default for fresh factual knowledge. In Ovadia et al., unsupervised FT improves some knowledge scores but remains below RAG on the tested MMLU and current-events tasks. New facts can cause degradation. Paraphrase augmentation improves new-fact learning, but that increases data construction and still does not provide source attribution or easy correction. [[sources/2312.05934]] is central here.

Fine-tuning also carries setup costs. You need data cleaning, train and validation splits, evals, monitoring, and rollback.

## Data and Failure Modes

Fine-tuning quality follows data quality. Bad examples teach bad behavior. Narrow examples overfit. Mixed formats confuse the model.

A good fine-tuning dataset should include:

- Real user inputs.
- Desired outputs.
- Edge cases.
- Negative cases where possible.
- Consistent formatting.
- Held-out evaluation data.

Track training instability, seed variance, overfitting, catastrophic forgetting, format regressions, and performance on unrelated capabilities. A lower training loss is not enough. Evaluate the behavior that matters in deployment.

## Practical Rule

Fine-tune after prompting has exposed a repeated failure mode. Fine-tune because the evaluation shows a stable behavioral gap and the dataset can show the desired behavior. Consider PEFT when the update should be small, modular, private, or cheap. Consider federated tuning only when data locality or governance justifies its extra communication and privacy machinery.
