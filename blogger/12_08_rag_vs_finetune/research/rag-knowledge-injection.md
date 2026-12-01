# RAG and Knowledge Injection

RAG and fine-tuning get confused because both can improve domain performance. They work through different mechanisms.

## Central Evidence

[[sources/2312.05934]] compares RAG and unsupervised fine-tuning for knowledge injection. It is the anchor source because it measures previously seen knowledge and post-cutoff current events separately.

RAG gives the model external context at inference time. Fine-tuning changes model behavior before inference.

In that study, RAG consistently beats FT across the selected MMLU subjects and current-events questions. The setup uses cleaned Wikipedia chunks, bge-large-en embeddings, FAISS retrieval, and a search over zero to five chunks. RAG with the base generator is usually better than FT alone. FT plus RAG is sometimes better, but not consistently. The result supports RAG as the default for factual corpora, policies, product catalogs, support docs, internal wikis, and anything that changes often.

## When RAG Wins

- Facts change often.
- Users need citations.
- The source corpus is large.
- The answer must reflect access permissions.
- Teams need to debug which document influenced the answer.
- The system needs partial updates without retraining.

Practitioner sources converge on this point. [[sources/bigdataboutique-rag-isnt-enough]], [[sources/futureagi-rag-vs-ft]], [[sources/scalacode-rag-vs-ft]], [[sources/winder-rag-vs-ft-2026]], and [[sources/kunal-ft-vs-rag-prompt]] all place RAG ahead of fine-tuning for factual grounding.

## When Fine-Tuning Beats RAG

RAG does not teach a model to behave. It supplies context. Retrieval can also fail through bad chunking, weak embeddings, poor reranking, missing permissions, or context overload.

If the model reads the right document but still formats poorly, misses the desired tone, ignores a label schema, or fails to follow a repeated workflow, fine-tuning may help. The issue is behavior, not missing knowledge.

## Hybrid Pattern

The strongest production pattern is often RAG plus fine-tuning, but the combined system must be evaluated as one product.

- RAG supplies current facts.
- Fine-tuning teaches how to use those facts.
- Prompting handles request-specific instructions.

Keep the boundaries clean. Store facts in the corpus. Store stable behavior in the model or adapter. Store per-request goals in the prompt. Measure retrieval quality, answer faithfulness, correctness, citation support, latency, and cost on the target workload.
