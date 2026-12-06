package a2a

type AgentCard struct {
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	URL          string            `json:"url"`
	Organization string            `json:"organization"`
	Version      string            `json:"version"`
	Skills       []SkillDefinition `json:"skills"`
	Interfaces   []AgentInterface  `json:"interfaces"`
}

type SkillDefinition struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema,omitempty"`
}

type AgentInterface struct {
	URL             string `json:"url"`
	ProtocolBinding string `json:"protocol_binding"` // "HTTP+JSON", "JSONRPC-2.0"
	ProtocolVersion string `json:"protocol_version"` // "1.0"
}

type SendMessageRequest struct {
	JSONRPC string        `json:"jsonrpc"`
	ID      string        `json:"id"`
	Method  string        `json:"method"`
	Params  MessageParams `json:"params"`
}

type MessageParams struct {
	Sender    string            `json:"sender"`
	Recipient string            `json:"recipient"`
	ContextID string            `json:"context_id"`
	Message   A2AMessagePayload `json:"message"`
}

type A2AMessagePayload struct {
	Role  string           `json:"role"`
	Parts []map[string]any `json:"parts"`
}

type SendMessageResponse struct {
	JSONRPC string     `json:"jsonrpc"`
	ID      string     `json:"id"`
	Result  TaskResult `json:"result,omitempty"`
	Error   *RPCError  `json:"error,omitempty"`
}

type TaskResult struct {
	Task A2ATask `json:"task"`
}

type A2ATask struct {
	ID               string  `json:"id"`
	ContextID        string  `json:"context_id"`
	Status           string  `json:"status"` // "SUBMITTED", "WORKING", "COMPLETED", "FAILED"
	Verdict          string  `json:"verdict,omitempty"`
	PromptTokens     int     `json:"prompt_tokens,omitempty"`
	CompletionTokens int     `json:"completion_tokens,omitempty"`
	CostUSD          float64 `json:"cost_usd,omitempty"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}
