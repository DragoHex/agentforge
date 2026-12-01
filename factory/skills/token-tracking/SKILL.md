---
name: token-tracking
description: Programmatic token and cost extraction for Claude Code, Cursor Agent, Agy, and LiteLLM
triggers: ["token tracking", "token usage", "cost tracking", "extract metrics"]
---

# Token and Cost Tracking Across Agent CLIs

Extract token usage, cache hits, session IDs, and costs programmatically without screen scraping.

---

## 1. Provider-Specific Extraction

### A. Claude Code CLI (`claude`)

Invoke with `--output-format json`:
```bash
claude -p "Prompt here" --output-format json
```

Response JSON payload on stdout:
```json
{
  "type": "result",
  "result": "...",
  "session_id": "3f2a8c14-...",
  "num_turns": 3,
  "duration_ms": 8210,
  "total_cost_usd": 0.0184,
  "usage": {
    "input_tokens": 41230,
    "output_tokens": 612,
    "cache_read_input_tokens": 32000,
    "cache_creation_input_tokens": 4096
  }
}
```

Parsing command:
```bash
jq '{
  session_id: .session_id,
  input_tokens: .usage.input_tokens,
  output_tokens: .usage.output_tokens,
  cache_read: (.usage.cache_read_input_tokens // 0),
  cost_usd: .total_cost_usd
}'
```

*Note on resumed sessions*: `total_cost_usd` is cumulative across turns. To calculate turn delta, store previous `total_cost_usd` and subtract.

---

### B. Cursor Agent CLI (`cursor-agent`)

Invoke in non-interactive print mode with JSON output:
```bash
cursor-agent -p "Prompt here" --output-format json
```

For streaming NDJSON (real-time tracking):
```bash
cursor-agent -p "Prompt here" --output-format stream-json
```

Response stream lines contain typed JSON events:
```json
{"type": "system", "session_id": "chat_abc123"}
{"type": "message", "role": "assistant", "content": "..."}
{"type": "usage", "input_tokens": 15400, "output_tokens": 420}
```

Parsing command:
```bash
jq -s '{
  session_id: ([.[] | select(.session_id != null)][-1].session_id),
  input_tokens: ([.[] | .input_tokens // 0] | add),
  output_tokens: ([.[] | .output_tokens // 0] | add)
}'
```

---

### C. Agy / Aider CLI (`agy` / `aider`)

Invoke with structured analytics logging or JSON output:
```bash
agy -m gpt-4o-mini --message "Prompt here" --analytics-log /tmp/agy-analytics.jsonl --yes
```

Or parse terminal summary block from stdout when `--analytics-log` is unavailable:
```text
Tokens: 12.4k sent, 850 received. Cost: $0.0032
```

Regex parser:
```regex
Tokens:\s+(?P<sent>[0-9.]+)k?\s+sent,\s+(?P<recv>[0-9.]+)k?\s+received\.\s+Cost:\s+\$(?P<cost>[0-9.]+)
```

---

### D. Custom Agent Loop (LiteLLM Proxy)

LiteLLM completions return standardized OpenAI usage metadata:
```json
{
  "usage": {
    "prompt_tokens": 1240,
    "completion_tokens": 180,
    "total_tokens": 1420
  }
}
```

---

## 2. Factory Database Ingestion

Go worker records metrics into `task_runs` table:
```sql
UPDATE task_runs SET
    session_id = :session_id,
    prompt_tokens = :prompt_tokens,
    completion_tokens = :completion_tokens,
    cache_read_tokens = :cache_read_tokens,
    cost_usd = :cost_usd
WHERE id = :run_id;
```
