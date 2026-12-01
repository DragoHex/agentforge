# Claim Verification Matrix

| Claim | Status | Evidence | Caveat |
|---|---|---|---|
| ICL is competitive with few-shot fine-tuning under fair comparisons | Strong, conditional | [[sources/2305.16938]], [[sources/acl-2023-findings-779]] | Depends on task, model, example count, prompt, and context length |
| Fine-tuning improves repeated behavior | Strong | [[sources/openai-model-optimization]], [[sources/openai-fine-tuning-hub]], [[sources/google-gemini-sft-blog]] | Requires representative data |
| RAG is better for changing facts | Strong for the tested setup | [[sources/2312.05934]], [[sources/futureagi-rag-vs-ft]], [[sources/scalacode-rag-vs-ft]] | Retrieval quality can become the bottleneck |
| Fine-tuning can reduce repeated prompt material and inference cost | Likely | [[sources/openai-model-optimization]], [[sources/hamel-ft-valuable]] | Training, hosting, and refresh costs may offset savings |
| PEFT reduces fine-tuning cost | Strong | [[sources/2504.14117]] | Not always enough for deep adaptation |
| Federated fine-tuning protects data locality | Strong | [[sources/2503.12016]] | Privacy is not automatic, system design matters |
| Prompt engineering can beat fine-tuning in some benchmark-style settings | Strong | [[sources/prompthub-medprompt]], [[sources/prompthub-ft-vs-prompt]] | Prompt recipes may be brittle in production |
| Fine-tuning is a poor source of citations | Strong | [[sources/2312.05934]] | A tuned model can still be paired with retrieval |
| Claude does not expose the same broad self-serve tuning path described by the supplied OpenAI and Google sources | Current-source caveat | [[sources/claudeguide-ft-claude]], [[sources/anthropic-glossary]] | Verify current model-specific offerings |

## High-Risk Misreadings

- Do not use fine-tuning as a database.
- Do not treat ICL as only a baseline.
- Do not treat RAG as a behavior solution.
- Do not fine-tune before writing evals.
- Do not compare ICL and fine-tuning without equalizing data, model size, budget, and evaluation protocol.
