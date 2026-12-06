# Phase 4: Local Inference & Hybrid Model Gateway (Deferred)

Technical specification for Phase 4: hosting local GPU inference (vLLM / Ollama), deploying a hybrid model routing gateway, and configuring automatic failover between local models and cloud frontier APIs.

> **Status**: **Deferred**. Execution in Phases 1–3 focuses strictly on external/cloud agent CLIs on a single machine. Phase 4 activates when local GPU hardware is brought online.

---

## 1. Phase Objectives & Boundaries

- **Local Inference**: Self-host state-of-the-art open coding models (`Qwen-2.5-Coder-32B-Instruct` or `DeepSeek-Coder`) on local consumer/workstation GPUs.
- **Model Gateway**: Provide a single unified OpenAI-compatible endpoint (`/v1/chat/completions`) that abstracts model locations from agent runtimes.
- **Dynamic Tiering**: Route complex architectural planning to cloud frontier models, and repetitive file writes/unit test iterations to zero-cost local weights.
- **Failover**: Graceful automatic fallback to cloud models if the local GPU runs out of VRAM or latency spikes.

---

## 2. Hybrid Gateway Architecture

```mermaid
flowchart TD
    TaskRequest["Agent Task Request (tier: frontier | fast | local)"] --> Gateway["LiteLLM Gateway Proxy (:4000)"]

    Gateway --> TierRouter{"Evaluate Tier & Health"}

    TierRouter -->|tier = frontier| CloudFrontier["Cloud Frontier APIs (Claude 3.7 Sonnet, o3-mini)"]
    TierRouter -->|tier = fast| CloudFast["Cloud Fast APIs (Claude 3.5 Haiku, GPT-4o-mini)"]
    TierRouter -->|tier = local| LocalHealth{"Local GPU Ready?"}

    LocalHealth -->|Yes: Queue < Threshold| LocalvLLM["Local vLLM Server (Qwen-2.5-Coder-32B)"]
    LocalHealth -->|No: Saturated / Timeout / OOM| CloudFallback["Cloud Fallback (DeepSeek API / GPT-4o-mini)"]
```

---

## 3. Local Model Serving Engine (vLLM)

### Target Model & Hardware Requirements
- **Model**: `Qwen/Qwen2.5-Coder-32B-Instruct` (AWQ 4-bit or FP8 quantized).
- **VRAM Requirements**: ~20GB–24GB VRAM (fits on single RTX 3090, RTX 4090, or Apple Silicon M-series with unified memory).
- **Inference Server**: **vLLM** with PagedAttention and continuous batching.

### Startup Script (`scripts/serve-local-vllm.sh`)
```bash
#!/usr/bin/env bash
set -eo pipefail

export CUDA_VISIBLE_DEVICES=0

python3 -m vllm.entrypoints.openai.api_server \
    --model Qwen/Qwen2.5-Coder-32B-Instruct-AWQ \
    --quantization awq \
    --dtype half \
    --max-model-len 32768 \
    --gpu-memory-utilization 0.90 \
    --port 8000 \
    --host 0.0.0.0
```

---

## 4. LiteLLM Proxy Configuration (`config/litellm.yaml`)

```yaml
model_list:
  # Tier 1: Frontier Cloud Models
  - model_name: factory-frontier
    litellm_params:
      model: anthropic/claude-3-7-sonnet-20250219
      api_key: os.environ/ANTHROPIC_API_KEY
      rpm: 100

  # Tier 2: Fast Cloud Models
  - model_name: factory-fast
    litellm_params:
      model: openai/gpt-4o-mini
      api_key: os.environ/OPENAI_API_KEY

  # Tier 3: Local GPU Model with Automatic Cloud Fallback
  - model_name: factory-local
    litellm_params:
      model: openai/qwen2.5-coder-32b
      api_base: http://localhost:8000/v1
      api_key: none
      timeout: 45
    model_info:
      fallback_models: ["factory-fast"]

router_settings:
  routing_strategy: "latency-based-routing"
  num_retries: 2
  allowed_fails: 2
  cooldown_time: 30
```

### Launching the Gateway
```bash
litellm --config config/litellm.yaml --port 4000
```

---

## 5. Integrating Local Inference with Custom Agents

For custom agent loops executing inside the Go factory engine, the HTTP client points to `http://localhost:4000/v1`:

```go
package llm

import (
	"context"
	"github.com/sashabaranov/go-openai"
)

type GatewayClient struct {
	client *openai.Client
}

func NewGatewayClient(gatewayURL string) *GatewayClient {
	cfg := openai.DefaultConfig("none")
	cfg.BaseURL = gatewayURL // e.g. http://localhost:4000/v1
	return &GatewayClient{client: openai.NewClientWithConfig(cfg)}
}

func (g *GatewayClient) GenerateCode(ctx context.Context, tier, prompt string) (string, error) {
	modelName := "factory-local"
	if tier == "frontier" {
		modelName = "factory-frontier"
	}

	resp, err := g.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: modelName,
		Messages: []openai.ChatCompletionMessage{
			{Role: openai.ChatMessageRoleUser, Content: prompt},
		},
	})
	if err != nil {
		return "", err
	}
	return resp.Choices[0].Message.Content, nil
}
```

---

## 6. Acceptance Criteria for Phase 4

1. vLLM or Ollama starts up locally and serves `Qwen-2.5-Coder-32B` over OpenAI-compatible endpoints.
2. LiteLLM proxy routes requests specifying `factory-local` to the local GPU.
3. Terminating the local vLLM daemon causes LiteLLM to transparently fall back to `factory-fast` (cloud) without throwing errors to the calling agent.
4. Token expenditure drops >60% on routine unit test iterations and syntax repairs by offloading to the local GPU.
