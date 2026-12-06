# Architectural Patterns for MCP Servers: An Overview

The Model Context Protocol (MCP) acts as a standardized bridge between large language models (LLMs) and external tools. It decouples the agent from the specific implementation of data sources and service integrations. A recent industry study has identified five primary architectural patterns that define how these servers are structured in production environments.

## The Five Core Patterns

Each pattern solves a recurring problem encountered when building LLM-integrated APIs.

### 1. Resource Gateway
This pattern serves as a single entry point for backend data. It exposes data as Resources, which are URI-addressed endpoints. This provides a consistent interface for the LLM while allowing the server to sanitize data and enforce access control, protecting against prompt injection.

### 2. Tool Orchestrator
When an action involves multiple steps across different systems, the Tool Orchestrator encapsulates these into a single composite tool. Instead of requiring the LLM to manage intermediate state or handle partial failures, the server manages the entire workflow and returns a final summary.

### 3. Stateful Session Server
Default MCP interactions are stateless request-response exchanges. When an application requires persistent context, such as an open file or an active database transaction, a Stateful Session Server uses a session identifier to maintain this state across multiple calls.

### 4. Proxy Aggregator
In scenarios where an agent requires capabilities from many distinct servers, a Proxy Aggregator acts as a central router. It namespaces tool names to avoid collisions and can dynamically filter the tool set to keep the context size within manageable limits for the LLM.

### 5. Domain-Specific Adapter
Existing APIs are often hostile to LLMs, featuring cryptic identifiers or complex authentication flows. This pattern wraps such APIs, providing human-readable descriptions, normalizing inputs, and enriching outputs to make the functionality accessible to the model.

## Key Architectural Insights

### The Tool-Count Accuracy Limit
There is a clear performance threshold for tool selection. Experiments indicate that accuracy begins to drop below 90% once a context contains more than 10 to 15 tools. Consequently, relying on simple static aggregation is often insufficient for large systems. Developers should implement selective tool exposure to maintain high performance.

### Transport Overhead
The choice of transport protocol (stdio versus streamable-http) is less significant than network latency. In-host communication is highly efficient, whereas cross-host deployments are dominated by network round-trip time (RTT). Architects should prioritize co-location of the server and the LLM client when latency is a priority.

## Summary Checklist for Developers

- **Avoid the "God Tool"**: Do not force a single tool to handle diverse tasks. Break them into smaller, precise tools.
- **Sanitize Everything**: Treat all data retrieved from external systems as untrusted.
- **Explain with Care**: Tool descriptions are not just documentation. They are the primary interface for the LLM. Write them with clarity and intent.
- **Log for Debugging**: Observability is critical. Log tool names, input hashes, and errors to understand how the agent is interacting with your server.
