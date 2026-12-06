# Comparison Framework

Fine-tuning, in-context learning, and RAG solve different adaptation problems. A fair comparison must first state what is being adapted: behavior, information, or the inference procedure.

## Definitions

**In-context learning** means the model receives instructions, examples, retrieved snippets, or demonstrations inside the prompt. The base model stays unchanged. See [[icl-research]] and [[sources/2604.23267]].

**Fine-tuning** means additional training changes the model weights or trainable adapters. The prompt can become shorter because some behavior moves into the model. See [[fine-tuning-research]] and [[sources/openai-fine-tuning-hub]].

**RAG** means the system retrieves external information and adds it to the prompt. The model remains grounded in an external corpus at inference time. See [[rag-knowledge-injection]].

## Mechanism Table

| Method | What changes | Data at inference | Main cost | Package evidence |
|---|---|---|---|---|
| ICL | Prompt contents | Demonstrations or retrieved text | Tokens, latency, context budget | [[sources/2305.16938]], [[sources/2604.23267]], [[sources/2305.11038]] |
| Fine-tuning | Weights or trainable adapters | Usually only the user request | Training, validation, hosting, refresh | [[sources/2305.16938]], [[sources/2604.23267]] |
| RAG | Retrieval context | External corpus plus query | Indexing, retrieval, reranking, context | [[sources/2312.05934]] |
| Hybrid | Weights plus retrieved context | External corpus plus query | Combined operations and evaluation | [[sources/2312.05934]] |

## Decision Table

| Need | Best First Move | Why |
|---|---|---|
| Test a new behavior quickly | ICL | No training run, fast iteration |
| Inject current facts | RAG | Knowledge can update without retraining |
| Make output format stable | Fine-tuning | The behavior becomes learned, not repeatedly explained |
| Reduce repeated prompt cost at high volume | Fine-tuning or distillation | Training cost may be recovered through shorter calls or a smaller model |
| Personalize on private local data | Federated or local PEFT | Data movement can be limited |
| Handle domain terminology in extraction | ICL or fine-tuning | ICL is flexible, fine-tuning helps if labels and schema are stable |
| Match a house style | Fine-tuning | Style is behavioral, not factual |
| Use tiny labeled data | ICL first | Several fair-comparison papers show ICL remains competitive |

## Fair Research Protocol

1. Define the task and adaptation budget before running either method.
2. Give both methods the same examples, labels, and model family where possible.
3. Account for fine-tuning training compute and ICL inference compute. Do not call one free because its cost occurs at a different stage.
4. Tune both sides. FT needs learning rate, epochs, checkpoint selection, and seeds. ICL needs example selection, order, format, repetition, and decoding settings.
5. Use a common metric that does not reward one method's input format. The formal-language paper uses valid-versus-invalid discrimination for this reason.
6. Report in-distribution and out-of-distribution results separately. Add prompt sensitivity, seed variance, latency, cost per correct answer, and failure categories.

## Evaluation Axes

- Accuracy on held-out data.
- Robustness across prompt variants.
- Cost per correct answer.
- Latency under production traffic.
- Maintenance cost when labels, facts, or policy changes.
- Debuggability when outputs fail.
- Data governance and privacy constraints.

## Main Trade-off

ICL keeps adaptation outside the model. Fine-tuning moves adaptation into the model. RAG keeps knowledge outside the model.

That distinction matters. A prompt can be inspected and changed in minutes. A retrieval corpus can be updated in minutes. A fine-tuned model usually needs data preparation, training, evaluation, rollout, and rollback planning.
