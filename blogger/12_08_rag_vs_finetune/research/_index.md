# Fine-Tuning vs In-Context Learning Research Index

This package compares fine-tuning, in-context learning, prompt engineering, and retrieval augmented generation as adaptation methods for large language models. The central dossier is [[source-evidence]], which contains the source data and analysis in one readable note. It separates controlled academic evidence from provider documentation and practitioner judgement.

The shortest version: use in-context learning first when the task changes often, examples are few, or the cost of iteration matters. Use RAG when the model needs fresh or private facts. Use fine-tuning when the behavior itself must become stable, cheaper at inference, easier to trigger, or harder to express in a prompt. Use PEFT when full fine-tuning is too expensive or operationally heavy. Use federated fine-tuning only when privacy, data locality, or multi-party training constraints justify the added system complexity.

## Core Finding

Fine-tuning and in-context learning are not substitutes in the simple sense. They change different parts of the system.

- [[icl-research]] changes the prompt at inference time.
- [[fine-tuning-research]] changes model weights or adapters before inference.
- [[rag-knowledge-injection]] changes the information available to the model at inference time.
- [[peft-and-federated-tuning]] changes the training cost and deployment shape of fine-tuning.
- [[source-evidence]] records methods, datasets, results, limitations, and source type for every supplied URL.

## Key Claims

| Claim | Evidence Status | Main Sources |
|---|---|---|
| ICL can beat or match few-shot fine-tuning under small data, but the result depends on fair controls | Strong, conditional | [[sources/2305.16938]], [[sources/acl-2023-findings-779]] |
| Fine-tuning is stronger on repeated behavior and controlled in-distribution pattern learning | Strong, conditional | [[sources/2604.23267]], [[sources/openai-model-optimization]], [[sources/hamel-ft-valuable]] |
| RAG is the stronger default for factual knowledge injection | Strong for the tested setup | [[sources/2312.05934]], [[sources/futureagi-rag-vs-ft]], [[sources/scalacode-rag-vs-ft]] |
| Fine-tuning is not a reliable database or citation mechanism | Strong | [[sources/2312.05934]], [[sources/openai-model-optimization]] |
| PEFT lowers fine-tuning cost without removing data and evaluation risks | Strong | [[sources/2504.14117]] |
| Federated fine-tuning preserves data locality but does not automatically provide privacy | Strong | [[sources/2503.12016]] |
| Prompt engineering is the cheapest first intervention | Strong as workflow advice | [[sources/prompthub-ft-vs-prompt]], [[sources/prompthub-medprompt]], [[sources/openai-model-optimization]] |

## Research Files

- [[comparison-framework]]: Taxonomy and decision table.
- [[icl-research]]: What ICL does well, where it breaks, and the formal language view.
- [[fine-tuning-research]]: What fine-tuning does well, where it fails, and when it pays off.
- [[rag-knowledge-injection]]: RAG vs fine-tuning for knowledge injection.
- [[peft-and-federated-tuning]]: Adapter tuning, parameter efficient methods, and federated fine-tuning.
- [[provider-guidance]]: OpenAI, Anthropic, and Google guidance.
- [[practitioner-guidance]]: Field advice from practitioner sources.
- [[claim-verification-matrix]]: Claims, support level, and caveats.
- [[source-map]]: Source inventory and local note links.

## Working Position

For product teams, test prompting first. Add RAG when the missing variable is external knowledge. Fine-tune when a repeated behavioral failure survives good prompting and the dataset can represent the target. Use PEFT when the behavior case is sound but full training is too expensive. For research comparisons, equalize model family, data, example count, compute budget, context length, hyperparameter search, seeds, and evaluation metric. The complete source-by-source record is in [[source-evidence]].
