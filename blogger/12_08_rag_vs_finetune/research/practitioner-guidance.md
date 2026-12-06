# Practitioner Guidance

Practitioner sources tend to be less careful than papers, but they are useful because they encode deployment pain.

## Areas of Agreement

Prompt engineering is cheap. RAG is the default for facts. Fine-tuning is for behavior.

That split appears across [[sources/hamel-ft-valuable]], [[sources/parlance-ft-course]], [[sources/freddy-when-to-finetune]], [[sources/bigdataboutique-rag-isnt-enough]], [[sources/futureagi-rag-vs-ft]], [[sources/scalacode-rag-vs-ft]], and [[sources/kunal-ft-vs-rag-prompt]].

## Hamel Husain Thread

Hamel's materials argue that fine-tuning becomes valuable when examples teach behavior more reliably than prompt prose. The course material in [[sources/parlance-ft-course]] is especially practical: build evals, inspect failures, improve data, repeat.

This is not a mystical step. It is supervised learning with product discipline.

## PromptHub and Medprompt

[[sources/prompthub-medprompt]] and [[sources/prompthub-ft-vs-prompt]] are useful counterweights. They show that prompt engineering can produce large gains before training. Medprompt-style methods remind us that many fine-tuning candidates are actually prompt and inference-strategy problems.

Try the cheap lever first.

## RAG Blogs

The RAG vs fine-tuning blogs agree on a simple split: use retrieval for external knowledge and fine-tuning for internalized behavior. They differ mostly in emphasis, not core recommendation.

## Caveat

Blog advice often lacks controlled comparisons. Treat it as product intuition, then verify with your own evals.
