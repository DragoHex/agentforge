Standard RAG compresses passages into single vectors. That works for simple lookups. It breaks when queries require connecting facts across documents or tracing a causal chain.

Six architectures, each fixing a specific failure mode:

Hybrid RAG (BM25 + dense, fused via RRF) handles mixed jargon and natural-language queries. Solid production baseline.

ColBERT keeps per-token embeddings and applies MaxSim at retrieval time. Precise disambiguation for legal and biomedical text.

RAPTOR builds a recursive summary tree. Pulls specific facts and thematic summaries together. Best for long-document synthesis.

HyDE generates a hypothetical answer first, then embeds it. Bridges vocabulary gaps between user phrasing and corpus terminology.

GraphRAG extracts entity-relationship triples and turns retrieval into graph traversal. 40%+ recall improvement on multi-hop causal queries. High upfront construction cost.

Agentic Self-RAG adds a self-critique loop: re-routes if evidence is weak. High fidelity, high latency.

The router matters as much as any individual architecture. Correct query classification drives most of the accuracy gain.

For a deep dive, read it on Substack.

#RAG #LLM #KnowledgeGraph
