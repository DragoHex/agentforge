# Agentic RAG: A Complete Teaching Guide

## Learning Objectives
* Identify the operational differences between Vanilla RAG and multi-agent agentic frameworks.
* Map the iterative feedback loop between a Sufficient Context agent and Query Rewriters.
* Evaluate how cross-corpus retrieval manages information islands to solve complex, multi-hop queries.

## Prerequisites
The reader should understand basic Large Language Model (LLM) capabilities and standard Retrieval Augmented Generation (RAG). Familiarity with the concept of hallucination in non-grounded AI responses is beneficial.

## Core Concept
Agentic RAG moves beyond simple document retrieval by implementing a research department architecture. Instead of fetching matching documents for a query once, it plans pathways to discover missing facts across disconnected data silos. This systemmatic exploration ensures that the final response is grounded in sufficient context rather than relying on the first search result.

## Algorithm / Mechanism Walkthrough
The workflow functions as an organized committee of specialized agents. It breaks down high-level queries into simple tasks and loops until all information pieces are found.

### The Research Department Workflow:
1. **Roots/Planner Agent**: Receives the complex user query. It decides which specific domains (like finance, clinical notes, or logs) require attention to answer the prompt. 
2. **Query Rewriter**: Transforms natural language into precise search queries. This turns subjective human phrasing into objective database keywords.
3. **Search Fanout Agent**: Executes multiple searches simultaneously across several different data sources. It gathers raw text chunks for each query path.
4. **Sufficient Context Agent (The Quality Inspector)**: Analyzes the findings before any answer is allowed to be written. It performs three specific checks:
    *   **Snippet Evaluation**: Reads the actual text found in segments of the databases. 
    *   **Draft Review**: Evaluates a rough intermediate response against the original query parameters as well as the retrieved snippets.
    *   **Missing Pieces Analysis**: Identifies exactly which parts of the source query was not addressed by the current data. It generates an Insufficient Context signal with specific feedback for missing units.
5. **Iteration Loop**: If context is insufficient, the system loops back to step 2. The Query Rewriter uses the Feedback log from the Inspector to create new targeted searches for the specifics that were missed.
6. **Synthesis Agent**: Once the Inspector confirms sufficient data exists, this agent summarizes all relevant information into a clean and audited final response.

![Diagram](teaching-visuals/mermaid-05d9f0a4.png)

## Technical Deep Dive  

### 1. Multi-Agent Planning and Decomposition
Large enterprise queries are often composite in nature. They contain multiple instructions such as requirements for both a budget list and a timeline schedule. A single search cannot fulfill this request because the information lives in different buckets. The Planner Agent analyzes the instruction to find these logical units. It delegates work by identifying that Project X involves three distinct areas of interest. This decompositive strategy prevents most systems from failing on complex queries simply because they tried to solve an entire cluster of questions as a single search record.

### 2. Query Rewriting and Information Reach
The gap between human intent and database performance is huge. A user might ask "What's up with Project X?". This query fails in a standard retrieval engine because it lacks specific metadata markers. The Query Rewriter transforms this into structured queries like "Status report for Project X Q3" or "Key blockers for Project X team." By refining the search phrase, the system creates better entry points for the Search Fanout agent to find relevant chunks across multi-source domains.

### 3. Sufficient Context: Breaking the Hallucination Loop
Most RAG systems fail when a query is answered partially. They have no mechanism to notice that missing data exists. Our innovation adds an inspector at the end of each search loop. This agent does not just look for answers. It actively checks if enough numbers or names are present in the retrieved text chunks based on the prompt requirements. By identifying Missing Pieces before synthesis, it forces a secondary search instead permitting the LLM to hallucinate details about the missing data or provide an incomplete and misleading response.

### 4. The Iterative Feedback Logic
The system uses specific logic for why context was insufficient. Instead of a generic error notice the Sufficient Context agent generates a qualitative feedback log. For example, it might note that while it found medications and diet info, it missed allergy records from clinical notes. This specificity becomes the seed for the Query Rewriter to generate new queries. The system continues this loop until the items on the checklist are fulfilled or the source is checked exhaustivesly.

```mermaid
sequenceDiagram
    participant R as Query Rewriter
    participant S as Searcher Agent
    participant I as Inspector Agent (Sufficient Context)

    Note over R,I: Iteration Loop Started
    R}->>S: New Targeted Queries
    S--->>I: Raw Data Snippets Found
    Note over I: Analysis of Gaps
    I-->>R: "Insufficient" Signal + Feedback Log
    loop until context is sufficient
        R--->>S: Revised Target Queries (based on feedback)
        S--->>I: New Search Results found
        I{-}
    end
```

## Benchmark Results
The agentic workflow was tested against the FramesQA dataset (824 queries, 2676 PDFs). Below is the performance breakdown for cross-corpus retrieval versus its single-source counterparts.

| Method | Metric | Value | Notes |
| ------- | ------ | ----- | ------ |
| Agentic RAG Accuracy | Factuality Percentage | 90.1% | Correct answers on multi-hop research queries. |
| Latency Difference | Delay Delta | <3% | Minimal penalty for the reasoning loop overhead. |
| Relative Gain (vs Vanilla) | Dataset Accuracy Increase | ~34% | Improvement in groundedness and factuality numbers. |

## Practical Example
Consider a medical discharge query: "What are the medications, diet restrictions, and allergies for John Doe? Do not include emergency department visits." 

The system identifies three needed buckets: Pharmacy, Nutrition, and Clinical Notes. It rewrites the prompt into precise queries for medicines, low-sodium diet lists, and allergy histories. The RAG agent searches these silos. The Sufficient Context Agent discovers that it has the medications and verified dietary data but identifies a gap in evidence regarding allergies. 

Because of this missing pieces analysis, it triggers an iteration loop. The Query Rewriter creates a secondary search for "histories of reactions" or "allergy warnings." The RAG agent finds these records in clinical notes. Once all three requirements are fulfilled, the Synthesis Agent provides a grounded final summary for the physician without any filler content regarding non-relevant data.

## Visual Walkthrough
<!-- AI-IMAGE: A diagram showing common sense and how research happens across domains -->


![Reliability Comparison](teaching-visuals/reliability_bar.png)

## Ablations & Analysis
The removal of the **Sufficient Context** agent results in a massive collapse of reliability for complex queries. Without this agent, the system behaves like "Vanilla" RAG where it sees an empty search result and either hallucinates details or gives up entirely. The multi-agent architecture ensures that accuracy is maintained even when information exists in disconnected islands of data. By removing the **Query Rewriter**, the retrieval engine loses its ability to find non-obvious documentation because human queries are often too messy for raw database syntax.

## Glossary
*   **Agentic RAG**: A multi-agent framework where agents plan and reason over search results instead of relying on single queries.
*   **Cross-Corpus Retrieval**: Searching across disparate databases or "islands" managed by separate teams.
*   **Humidity/Hallucination**: The act of an LLM making up plausible but false information because it lacks enough source data.
*   **Iterative Search**: A loop where the system searches, evaluates missing items, and refreshes queries until context is complete.
*   **Query Rewriter**: An agent that converts natural language into machine-optimal search terms for better retrieval accuracy.

## Key Takeaways
* Agentic RAG transforms simple retrievals into a goal oriented research operation.
* The Sufficent Context agent acts as the primary gatekeeper against hallucinations and incomplete answers.
* Query rewriting allows for higher precision when searching across multi-source enterprise databases.
* Iterative loops ensure that queries are only answered once all necessary information pieces are found.
* Multi-agent systems allow reliable information gathering from messy human phrases into structured data searches.

## Practice Exercises
1. **Identify**: Look at a prompt involving three different topics (e.g., price, shipping date, and warranty). Explain how the Root/Planner agent would decompose this query into separate tasks. 
2. **Re-write**: Take the phrase "Why was my order late?" and write two refined queries that better match common database keywords for a Logistics Searcher.
3. **Analyze Gap**: You found information on product specifications but not its shipping price. Write an "Insufficient Context" log with specific feedback to be sent back to the Query Rewriter.
