
## RAG Architecture Flowchart

```mermaid
graph TD
    A[User Query] --> B{Router Agent}
    B -->|Factual or Keyword| C[Hybrid Retrieval (RRF)]
    B -->|Vocabulary Gap| D[HyDE Generation]
    B -->|Long Document Synthesis| E[RAPTOR Tree Walk]
    B -->|Causal Multi-hop| F[GraphRAG Path Traversal]
    B -->|Complex Multi-step| G[Agentic Self-RAG Loop];

    subgraph Retrieval Methods
        H1(Hybrid) -- RRF Fusion --> M;
        I <-.:: Embedding .-> D;
        J[Leaf and Parent Context Layers] --> E;
        K[Verified Edge Pathfinding] --> F;
        L[Self-Critique Loop & Validation] --> G;
    end

    M(Final LLM Prompt Concatenation) --> N[Generated Answer];
```