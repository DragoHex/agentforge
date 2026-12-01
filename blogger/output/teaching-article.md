# Fine-Tuning vs In-Context Learning: A Complete Teaching Guide

## Learning Objectives

- Explain what changes when a system uses in-context learning, retrieval augmented generation, fine-tuning, or parameter efficient fine-tuning.
- Choose a first adaptation method for changing facts, stable behavior, repeated prompt cost, and data governance constraints.
- Design a fair comparison that controls model family, examples, compute, context, and evaluation.
- Identify failure modes that can make a promising adaptation look better than it is.

## Prerequisites

You should know the basics of prompts, tokens, model weights, supervised learning, embeddings, and held-out evaluation. Familiarity with APIs helps, but the ideas apply to local and hosted models.

## Core Concept

Fine-tuning, in-context learning, and retrieval augmented generation adapt different parts of an LLM system.

In-context learning changes the prompt at inference time. Fine-tuning changes model weights or trainable adapters before inference. RAG changes the evidence available to the model at inference time by retrieving external text.

That distinction gives a useful rule. Use prompts to test a behavior. Use RAG when the missing variable is current or private knowledge. Use fine-tuning when a stable behavior must become reliable, cheap, or easy to trigger.

## Algorithm / Mechanism Walkthrough

The practical decision process is a loop, not a one-time choice.

```mermaid
flowchart TD
    A[Define task and eval] --> B[Try prompt and examples]
    B --> C{Missing facts or documents?}
    C -->|Yes| D[Add retrieval and inspect citations]
    C -->|No| E{Behavior still inconsistent?}
    D --> F{Facts change often?}
    F -->|Yes| G[Keep runtime retrieval]
    F -->|No| E
    E -->|Yes| H[Build labeled failures and fine tune]
    E -->|No| I[Ship prompt with monitoring]
    H --> J{Full training too expensive?}
    J -->|Yes| K[Use PEFT or LoRA]
    J -->|No| L[Use supervised fine tuning]
    K --> M[Evaluate against prompted baseline]
    L --> M
    M --> N[Monitor, refresh, and roll back]
```

1. Define the task and a held-out evaluation set before changing the model.
2. Try clear instructions, demonstrations, schemas, and decoding controls.
3. Add retrieval when the answer depends on documents, policies, inventory, or current events.
4. Inspect failures. If the model has the needed facts but produces unstable form or behavior, build training examples from representative failures.
5. Fine-tune the full model or a smaller adapter, then compare it against the prompted and RAG baselines.
6. Deploy only after checking quality, cost, latency, privacy, and rollback.

## Technical Deep Dive

### 1. In-context learning

ICL places instructions, examples, label definitions, retrieved snippets, or tool results inside the prompt. The base model does not change. A customer-specific named entity task shows why this matters. The customer can define a new entity taxonomy in the request, provide demonstrations, and ask for spans without retraining a permanent extractor.

ICL is reversible. A team can change examples in minutes. It works well when tasks change, labels are few, or the model already knows the domain. Its costs are prompt tokens, latency, context limits, example selection, ordering, and prompt sensitivity.

Repeated demonstrations can hurt. The formal-language study tested one, two, four, eight, and sixteen repetitions within a common context limit of 32 examples. More repetition is not automatically more signal. It can consume the context budget and displace useful information.

### 2. Fine-tuning

Fine-tuning adds training examples and updates weights or adapters. The model can then respond with a shorter request because some instructions, style, or output structure moved into the trained parameters.

It fits repeated behavior. Structured output, refusal style, brand voice, a stable extraction schema, and a niche syntax are common candidates. It can also compress a strong but expensive behavior into a smaller model.

Fine-tuning is not a database. New facts can become stale, and unsupervised fine-tuning can damage performance on new information. The knowledge-injection study found RAG consistently stronger than the base model and unsupervised fine-tuning on its tested MMLU subjects and current events. Fine-tuned plus RAG sometimes improved further, but not consistently.

Data quality controls the result. Duplicates, contradictory labels, narrow examples, and train validation leakage can teach the wrong behavior. A training loss curve cannot replace a held-out task evaluation.

### 3. Retrieval augmented generation

RAG retrieves external text at request time and places it in the model context. A typical stack has chunking, embeddings, a vector store, retrieval, reranking, prompt assembly, generation, and citation checks.

RAG aligns with facts that change. A policy update can alter the corpus without a new training run. Access controls can limit which documents a user can retrieve. The corpus can be inspected when an answer fails.

Retrieval is not automatic truth. Poor chunking, weak embeddings, missing reranking, irrelevant context, and context overload still create errors. The best number of retrieved chunks was unstable in the knowledge-injection study, so teams must evaluate retrieval settings rather than assume a universal value.

### 4. PEFT and federated tuning

Parameter efficient fine-tuning freezes most base weights and trains a smaller update. Additive adapters, LoRA, BitFit, prompt tuning, prefix tuning, quantization-aware methods, and hybrid routing belong to this family.

The benefit is economic. PEFT lowers memory, compute, storage, and communication cost. It does not remove overfitting, catastrophic forgetting, adapter compatibility problems, or the need for representative data.

Federated fine-tuning keeps raw data across clients. It can help when data locality matters, but it introduces non-identical client data, imbalance, communication limits, heterogeneous devices, asynchronous participation, and aggregation conflicts. Privacy is not automatic. Secure aggregation, differential privacy, access control, and threat modeling remain separate controls.

### 5. Fair comparisons

The comparison protocol can decide the answer. Match the model family, parameter count, example count, data seeds, context limit, decoding settings, and evaluation metric where possible. Count training compute for fine-tuning and inference compute for ICL. Neither method is free because its cost appears at a different stage.

Tune both methods. Fine-tuning needs learning rate, epochs, checkpoint selection, and seed checks. ICL needs example selection, order, formatting, repetition, and decoding checks. Report in-distribution and out-of-distribution results separately. Add prompt variance, seed variance, latency, cost per correct answer, maintenance cost, and failure categories.

## Benchmark Results

The dossier reports the following quantitative facts. Practitioner cost figures are estimates, not controlled benchmarks.

| Method or study | Metric | Value | Notes |
|---|---|---:|---|
| Formal-language comparison | Open models tested | 18 | Six model families, 0.5B to 13B parameters |
| Formal-language comparison | Fine-tuning schedule | 50 epochs | Three random seeds |
| Formal-language comparison | ICL repetition settings | 1, 2, 4, 8, 16 | Common context limit of 32 examples |
| Few-shot comparison | OPT models tested | 7 | 125M to 30B parameters |
| Few-shot comparison | Example counts | 2, 16, 32, 64, 128 | Ten data seeds and multiple patterns |
| Knowledge injection | Base models | 3 | Llama2-7B, Mistral-7B, Orca2-7B |
| Knowledge injection | MMLU subjects | 5 | Anatomy, astronomy, college biology, college chemistry, prehistory |
| Knowledge injection | Verified questions | 910 | Wikipedia-derived evaluation setup |
| Knowledge injection | Retrieved chunks | 0 to 5 | bge-large-en embeddings with FAISS |
| PEFT practitioner estimate | Trainable parameters with LoRA | About 0.1% to 1% | Estimate from a practitioner source |
| PEFT practitioner estimate | LoRA quality relative to full FT | 90% to 95% | Estimate, not a portable benchmark |
| Fine-tuning cost estimate | LoRA run on 7B to 13B model | US$50 to US$500 | Mid-market estimate |
| Fine-tuning cost estimate | GPT-4o-mini job | US$10 to US$200 | Depends on data size |
| Data creation estimate | 1,000 clean labeled examples | 1 to 2 weeks | Senior engineering time estimate |

## Practical Example

Imagine a fashion assistant for a retailer. Inventory changes every morning. The brand also wants a consistent tone and a fixed JSON schema for outfit recommendations.

Start with a prompt that defines the schema and gives three examples. Build an evaluation set from real shopper questions. Add RAG for current inventory, prices, sizes, and return policy. Store document IDs with every retrieved chunk and require the answer to cite the products it used.

Now inspect failures. If the assistant invents a product, improve retrieval and citation checks. If it retrieves the right products but repeatedly breaks the JSON schema or ignores the brand voice, fine-tune on clean examples of those behaviors. If full training is too costly, train a LoRA adapter.

The final system can use both. RAG supplies the changing facts. Fine-tuning supplies stable form and behavior. Prompts still carry the request-specific preference, such as “prefer outfits for a rainy outdoor event.”

## Visual Walkthrough

```mermaid
flowchart LR
    Q[User request] --> P[Prompt and examples]
    P --> R[Retriever]
    R --> C[Selected context]
    C --> M[Base or tuned model]
    M --> V[Validation and citations]
    V --> O[Response]
    T[Training examples] --> A[LoRA or full fine tuning]
    A --> M
```

## Ablations & Analysis

- Remove retrieval. Current and private factual questions lose their external evidence, while stable formatting may remain unchanged.
- Remove reranking. A correct document can be present in the index but buried below less useful chunks.
- Remove held-out evaluation. Training improvements can be mistaken for production improvements.
- Remove example diversity. Fine-tuning may memorize surface wording instead of learning the intended relationship. The knowledge-injection study found paraphrase augmentation improved fine-tuning as fact variations increased.
- Repeat ICL demonstrations aggressively. Context consumption can reduce performance rather than improve it.
- Compare unmatched models. A larger ICL model can make a method look better than a smaller fine-tuned model.
- Remove privacy controls from federated tuning. Data locality remains, but privacy attacks and update leakage remain possible.

## Glossary

**Adapter:** A small trainable module or parameter update attached to a frozen base model.

**In-context learning:** Adaptation produced by instructions and examples in the prompt at inference time.

**LoRA:** A low-rank update method that trains small matrices while freezing the original weight matrix.

**Parameter efficient fine-tuning:** Fine-tuning that updates a small portion of the model parameters.

**Prompt:** The instructions and content supplied to a model for one generation.

**RAG:** Retrieval augmented generation, where external text is retrieved and added to the model context.

**Reranking:** A second relevance step that orders retrieved candidates before prompt assembly.

**Supervised fine-tuning:** Training on labeled input and target-output examples.

**Token:** A unit of text processed by a language model.

## Key Takeaways

- ICL changes conditioning, fine-tuning changes parameters, and RAG changes available evidence.
- Prompt first when the behavior is uncertain or the task specification changes often.
- RAG is the stronger default for current, private, or citation-sensitive facts.
- Fine-tuning fits stable style, schema, refusal, and task behavior when prompting remains inconsistent.
- PEFT reduces training cost, but it does not fix weak data or weak evaluation.
- A fair comparison must equalize model, data, compute, context, tuning, and metrics.
- Hybrid systems often assign facts to RAG and stable behavior to fine-tuning.

## Practice Exercises

1. Classify each need as prompt, RAG, fine-tuning, or hybrid: changing tax rules, stable XML output, customer-specific labels, and a smaller model that must imitate a larger one.
2. Design an evaluation for a support assistant that separates factual errors from formatting errors.
3. Explain why a fine-tuned model can perform worse on new facts than a RAG system.
4. Propose an ablation plan for a RAG plus LoRA assistant.
5. Write a fair experiment comparing ICL and fine-tuning with 32 examples. List every variable you would hold constant.
