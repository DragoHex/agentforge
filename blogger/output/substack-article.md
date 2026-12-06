# Fine-Tuning Is Not a Database
### A practical way to decide between prompts, retrieval, and trained behavior

<!-- AI-IMAGE: Editorial technical illustration for a Substack article titled Fine-Tuning Is Not a Database. Show three distinct but connected systems around a language model. On the left, a prompt with demonstrations entering a frozen model. In the center, a retrieval pipeline bringing fresh documents from an external knowledge store into the model context. On the right, training examples updating a model through a small adapter. Use a restrained ivory, charcoal, clay, and olive palette, clean geometric forms, subtle paper texture, no readable text, no logos, no sci-fi glow, wide horizontal composition with clear negative space for a headline. -->

A controlled formal-language study tested 18 open models from six families, ranging from 0.5B to 13B parameters. Fine-tuning was more stable for in-distribution pattern learning. That does not make it the universal winner.

The useful question is not “Should we fine-tune?” It is “Which part of the system needs to change?”

Fine-tuning updates base parameters or trains auxiliary parameters such as adapters. In-context learning changes the prompt. Retrieval augmented generation exposes external evidence at inference time. These are useful engineering boundaries, not exclusive categories. Fine-tuning can encode domain knowledge, while RAG can retrieve behavioral rules and examples.

## The expensive mistake is choosing the wrong variable

Teams often reach for fine-tuning when a model needs better product facts. That is a mismatch. A model can learn yesterday’s catalog, policy, or API documentation and still be wrong after the source changes.

RAG is built for that problem. It retrieves external text at request time and inserts it into the prompt. A policy update can change the corpus without a new training run. Retrieved text creates provenance, but it does not prove that the model used the passage, that the source is authoritative, or that a citation entails the answer.

Fine-tuning can address a different problem. It is useful when the model sees the right information but repeatedly produces the wrong form or behavior. A fixed JSON schema, a house style, a refusal pattern, a niche syntax, or a stable extraction routine can become more reliable when learned from representative examples. It cannot guarantee valid JSON or safe refusals. Structured decoding, schema validation, tool calling, and safety or preference tuning may be better controls for particular failures.

Prompts remain the cheapest experiment. They are fast to change and easy to compare, though provider-specific schemas, tool formats, tokenization, and decoding controls can reduce portability. They also expose whether the team has an evaluation problem. If nobody can say what a good answer looks like, training will not repair the product.

The three methods often form a useful division of labor. Prompt the request. Retrieve changing facts. Train behavior that must stay stable. The boundary should be tested against the product’s data and failure modes.

## What actually changes inside the system

In-context learning keeps the base model fixed while demonstrations teach a task at inference time. More broadly, context conditioning also includes instructions, retrieved snippets, tool results, and output schemas. This can work well when the task definition changes by customer or project. MetaNER is a specific example, but its result depends on meta-function pretraining that explicitly injects in-context NER ability into the model. It should not be generalized to every ordinary base model.

Its flexibility has a price. Demonstrations consume tokens. Their order matters. Their formatting matters. The number of examples matters. A formal-language study tested one, two, four, eight, and sixteen repetitions inside a context limit of 32 examples. Repetition could hurt because it consumed room for useful signal.

Fine-tuning moves some of the adaptation into model weights or trainable adapters. The request can become shorter. A stable behavior does not need to be explained from scratch every time.

That movement is powerful, but it creates a lifecycle. Someone must prepare examples, define a validation split, train, select a checkpoint, run regression tests, deploy, monitor, and plan a rollback. The quality of the final model depends on the data. Contradictory labels and narrow examples are not harmless noise. They teach contradictions and narrow behavior.

RAG keeps a source corpus outside the model. A typical pipeline chunks documents, embeds them, retrieves candidates, reranks them, assembles a context, generates an answer, and checks citations. Every stage can fail. Retrieval gives the model a chance to use inspectable evidence. It does not establish context usage, source authority, or answer faithfulness by itself.

<!-- AI-IMAGE: Technical editorial diagram showing the difference between in-context learning, retrieval augmented generation, and fine-tuning. Use three horizontal lanes that converge on the same language model. Lane one shows demonstrations entering a prompt. Lane two shows documents moving from a searchable knowledge base through retrieval and reranking into the context. Lane three shows labeled examples flowing through an adapter training step into model parameters. Clearly show that prompts and retrieved context are runtime inputs, while fine-tuning happens before inference. Minimal vector style, ivory background, clay highlights, olive for validated paths, charcoal lines, no readable labels, no logos. -->

```mermaid
flowchart TD
    A[User request] --> B[Prompt layer]
    B --> C{External facts needed?}
    C -->|Yes| D[Retrieve and rerank documents]
    C -->|No| E[Use request context]
    D --> F[Model generation]
    E --> F
    F --> G[Schema, quality, and citation checks]
    H[Stable behavior examples] --> I[Fine tune or train adapter]
    I --> F
```

> “Fine-tuning moves adaptation into the model. RAG keeps knowledge outside the model.”

That single distinction is more useful than a ranking table that pretends the methods compete on one axis.

## The evidence favors narrower claims

The strongest academic evidence does not produce one winner. It shows why the answer changes.

Mosbach and colleagues compared pattern-based fine-tuning and ICL under matched model family, parameter count, example count, and data seeds. They used seven OPT models from 125M to 30B parameters, with 2, 16, 32, 64, or 128 examples, multiple patterns, and ten data seeds. Under fair controls, both methods showed large variance and often similar performance. Fine-tuning frequently matched or exceeded ICL, including out-of-domain cases.

That result corrects a common comparison error. If a large ICL model is compared with a much smaller fine-tuned model, the model scale can explain the outcome. The adaptation method gets the credit or blame for a difference it did not cause.

The formal-language study used a different control. It tested 18 open models from six families, from 0.5B to 13B parameters, with three random seeds. Fine-tuning ran for 50 epochs. ICL repeated demonstrations over 1, 2, 4, 8, or 16 repetitions, with a common context limit of 32 examples.

Fine-tuning had higher proficiency on in-distribution generalization. Both methods performed similarly on out-of-distribution languages, and both generalized mainly to languages close to the training language. ICL varied sharply by model family, vocabulary, and model size. Fine-tuning was more stable across those changes.

The study isolated syntax. It did not test product behavior, factual knowledge, or current provider APIs. Its result supports a claim about controlled pattern learning. It does not support “fine-tuning always wins.”

The knowledge-injection study gives a different answer because it asks a different question. Ovadia and colleagues compared unsupervised fine-tuning and RAG using Llama2-7B, Mistral-7B, and Orca2-7B. The evaluation used five MMLU subjects and 910 verified multiple-choice questions, along with current events from August to November 2023. Retrieval used bge-large-en embeddings, FAISS, zero to five retrieved chunks, and both zero-shot and five-shot prompts.

RAG consistently beat the base model and unsupervised fine-tuning on the tested knowledge tasks. It was especially strong on current events. Unsupervised fine-tuning plus RAG sometimes improved further, but not consistently. The study does not establish the same result for supervised instruction tuning, preference optimization, DPO, or reinforcement fine-tuning. Within this study, unsupervised fine-tuning could degrade performance on new facts.

The meaning is practical. If the question is “What does the current policy say?” retrieval has a natural advantage. If the question is “How should every answer be formatted?” training may have a natural advantage.

## When the smaller intervention wins

A support team with unstable answer quality may not need a training run. It may need better demonstrations, a strict schema, a retrieval filter, or a grader that catches unsupported claims.

Prompt engineering can produce large gains when the base model already knows the relevant material. Medprompt-style inference strategies are a useful warning against premature training, but the supplied Medprompt source is practitioner guidance rather than a controlled comparison. It does not prove that prompting remains best at every scale or traffic volume. It shows that the first experiment should be cheap.

RAG also has a failure pattern that looks like a model problem. A poor chunking strategy can split a definition from its exception. A weak retriever can miss the right page. A reranker can be absent. The prompt can contain five plausible but conflicting passages. The model then produces a fluent answer from bad context.

Fine-tuning has its own false positives. A training set can make a demo evaluation look excellent because the examples share surface wording with the test set. A narrow label policy can collapse under real user variation. A model can learn style while losing factual performance. PEFT makes the training run cheaper, but it does not make the data representative.

The fair test measures more than accuracy. Track robustness across prompt variants, latency, cost per correct answer, maintenance effort, data governance, debuggability, and failure category. A two point quality gain may not matter if it doubles token cost or makes every policy update a retraining event.

## The hybrid system is often the honest answer

<!-- AI-IMAGE: Production architecture illustration for a retail AI assistant. Show a shopper request entering a prompt layer, current inventory and policy documents passing through a secure retrieval and reranking service, and a behavior adapter controlling response style and structured output. Include a visible authorization boundary before retrieved content reaches the model, followed by citation checks and JSON validation after generation. Use a clean systems diagram style with ivory, charcoal, clay, and olive colors, no readable text, no brand logos, no decorative server room imagery. -->

Consider a fashion retailer. Inventory, prices, sizes, and return rules change every day. Brand voice and JSON structure should not.

Start with a prompt and a held-out set of shopper questions. Add RAG for inventory and policy. Save document IDs with retrieved chunks. Require citations for product facts. Measure unsupported product claims separately from schema violations.

If the assistant retrieves the correct products but keeps breaking the schema, first test structured decoding, schema validation, and tool calling. Fine-tuning may improve compliance when the failure persists. If it retrieves irrelevant products, fix chunking, embeddings, reranking, or access filters. If the shopper asks for a temporary preference, keep it in the prompt.

Now the architecture has a tested division of responsibility. RAG can supply changing facts, rules, and examples. Fine-tuning can supply stable form or behavior. The prompt supplies the request-specific choice. A retrieval result can still influence behavior, and a tuned model can still contain domain knowledge, so the evaluation must test the actual boundary.

PEFT can make the behavioral layer practical. The survey literature covers adapters, LoRA, BitFit, prompt tuning, prefix tuning, quantization-aware methods, and hybrid routing. These methods usually reduce trainable parameters, memory, and adapter storage. They do not uniformly reduce inference latency, total compute, or operational complexity. Adapters can add serving overhead, and a new base model still requires compatibility tests. They also face overfitting, forgetting, limited interpretability, and uneven transfer across architectures.

Federated fine-tuning helps when raw data must stay across clients. It does not automatically make the updates private. Secure aggregation, differential privacy, access control, and threat modeling remain separate decisions.

The right first move is usually simple. Define an eval. Try the prompt. Add retrieval for facts. Train only the behavior that survives those tests. Then compare the complete system costs, including the work hidden outside the model call.

## The mathematical boundary between the methods

Let a base language model define a conditional distribution over an answer, written as (p_{\theta}(y \mid x)), where (x) is the request and \(\theta\) is the frozen parameter set.

In-context learning adds a context set (C) containing demonstrations, retrieved passages, tool outputs, or extra instructions. The model computes something closer to (p_{\theta}(y \mid x, C)). The parameters stay fixed. The adaptation is a property of the input to one call.

Fine-tuning changes the parameters. Given training pairs ((x_i, y_i)), supervised fine-tuning minimizes a loss such as:

```text
L(theta) = - sum over i of log p_theta(y_i | x_i)
```

The exact objective and masking policy matter. A chat fine-tuning dataset can teach the model to predict assistant tokens while ignoring parts of the prompt. A completion dataset can expose a different token distribution. Two teams can use the same examples and obtain different behavior because their templates, masking, learning rate, epochs, or checkpoint selection differ.

Parameter efficient fine-tuning updates a small subset of parameters or adds trainable modules while leaving most of the base model unchanged. In a LoRA-style layer, the effective weight can be represented as:

```text
W' = W + (alpha / r) B A
```

where (W) is the frozen matrix, (A) and (B) are low-rank trainable matrices, (r) is their rank, and (alpha) is a scaling factor. The rank controls the capacity of the update. A small rank reduces memory and adapter size, but can underfit a behavior that requires a larger change. A large rank increases capacity and can increase overfitting and deployment cost.

In a vanilla RAG setup, the base generator and retriever remain unchanged, and the source corpus stays outside the model weights. Given a query (q), an embedding function (e), and a document collection (D), a retriever selects candidates using a similarity function such as:

```text
score(q, d) = similarity(e(q), e(d))
```

The system then passes selected documents (d_1, d_2, ... d_k) to the generator. The model is still responsible for interpreting the text, resolving conflicts, obeying instructions, and deciding whether the evidence supports an answer. Retrieval improves access to evidence. It does not outsource reasoning or verification.

This boundary explains why the methods combine cleanly. A tuned model can generate a stable schema while RAG supplies the current source passages. A prompt can specify a one-off preference without changing either the adapter or the index.

## Why retrieval quality is a separate model problem

<!-- AI-IMAGE: Close editorial illustration of a retrieval augmented generation pipeline. Show messy source documents being ingested, split into chunks, converted into vectors, filtered by tenant and permissions, ranked by relevance, assembled into a compact context, and passed to a language model. Include a few distractor documents fading away and one authoritative passage highlighted. Use a precise technical style, ivory background, charcoal structure, clay for retrieval operations, olive for verified evidence, no readable text, no logos. -->

The phrase “we use RAG” hides several learned and engineered components. A production pipeline usually has at least these stages:

1. Ingestion converts files, pages, tables, and metadata into normalized records.
2. Chunking decides which text travels together. A chunk that separates a rule from its exception can be semantically misleading even when retrieval is accurate.
3. Embedding maps queries and passages into a vector space. The space reflects the embedding model’s training distribution, not the organization’s exact terminology.
4. Candidate retrieval selects passages by vector similarity, lexical matching, metadata filters, or a hybrid of these.
5. Reranking examines the query and candidate passage together and produces a more task-specific order.
6. Context assembly decides which passages fit within the model’s token budget and how they are labeled.
7. Generation produces an answer conditioned on both the user request and the assembled context.
8. Authorization and tenant filters must constrain retrieval and context assembly before generation. Verification then checks citations, structured fields, permissions, and unsupported claims as defense in depth.

An error at each stage has a different remedy. If the right document never enters the candidate set, prompt wording cannot reliably recover it. If the right passage is retrieved but buried below irrelevant chunks, reranking or retrieval limits may help. If the context contains conflicting versions, metadata and freshness filters matter. If the model quotes the passage but draws an unsupported conclusion, a generator prompt or a claim-level evaluator may be needed.

This is why RAG evaluations should separate retrieval metrics from answer metrics. Recall at (k) asks whether a relevant passage appears in the first (k) candidates. Precision at (k) asks how much of that candidate set is relevant. Mean reciprocal rank rewards a relevant passage appearing early. These metrics diagnose retrieval. Exact match, supported-claim rate, citation precision, and task-specific graders diagnose the final answer.

The knowledge-injection study varied retrieved chunks from zero to five and found that the best chunk count was not stable. That is a warning against treating (k) as a universal constant. More context can add evidence, but it can also add distractors, consume tokens, and increase time to first token.

## Why fine-tuning quality is a data-distribution problem

<!-- AI-IMAGE: Technical editorial illustration of fine-tuning as dataset design rather than magic model training. Show diverse production failures entering a curated dataset, then a train and validation split, a small adapter attached to a frozen base model, and an evaluation loop returning errors to the dataset. Include examples of missing fields, conflicting labels, and distribution shift as abstract symbols without readable text. Use a calm ivory, charcoal, clay, and olive palette, clean flat shapes, no logos, no glowing brain imagery. -->

Fine-tuning does not simply add facts or instructions. It changes the probability of token sequences under the training distribution. The relevant question is whether that distribution covers the errors the product must avoid.

Suppose a structured extraction system fails in three ways. It omits a field, confuses two labels, and emits prose outside the JSON object. A useful dataset needs examples that expose each failure, including examples with long inputs, ambiguous wording, missing values, and multiple valid entities. A dataset made only from clean happy paths can improve training loss while leaving the production failures untouched.

The split strategy also changes the conclusion. Randomly splitting near-duplicate requests can put the same template in both training and validation. A stronger split can hold out customers, time periods, document families, or product categories. The right split depends on the expected distribution shift.

Evaluation should compare at least four systems:

| System | Purpose |
|---|---|
| Base model with a minimal prompt | Measures the starting point |
| Prompted model with the best tested instructions | Measures the cheap intervention |
| Prompted model plus retrieval | Measures external knowledge injection |
| Fine-tuned or PEFT model, with and without retrieval | Separates behavioral and factual gains |

The comparison needs fixed test cases and repeated runs when the model is stochastic. For classification, report class-level precision, recall, and F1 when imbalance matters. For extraction, score spans and fields separately. For generated answers, combine reference-based metrics with rubric or claim-level grading. A single aggregate score can hide a severe regression in refusal behavior or citation support.

The source dossier’s practitioner material makes the same point in less formal language. Supervised fine-tuning is model adaptation with product discipline. The dataset is not a clerical step before the real work. It is part of the model.

## A controlled experiment that can survive scrutiny

Assume a team wants to know whether 32 demonstrations in context outperform a LoRA adapter trained on the same 32 examples. A credible experiment fixes the following variables:

- Use the same base model family and the same parameter count.
- Use the same training examples, labels, and data seeds.
- Prevent the test set from appearing in prompts, training records, or retrieved documents.
- Match the input template as closely as the two methods allow.
- Search learning rate, number of epochs, adapter rank, and checkpoint selection for the fine-tuned method.
- Search demonstration order, example selection, formatting, repetition, and decoding for ICL.
- Use the same context limit and account for the tokens consumed by demonstrations.
- Report in-distribution and out-of-distribution test sets separately.
- Repeat runs across seeds or repeated calls and report variance, not only the best run.
- Measure quality, latency, input tokens, output tokens, training cost, serving cost, and maintenance work over a defined traffic horizon. A one-time adapter cost should be compared with recurring prompt and retrieval costs at the expected request volume.

The matched few-shot study used seven OPT models, example counts of 2, 16, 32, 64, and 128, multiple patterns, and ten data seeds. That design matters because pattern choice and data sampling can produce large swings. The formal-language study used three random seeds and a shared context limit of 32 examples. It also evaluated valid strings against edit-distance-one invalid strings instead of relying on raw generation loss.

That metric choice is technically important. Raw loss can favor one input format or encode a model’s prior over the language rather than its ability to discriminate valid from invalid strings. A common decision boundary makes the two adaptation methods easier to compare.

The lesson generalizes beyond formal languages. If a metric rewards longer prompts, or rewards a model for repeating retrieved text, it may measure the interface rather than the capability. Build metrics around the product decision.

## Cost is a distribution, not a single price

Fine-tuning moves cost earlier in the lifecycle. A team pays for data creation, cleaning, training, validation, model storage, deployment, monitoring, and refresh. Inference can become cheaper if prompts shorten, a smaller model is sufficient, or repeated instructions no longer consume tokens.

ICL moves cost into each request. Demonstrations increase input tokens and can raise latency. The cost is easy to overlook when a prototype has low traffic. At high volume, repeated context can dominate the bill and constrain time to first token.

RAG adds ingestion and retrieval operations. Embeddings, index storage, reranking, query filtering, context assembly, and citation validation all become part of the service. It can still be the cheaper choice when facts change often because the alternative is repeated retraining and revalidation.

The practitioner dossier estimates US$50 to US$500 for a LoRA run on a 7B to 13B model and US$10 to US$200 for an OpenAI GPT-4o-mini fine-tuning job, depending on data size. It also estimates one to two weeks of senior engineering time for 1,000 clean labeled examples. These are not universal prices. They are reminders that the hidden cost is often the dataset.

The useful production metric is cost per correct, supported answer. A method with lower cost per request can still lose if it requires more retries, human review, unsupported-claim handling, or manual data refresh.

## What the evidence does not establish

The academic sources support narrow conclusions. The formal-language paper tests syntax, not a general assistant. The matched few-shot study uses OPT models and classification or paraphrase tasks, not current proprietary APIs. The knowledge-injection paper studies unsupervised fine-tuning, not instruction tuning, preference optimization, or reinforcement fine-tuning.

The PEFT and federated sources are surveys. They organize methods and failure modes, but they do not make every adapter method equivalent. Provider documentation establishes available workflows. It is not independent evidence that a provider’s fine-tuning path beats its prompt or retrieval path.

The dossier also includes practitioner estimates about cost, trainable parameter percentages, and quality relative to full fine-tuning. Those numbers can guide an experiment. They should not be copied into a business case without workload-specific measurements.

Avoid three claims. ICL does not always generalize better. Fine-tuning does not always win. RAG does not eliminate hallucinations. The stronger technical position is conditional and testable.

The 18-model formal-language result is useful precisely because it resists a slogan. Fine-tuning was more stable for one kind of pattern learning over held-out formal languages. RAG was stronger for the tested knowledge injection task. ICL remained valuable when the task specification arrived with the request, under the specific model and pretraining conditions that supported that capability.

Choose the variable that is actually wrong. That decision will save more time than another round of model shopping.

## References

[Fair Comparison of Fine-Tuning and In-Context Learning](https://arxiv.org/abs/2305.16938)

[Fine-Tuning and In-Context Learning for Formal Languages](https://arxiv.org/abs/2604.23267)

[Fine-Tuning or Retrieval? Comparing Knowledge Injection Methods](https://arxiv.org/abs/2312.05934)

[Parameter-Efficient Fine-Tuning Survey](https://arxiv.org/abs/2504.14117)

[Federated Fine-Tuning Survey](https://arxiv.org/abs/2503.12016)

[Learning In-context Learning for Named Entity Recognition](https://arxiv.org/abs/2305.11038)

[Prompt Engineering versus Fine-Tuning: The MedPrompt Breakthrough](https://www.prompthub.us/blog/prompt-engineering-vs-fine-tuning-the-medprompt-breakthrough)
