# Provider Guidance

Official provider docs mostly agree on the workflow: start with evals and prompting, add retrieval when context is missing, then fine-tune when the problem is stable and behavior-driven.

## OpenAI

[[sources/openai-model-optimization]] presents model optimization as a set of options, including prompt engineering, RAG, fine-tuning, and distillation. The useful framing is diagnostic: identify whether the model lacks instructions, lacks context, lacks consistent behavior, or costs too much at inference.

[[sources/openai-fine-tuning-hub]] focuses on data preparation, job creation, evaluation, and deployment. Treat both sources as workflow guidance rather than independent comparative evidence.

## Anthropic

[[sources/anthropic-glossary]] provides terminology around Claude, prompts, context windows, and related model concepts. Anthropic does not offer fine-tuning for Claude in the same broad self-serve way that some other providers do, and practitioner sources such as [[sources/claudeguide-ft-claude]] discuss that limitation.

For Claude workflows, teams usually rely on prompting, system instructions, retrieval, tools, and model selection. Verify model-specific tuning availability against current official documentation.

## Google

[[sources/google-gemini-sft-blog]], [[sources/google-models-tuning]], and [[sources/google-ai-studio-tune-gemini]] describe supervised fine-tuning and tuning workflows for Gemini products, including labeled examples, tuning jobs, evaluation, and deployment.

Google positions tuning as a way to adapt model behavior to domain examples, especially when prompt-only approaches do not produce stable performance.

## Provider-Agnostic Pattern

- Prompt first.
- Add retrieval when facts are missing.
- Fine-tune when repeated behavior remains wrong.
- Measure against held-out examples before shipping.
- Re-evaluate after model upgrades.
