# Agent Onboarding Guide

How to onboard new AI coding agents to AgentForge Software Factory.

---

## 1. Declarative Onboarding via `agents.yaml` (No Recompilation)

Factory loads agents dynamically from YAML configuration files.

### Configuration Hierarchy
Factory looks for configuration in two locations and merges them:
1. **Global Configuration**: `~/.factory/agents.yaml` (user-wide default agents)
2. **Local Repository Override**: `.factory/agents.yaml` (per-repo custom agents)

### `agents.yaml` Format
```yaml
# Default reviewer agent for A2A peer code review
reviewer: cursor-reviewer

# Agent adapters
agents:
  my-custom-agent:
    command: "my-agent-cli"
    args: ["--mode", "code", "--json"]
    default_tier: "fast"
    env: ["OPENAI_API_KEY", "ANTHROPIC_API_KEY"]

  gemini-cli:
    command: "/usr/local/bin/gemini-runner"
    default_tier: "frontier"
```

Once defined in `agents.yaml`, execute immediately:
```bash
./factory run -agent my-custom-agent "Implement health check probe"
```

---

## 2. Programmatic Onboarding (`AgentAdapter` Interface)

For custom Go adapters requiring bespoke IPC or SDK streaming:

### Adapter Contract
Implement the `AgentAdapter` interface in `internal/adapters/<agent>.go`:
```go
type AgentAdapter interface {
    Name() string
    Execute(ctx context.Context, cfg RunConfig) (ExecutionResult, error)
}
```

### Required Capabilities
1. **Stdout Streaming**: Stream terminal chunks to `cfg.LogWriter` (enables live CRT TUI viewing and SSE logs).
2. **Execution Metrics**: Return token usage and cost:
   ```go
   type ExecutionResult struct {
       ExitCode         int
       SessionID        string
       PromptTokens     int
       CompletionTokens int
       CacheReadTokens  int
       CostUSD          float64
   }
   ```
3. **Sandbox Scoping**: Execute commands within `cfg.WorktreePath` (never touch host workspace).

### Registration
Register built-in adapter in `cmd/factory/main.go` inside `buildAdapters()`:
```go
result["myagent"] = adapters.NewMyAgentAdapter(binPath)
```

---

## 3. Google A2A Protocol Discovery & Registration

Factory implements the Google Agent-to-Agent (A2A) protocol for multi-agent capability exchange.

### A2A Discovery Manifest
Exposed automatically by `factory daemon` at:
```
GET /.well-known/agent-card.json
```

### JSON-RPC 2.0 Dispatch
Send structured work between agents via:
```
POST /a2a/v1/message:send
```
Supported methods: `SendMessage`.
