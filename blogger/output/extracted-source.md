# All-in-One Source Evidence Dossier

This is the self-contained evidence dossier for the package. It records what each supplied source contributes, including methods, data, results, recommendations, operational details, and limitations. Academic results receive more weight than practitioner advice. Provider documentation describes supported workflows, not independent evidence that one method wins.

The source captures under `raw/` and `sources/` remain as an audit trail. This dossier is intended to be sufficient for research and writing without reopening the external pages.

## Academic Sources

### Formal language comparison, arXiv 2604.23267

The paper compares fine-tuning and ICL over probabilistic formal languages. It controls language boundaries, string sampling, contamination, shared data, and the evaluation metric. It tests 18 open models from six families, from 0.5B to 13B parameters, with three random seeds. Fine-tuning uses 50 epochs. ICL repeats demonstrations over 1, 2, 4, 8, or 16 repetitions. The common context limit is 32 examples.

Fine-tuning has higher proficiency on in-distribution generalization. Both methods perform similarly on out-of-distribution languages, and both generalize mainly to languages close to the training language. ICL varies sharply by model family, vocabulary, and model size. Fine-tuning is more stable across those changes. ICL example repetition can hurt because it consumes context. The paper uses discrimination between valid strings and edit-distance-one invalid strings instead of comparing raw generation loss, because loss is confounded by model priors and input formats.

The study isolates syntax rather than product behavior or factual knowledge. It supports a claim about controlled pattern learning, not a universal production ranking.

[[sources/2604.23267]]

### Fair few-shot comparison, arXiv 2305.16938

Mosbach et al. compare pattern-based fine-tuning and ICL under matched model family, parameter count, example count, and data seeds. They use seven OPT models from 125M to 30B. Tasks are English NLI and paraphrase identification. In-domain sets include MNLI, RTE, and QQP. Out-of-domain tests include lexical-overlap HANS and PAWS-QQP. They sample 2, 16, 32, 64, or 128 examples, test multiple patterns, and run ten data seeds.

Earlier claims that ICL generalizes better often compared a large ICL model with a much smaller fine-tuned model. Under matched conditions, both methods show large variance and often similar performance. Fine-tuning frequently matches or exceeds ICL, including out-of-domain cases. Both methods improve with model size, and both can fail because of training instability or prompt and pattern choice. The result does not show that fine-tuning always wins. It shows that comparison protocol changes the conclusion.

Pattern-based fine-tuning is a specific few-shot method. Do not generalize it to every supervised recipe or to large labeled datasets.

[[sources/2305.16938]]

### Knowledge injection, arXiv 2312.05934

Ovadia et al. compare unsupervised fine-tuning and RAG on knowledge-intensive tasks. They use Llama2-7B, Mistral-7B, and Orca2-7B. The evaluation covers five MMLU subjects, including anatomy, astronomy, college biology, college chemistry, and prehistory, plus post-cutoff current events from August to November 2023. The auxiliary corpus comes from cleaned Wikipedia chunks. The authors create 910 verified multiple-choice questions, use bge-large-en embeddings with FAISS, vary retrieved chunks from zero to five, and compare zero-shot with five-shot prompts.

RAG consistently beats the base model and unsupervised fine-tuning on the MMLU knowledge tasks. RAG with the base generator is usually better than fine-tuning alone. Fine-tuned plus RAG sometimes improves further, but not consistently. On current events, RAG is especially strong. Regular fine-tuning can degrade performance on new facts. Paraphrase augmentation improves fine-tuning monotonically as the number of fact variations grows, which suggests that repeated surface memorization is weaker than learning relationships across varied formulations.

The paper studies unsupervised fine-tuning, not instruction tuning, DPO, or current provider APIs. It supports RAG for knowledge injection, not a claim that fine-tuning lacks value for behavior. The best RAG chunk count is also unstable, so retrieval remains an evaluation problem.

[[sources/2312.05934]]

### PEFT survey, arXiv 2504.14117

The survey organizes parameter-efficient fine-tuning into additive, selective, reparameterized, hybrid, and unified families. It covers adapters, LoRA, BitFit, prompt tuning, prefix tuning, quantization-aware approaches, and hybrid routing. PEFT freezes most base weights and trains a smaller update.

The survey identifies lower memory, compute, storage, and communication cost as PEFT benefits. It also records overfitting in low-resource settings, catastrophic forgetting, adapter compatibility problems after base-model upgrades, limited interpretability, weak theory, and uneven transfer across architectures and modalities. PEFT improves the economics of fine-tuning. It does not remove the need for representative data or evaluation.

[[sources/2504.14117]]

### Federated fine-tuning survey, arXiv 2503.12016

This survey studies fine-tuning when raw data stays across clients. It covers general, personalized, and multi-domain prompt tuning, adapter tuning, selective tuning, zeroth-order optimization, split learning, compression, and data selection. Prompt and adapter methods reduce update size and communication relative to full model exchange.

The central problems are non-identical client data, imbalance, client and model heterogeneity, communication cost, catastrophic forgetting, asynchronous participation, privacy attacks, and aggregation conflicts. Federated fine-tuning supports data locality, but privacy is not automatic. Secure aggregation, differential privacy, access control, and threat modeling remain separate requirements. Evaluation must cover global performance and local client behavior.

[[sources/2503.12016]]

### MetaNER, arXiv 2305.11038

MetaNER treats named entity recognition as an ICL problem. The model receives demonstrations that define entity types and extracts spans for a new input. The key capability is adaptation to a changing label schema rather than permanent learning of one taxonomy.

ICL fits zero-shot and few-shot NER when entity types change by customer or project. Results depend on demonstrations, ordering, label descriptions, token budget, and extraction format. A fixed taxonomy with sustained labeled traffic remains a fine-tuning candidate.

[[sources/2305.11038]]

### ACL Findings comparison, 2023.findings-acl.779

This source provides a second academic comparison of few-shot fine-tuning and ICL. It supports the narrower claim that relative performance depends on task, model scale, example count, prompt construction, and evaluation split. It does not provide evidence about current proprietary models, RAG, or large-data supervised tuning.

[[sources/acl-2023-findings-779]]

## Academic Evidence Synthesis

### What the academic sources establish together

The papers do not produce one universal FT versus ICL winner. They establish four narrower conclusions.

1. The comparison protocol changes the result. The fair-comparison study controls model family, model size, examples, and seeds. Its matched experiments show that fine-tuning can generalize out of domain as well as ICL. The formal-language study adds a controlled task and a comparable metric, then finds an FT advantage for in-distribution syntax learning.
2. ICL is valuable when the task specification is part of the request. MetaNER demonstrates this for changing NER types. The model receives the target types, demonstrations, and text, then constructs an extractor without retraining.
3. RAG is better aligned with factual knowledge injection than unsupervised FT. Ovadia et al. test both previously encountered topics and post-cutoff current events. RAG wins in both settings in their experiments.
4. The methods adapt different variables. FT changes parameters, ICL changes conditioning, and RAG changes the evidence available at inference. PEFT and federated methods change the economics and governance of FT.

### Academic result boundaries

The formal-language paper tests syntax without natural-language semantics. The Mosbach paper tests few-shot classification and paraphrase tasks with OPT and Pythia models. The Ovadia paper tests unsupervised FT, not instruction tuning, preference tuning, or reinforcement fine-tuning. MetaNER uses a model that was specifically meta-function pre-trained for in-context NER. The surveys summarize a large method family but do not make every method equivalent.

Do not convert these results into claims such as “ICL always generalizes better,” “FT always wins,” or “RAG eliminates hallucinations.” Each claim exceeds the supplied evidence.

## Official Provider Sources

### OpenAI

The model optimization guide presents a loop of evals, prompting, fine-tuning, and distillation. Prompting and retrieval address missing instructions or context. Fine-tuning addresses repeated behavior, format, style, classification, and task-specific performance. The guide stresses representative data, held-out evaluation, and iteration based on failures.

The fine-tuning hub documents preparing examples, uploading data, creating a job, evaluating the result, and deploying with monitoring. This is workflow guidance, not a head-to-head benchmark.

[[sources/openai-model-optimization]] [[sources/openai-fine-tuning-hub]]

#### OpenAI source detail

The optimization guide describes an iterative model-optimization loop. Establish an eval, improve the prompt, add relevant context or retrieval, fine-tune when the behavior gap persists, and consider distillation when a smaller model can reproduce the required behavior. The guide distinguishes problems caused by missing context from problems caused by inconsistent behavior. It presents supervised fine-tuning, vision fine-tuning, direct preference optimization, and reinforcement fine-tuning as different adaptation paths.

The fine-tuning hub is an implementation path rather than a research result. Its operational sequence is dataset preparation, formatting and validation, file upload, job creation, training monitoring, evaluation, deployment, and iteration. The practical implication is that training quality cannot be judged from training loss alone. Teams need held-out examples, task-specific graders, regression checks, and a rollback path.

### Anthropic

The glossary defines Claude concepts including prompts, context windows, system instructions, tokens, and tools. The supplied practitioner source says Claude does not have the same broad self-serve fine-tuning path available from some other providers. The official glossary is the terminology authority. Product availability can change, so current provider documentation should decide whether a specific Claude model can be tuned.

[[sources/anthropic-glossary]] [[sources/claudeguide-ft-claude]]

#### Anthropic terminology and constraints

The glossary defines the terms needed for this comparison. A context window is the text the model can reference during generation, not the pretraining corpus. RAG retrieves external information at runtime and places it in that context. Fine-tuning changes model behavior by further training on data. The glossary says the Claude API does not currently offer general fine-tuning, while noting that interested customers can ask Anthropic about exploring it.

The glossary also connects latency to model size, hardware, network conditions, prompt length, and output length. It defines TTFT as time to first token. It describes tokens as words, subwords, characters, or bytes, with Claude averaging about 3.5 English characters per token. It warns that temperature zero does not guarantee identical API outputs. These details matter when comparing ICL, because demonstrations consume tokens and affect latency, and when comparing RAG, because retrieved context affects both token cost and TTFT.

### Google

The Google sources describe supervised tuning for Gemini. The workflow uses labeled input-output examples to improve task behavior, style, format, and domain performance. The tuning docs cover dataset preparation, tuning jobs, evaluation, and deployment. AI Studio and Gemini API material describe a lower-friction route for creating a tuned model.

These sources support provider capability and workflow claims. They do not provide a head-to-head FT versus ICL experiment.

[[sources/google-gemini-sft-blog]] [[sources/google-models-tuning]] [[sources/google-ai-studio-tune-gemini]]

#### Google source detail

The Google Cloud SFT article defines SFT as training a pretrained model on annotated input-output pairs. Its example is a financial report paired with a desired summary. It distinguishes full FT, which updates all parameters, from PEFT, which freezes the base and updates added parameters. Gemini supervised tuning on Vertex AI uses LoRA, so the provider example treats PEFT as the practical route for large models.

Google recommends SFT for well-defined tasks with high-quality annotated examples. The article lists domain expertise, output-format control, short summarization, edge cases, and behavior control as use cases. It says SFT can activate or refine knowledge already present in the base model and can reduce prompt length, latency, and inference cost. It warns that SFT is not the right answer for dynamic or real-time information, where RAG or other runtime context is better aligned.

The Gemini tuning documentation and AI Studio material describe dataset preparation, tuning configuration, job execution, evaluation, and use of the tuned model. These sources establish that Gemini supports tuning workflows. They do not compare Gemini FT against ICL under a matched experimental design.

## Practitioner Sources

### Data and evaluation discipline

Hamel Husain's article and course material make the strongest practical point in this group. Fine-tuning is supervised learning. Example quality, failure-case coverage, train and validation splits, and evaluation determine whether it helps. His notes index covers dataset basics, data cleaning, tokenization, VRAM estimation, template-free formatting, and related topics. The supplied index page is a navigation page, so the linked notes carry the technical content.

[[sources/hamel-ft-valuable]] [[sources/hamel-ft-notes]] [[sources/parlance-ft-course]]

### Prompt engineering versus fine-tuning

Freddy Boulton, Aishwarya Srinivasan, PromptHub, and the OpenAI community discussion frame prompting as the lowest-cost experiment. They recommend improving instructions, demonstrations, schemas, reasoning strategies, and evals before training. These are practical recommendations rather than controlled research. Prompt sensitivity, long prompts, and distribution shift remain reasons to test on real traffic.

PromptHub's Medprompt discussion is a counterweight to premature fine-tuning. Inference-time techniques can produce large gains when the base model already contains relevant knowledge. That does not imply stable behavior at every scale or traffic volume.

[[sources/freddy-when-to-finetune]] [[sources/aishwarya-ft-vs-prompt]] [[sources/prompthub-medprompt]] [[sources/prompthub-ft-vs-prompt]] [[sources/openai-community-ft-or-not]]

### RAG versus fine-tuning

Big Data Boutique, Winder, FutureAGI, Scalacode, and Kunal Ganglani converge on the knowledge versus behavior split. RAG supplies external context at query time. Fine-tuning changes response behavior and can reduce repeated prompt material. RAG supports updates, citations, permissions, and corpus inspection. Fine-tuning avoids retrieval overhead but requires labels, training, versioning, and refresh cycles.

These sources identify retrieval quality, chunking, reranking, context limits, and citation checks as RAG bottlenecks. They identify data quality and evaluation as fine-tuning bottlenecks. Several propose a hybrid where RAG supplies current facts and a tuned model enforces stable output behavior.

Their numerical cost and latency claims are practitioner estimates. Treat them as hypotheses to measure, not portable benchmarks.

[[sources/bigdataboutique-rag-isnt-enough]] [[sources/winder-rag-vs-ft-2026]] [[sources/futureagi-rag-vs-ft]] [[sources/scalacode-rag-vs-ft]] [[sources/kunal-ft-vs-rag-prompt]]

## Individual Practitioner Source Notes

The following sections preserve the actionable content of each practitioner source separately. Their numbers and experience reports are marked as estimates or observations, not controlled benchmark results.

### Hamel Husain, Is Fine-Tuning Still Valuable?

Hamel argues that FT remains useful when the product has a narrow domain, a stable behavior target, and a domain-specific eval harness. He says broad developer tools, general assistants, and foundation-model work are poor FT candidates because the base model already sees similar general data. He recommends prompt engineering first because it stress-tests the eval system, not because FT lacks value.

His examples separate syntax, style, and rules from facts. Honeycomb's natural-language query assistant improved when the query language manual and many examples moved from the prompt into FT. ReChat's Lucy needed an idiosyncratic mixture of structured and unstructured output so a UI could render widgets and cards. FT helped make that output reliable. The practical claim is that FT teaches syntax and behavior, while RAG supplies context and current facts.

[[sources/hamel-ft-valuable]]

### Hamel Husain fine-tuning notes

The supplied notes page is a Quarto index. It lists technical notes on dataset basics, data cleaning, VRAM estimation, LangChain document loaders, template-free Axolotl formatting, tokenization gotchas, and related LLM evaluation material. The index itself does not contain the full linked essays. The package therefore records the index content and flags the limitation instead of presenting the index as a technical experiment.

[[sources/hamel-ft-notes]]

### Hamel Husain and Dan Becker course

The workshop presents FT as an iterative product workflow. Start with a task definition and evals. Inspect real failures. Build examples around those failures. Clean and format the data. Split training and validation examples. Train a baseline. Compare the tuned model against the prompted baseline. Repeat only when the evaluation identifies a remaining gap.

The course material emphasizes that more data is not automatically better. Duplicates, inconsistent labels, contradictory outputs, and examples that do not represent production traffic can teach the wrong behavior. The main practitioner contribution is the data and eval discipline required before making an FT decision.

[[sources/parlance-ft-course]]

### Freddy Boulton, Reasons to Fine-Tune an LLM

Boulton gives four reasons to consider FT. Prompt engineering has plateaued. Prompting is impractical because the required specification is too large, such as a proprietary programming language. The team has better domain data than the base model saw. Or a tuned smaller model can reduce latency and cost.

His examples are conditional. Software-library questions can favor FT when the library is niche. A workout generator often needs only prompting because many outputs are acceptable. A fashion application may use RAG for current inventory and FT for the nuanced outfit-selection behavior and brand style. The source supports testing behavior and knowledge as separate components.

[[sources/freddy-when-to-finetune]]

### Aishwarya Srinivasan, Fine-Tuning versus Prompt Engineering

Srinivasan divides the problem into form and facts. Form includes tone, schema, refusal patterns, reasoning style, and brand voice. Facts include product details, policies, pricing, and documents. Stable form is an FT candidate. Changing facts belong in retrieval. Unstable preferences belong in prompts until the product decision is settled.

The prompt layer includes few-shot examples, chain-of-thought scaffolding, structured system prompts, constrained decoding, self-consistency, and ReAct-style tool loops. Its benefits are zero training cost, reversibility, and portability across closed APIs. Its failures are prompt brittleness, recurring token cost, and a ceiling on deeply consistent behavior.

The source describes LoRA as freezing a weight matrix and learning two low-rank matrices. It estimates roughly 0.1% to 1% trainable parameters, small adapter artifacts, QLoRA support for quantized bases, and adapter swapping across tasks. It presents the progression as prompt, RAG, FT, then distillation, while also calling out retrieval and reinforcement FT as 2026 additions to the decision.

The numerical claims in this source, including statements that prompting solves about 70% of behavior problems and that LoRA reaches 90% to 95% of full FT quality, are practitioner estimates. They need workload-specific verification.

[[sources/aishwarya-ft-vs-prompt]]

### Big Data Boutique, When RAG Is Not Enough

This source recommends the sequence prompt, RAG, fine-tune, then distill. It frames FT as form rather than facts. It lists four cases where FT can move the result: structured-output reliability, domain vocabulary, refusal and tone control, and cost compression through a smaller model. It also discusses SFT, DPO, ORPO, and OpenAI reinforcement FT as different objectives.

The article argues that current base models, long context, tool use, and structured decoding have reduced the need for FT. It recommends a thin LoRA or QLoRA adapter paired with RAG. The operational tax includes dataset construction, evaluation, training iterations, model versioning, and monitoring. It repeats the Ovadia result that RAG is more reliable for factual recall.

[[sources/bigdataboutique-rag-isnt-enough]]

### Winder.AI, RAG versus Fine-Tuning in 2026

Winder's framework says roughly 80% of enterprise LLM applications should start with RAG because source data can change without retraining, answers can cite documents, and the base model can be swapped. It reserves FT for two main cases: distilling frontier performance into a smaller, cheaper model, and locking stable style, tone, or output structure.

Its minimum production RAG stack includes an embedding model, vector store, semantic or hierarchical chunking, reranking, and an evaluation harness. Suggested tools include text-embedding-3-large, Cohere Embed, bge-large, pgvector, Qdrant, Weaviate, Pinecone, Cohere Rerank, cross-encoders, Ragas, TruLens, DeepEval, LangChain, and LlamaIndex. The source says skipping reranking and evals is a common cause of weak RAG results.

The source estimates US$50 to US$500 for a LoRA run on a 7B to 13B model and US$10 to US$200 for an OpenAI GPT-4o-mini FT job, depending on data size. It says the hidden cost is data creation, with 1,000 clean labeled examples often taking one to two weeks of senior engineering time. These figures are mid-market estimates, not benchmarks.

[[sources/winder-rag-vs-ft-2026]]

### ClaudeGuide, Can You Fine-Tune Claude?

The source explains that Claude's API does not expose the same general self-serve FT workflow as OpenAI or Gemini in the supplied comparison. It recommends system prompts, few-shot examples, JSON schema constraints, prompt caching, RAG, tools, and model selection for common behavior problems.

Its JSON example uses a fixed contact-extraction schema with `name`, `email`, `phone`, and `company`, returning null when a field is absent. Its caching example uses a 2,000-token system prompt and illustrates that caching can reduce repeated prompt cost. The practical lesson is that prompt design, constrained output, and caching can remove some motivations for FT, especially when the platform does not expose FT.

[[sources/claudeguide-ft-claude]]

### PromptHub, Medprompt

The Medprompt article presents prompt and inference strategies as a serious alternative to training. It describes a medical workflow that decomposes questions, selects or generates useful reasoning paths, uses multiple candidate solutions, and aggregates them. The source treats the gain as an inference procedure built around a capable base model, not as new knowledge stored in weights.

The relevant decision rule is diagnostic. If the base model has the knowledge and the failure comes from reasoning, decomposition, or answer selection, improve the inference strategy first. If the model lacks private or current facts, use retrieval. If the model repeatedly violates a stable output or safety behavior after prompting, consider FT.

[[sources/prompthub-medprompt]]

### PromptHub, Fine-Tuning versus Prompt Engineering

PromptHub recommends establishing a baseline, defining an eval, and trying prompt engineering before training. The comparison focuses on reversibility, training data, iteration speed, inference cost, consistency, and model portability. Prompting is easier to change. FT can shorten prompts and stabilize repeated behavior after the dataset and task are mature.

The source warns against using FT for facts that change often. It positions RAG as the knowledge layer and FT as a behavior layer. Its recommendations are useful for workflow design but do not provide controlled effect sizes.

[[sources/prompthub-ft-vs-prompt]]

### OpenAI Community, To Fine-Tune or Not

The discussion reflects practitioner experience around when to move from prompting to FT. Recurring advice is to define the desired behavior with examples, test prompting and few-shot ICL, build an eval set from real failures, and fine-tune only when the failure persists. Participants distinguish changing model knowledge from changing output behavior and warn that poor data can amplify unwanted patterns.

Community discussion is anecdotal and heterogeneous. It is useful for identifying operational questions, not for estimating the expected quality gain.

[[sources/openai-community-ft-or-not]]

### FutureAGI, RAG versus Fine-Tuning

FutureAGI frames RAG as a runtime knowledge system and FT as a behavior system. It recommends RAG when data changes, citations matter, the corpus is large, permissions must be applied at query time, or labeled examples are scarce. It recommends FT when a narrow stable task needs consistent format, tone, reasoning pattern, or lower per-call cost.

The source proposes evaluating RAG with context relevance, context recall, context precision, faithfulness, answer relevance, and answer correctness. It proposes exact match, F1, code execution accuracy, faithfulness, task adherence, and custom rubrics for FT. It recommends a shared held-out set for base, RAG, FT, and hybrid systems. Its sample evaluator code is an illustration of this workflow, not an independent benchmark.

[[sources/futureagi-rag-vs-ft]]

### Scalacode, RAG versus Fine-Tuning

Scalacode reports experience across more than 800 production AI systems and describes the core split as a knowledge problem versus a behavior problem. Its comparison table says RAG offers fresh knowledge, citations, and cleaner source governance, while FT offers consistent behavior and no retrieval hop. It estimates 50 to 500 milliseconds of retrieval overhead and suggests 500 to 5,000 high-quality labeled examples for many FT projects.

Its decision rules are specific. Dynamic product catalogs, customer records, news, and frequently changing policies belong in RAG. Stable focused corpora may support either method. Large corpora favor RAG. Brand voice, fixed JSON, decision protocols, and repeated domain behavior favor FT. It recommends the hybrid pattern for systems with both live knowledge and stable behavior.

The source also gives delivery estimates of roughly 7 to 10 weeks for RAG and 9 to 14 weeks for FT in its comparison. These are consulting estimates and depend heavily on data readiness, security, integrations, and eval requirements.

[[sources/scalacode-rag-vs-ft]]

### Kunal Ganglani, Fine-Tuning versus RAG versus Prompt Engineering

Ganglani recommends prompt engineering first, RAG for dynamic or proprietary knowledge, FT for behavior, and a hybrid for high-stakes domains. The article claims that stronger 2026 base models handle many classification, extraction, and structured-output tasks through prompting alone. Treat its percentages as opinion or experience, not controlled evidence.

The RAG stack described includes embeddings, retrieval, optional reranking, and an LLM. The author reports from a Walmart conversational-commerce system that retrieval precision affected answer quality more than model selection. The article gives a 5% to 10% quality drop when swapping GPT-4 for GPT-3.5 in one experience and a much larger quality loss when retrieval precision degraded. These are case-specific observations.

Its comparison table gives prompt engineering no incremental infrastructure, RAG a typical 100 to 300 millisecond retrieval impact, FT no retrieval impact at inference, and hybrid the combined retrieval impact. It estimates 500 to 10,000 labeled examples for FT, 1.3x to 1.8x inference cost for RAG after retrieval costs, and 60% to 80% FT cost reductions from LoRA and QLoRA. These numbers require local measurement.

The source gives a production sequence: start with prompts and evals, add RAG for missing knowledge, fine-tune for persistent behavioral gaps, and combine both when the system needs current facts and stable behavior.

[[sources/kunal-ft-vs-rag-prompt]]

## Source Coverage Table

| Source | Source class | Main data preserved in this dossier | Evidence weight |
|---|---|---|---|
| 2604.23267 | Academic experiment | 18 models, six families, 0.5B to 13B, formal languages, 32 examples, 50 FT epochs, AUC discrimination | High, narrow task |
| 2305.16938 | Academic experiment | OPT 125M to 30B, MNLI, RTE, HANS, QQP, PAWS-QQP, 2 to 128 examples, ten seeds | High, few-shot tasks |
| 2312.05934 | Academic experiment | Llama2, Mistral, Orca2, MMLU, current events, 910 questions, Wikipedia, FAISS, bge-large, k 0 to 5 | High, knowledge injection |
| 2504.14117 | Survey | PEFT taxonomy, LoRA, adapters, prompt tuning, BitFit, limitations, resource tradeoffs | High for taxonomy |
| 2503.12016 | Survey | Federated prompts, adapters, selective tuning, heterogeneity, privacy, communication, personalization | High for taxonomy |
| 2305.11038 | Academic experiment | Meta-function pretraining, instruction plus demonstrations plus text, four few-shot NER datasets, type anonymization | High, NER task |
| ACL 2023.779 | Academic publication | Matched few-shot FT and ICL comparison and bibliographic record | High, same study publication |
| Anthropic glossary | Official docs | Context, tokens, RAG, FT, RLHF, latency, TTFT, Claude API constraint | High for terminology |
| OpenAI optimization | Official docs | Eval, prompting, retrieval, FT, DPO, RFT, distillation optimization loop | High for workflow |
| OpenAI FT hub | Official docs | Data preparation, job creation, monitoring, evaluation, deployment | High for workflow |
| Google Cloud SFT | Official docs | Annotated pairs, full FT versus PEFT, LoRA, use cases, dynamic-data caveat | High for workflow |
| Google tuning docs | Official docs | Gemini tuning setup, datasets, jobs, evaluation, deployment | High for capability |
| Google AI Studio | Official docs | Gemini tuning through AI Studio and API workflow | High for capability |
| Hamel valuable | Practitioner | Eval prerequisite, syntax, style, rules, Honeycomb, ReChat | Medium for practice |
| Hamel notes | Practitioner index | Dataset, cleaning, VRAM, tokenization, formatting note inventory | Low until linked notes are read |
| Parlance course | Practitioner course | Data curation, failure analysis, splits, eval loop | Medium for practice |
| Freddy Boulton | Practitioner | Four FT triggers, proprietary language, data advantage, latency and cost | Medium for practice |
| Aishwarya Srinivasan | Practitioner | Form versus facts, prompt toolbox, LoRA and QLoRA, adaptation spectrum | Medium, estimates caveated |
| Big Data Boutique | Practitioner | Prompt to RAG to FT to distill, SFT, DPO, ORPO, RFT, operational tax | Medium, current opinion |
| Winder.AI | Practitioner | 80% RAG default claim, stack, cost ranges, adapter guidance | Medium, estimates caveated |
| ClaudeGuide | Practitioner | Claude alternatives, JSON schema, prompt caching, cost example | Medium for workflow |
| PromptHub Medprompt | Practitioner | Inference strategy, decomposition, multiple paths, reasoning and selection | Medium, case framing |
| PromptHub comparison | Practitioner | Baseline, evals, reversibility, behavior versus knowledge | Medium for workflow |
| OpenAI Community | Practitioner discussion | Evals, data quality, failure analysis, anecdotal FT criteria | Low to medium |
| FutureAGI | Practitioner | Six RAG metrics, FT metrics, shared comparison loop, hybrid | Medium, tooling-linked |
| Scalacode | Practitioner | 800-plus systems claim, 50 to 500 ms, 500 to 5,000 examples, delivery estimates | Medium, experience report |
| Kunal Ganglani | Practitioner | Prompt first, RAG stack, hybrid, cost ranges, Walmart observations | Medium, experience report |

## Bottom-Line Research Position

The evidence supports a layered decision. First test prompting and ICL because they are fast, reversible, and reveal whether the task specification is clear. Add RAG when the system needs external, private, current, permissioned, or citable information. Fine-tune when the failure is behavioral, stable, repeated, and measurable, and when the team can provide representative examples. Use PEFT to reduce training and deployment cost. Use federated tuning when data cannot be centralized and the organization accepts the added aggregation and privacy machinery.

For a serious FT versus ICL experiment, use the same base family, model scale, examples, context budget, compute accounting, tuning effort, random seeds, and evaluation protocol. Report both in-distribution and out-of-distribution results. For a product decision, compare prompt, RAG, FT, and hybrid systems on one held-out set and include quality, latency, cost, update speed, provenance, governance, and rollback effort.
