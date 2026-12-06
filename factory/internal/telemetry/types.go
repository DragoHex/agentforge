package telemetry

// OpenInference Semantic Conventions Constants
const (
	SpanKindAgent    = "AGENT"
	SpanKindTool     = "TOOL"
	SpanKindLLM      = "LLM"
	SpanKindChain    = "CHAIN"
	SpanKindInternal = "INTERNAL"

	StatusOK    = "OK"
	StatusError = "ERROR"

	AttrLLMModelName        = "llm.model_name"
	AttrLLMPromptTokens     = "llm.token_count.prompt"
	AttrLLMCompletionTokens = "llm.token_count.completion"
	AttrLLMCostUSD          = "llm.cost_usd"

	AttrToolName       = "tool.name"
	AttrToolParameters = "tool.parameters"
	AttrTaskID         = "task_id"
)
