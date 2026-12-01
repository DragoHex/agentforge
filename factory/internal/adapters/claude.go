package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
)

var (
	reSessionID = regexp.MustCompile(`"session_id":\s*"([^"]+)"`)
	reTotalCost = regexp.MustCompile(`"total_cost_usd":\s*([0-9.]+)`)
	reInTokens  = regexp.MustCompile(`"input_tokens":\s*([0-9]+)`)
	reOutTokens = regexp.MustCompile(`"output_tokens":\s*([0-9]+)`)
	reCacheRead = regexp.MustCompile(`"cache_read_input_tokens":\s*([0-9]+)`)
)

type ClaudeAdapter struct {
	binaryPath string
}

func NewClaudeAdapter(binaryPath string) *ClaudeAdapter {
	if binaryPath == "" {
		binaryPath = "claude"
	}
	return &ClaudeAdapter{binaryPath: binaryPath}
}

func (a *ClaudeAdapter) Name() string {
	return "claude"
}

func (a *ClaudeAdapter) Execute(ctx context.Context, cfg RunConfig) (ExecutionResult, error) {
	args := []string{"-p", cfg.Prompt, "--output-format", "json"}
	if cfg.Tier == "frontier" {
		args = append(args, "--model", "claude-3-7-sonnet")
	} else {
		args = append(args, "--model", "claude-3-5-haiku")
	}

	if cfg.ResumeSessionID != "" {
		args = append(args, "--resume", cfg.ResumeSessionID)
	}

	cmd := exec.CommandContext(ctx, a.binaryPath, args...)
	cmd.Dir = cfg.WorktreePath

	// Sanitize environment variables: only allow whitelisted keys
	allowedKeys := []string{"PATH", "HOME", "USER", "LANG", "TERM", "ANTHROPIC_API_KEY"}
	if len(cfg.AllowedEnv) > 0 {
		allowedKeys = cfg.AllowedEnv
	}

	sanitizedEnv := make([]string, 0, len(allowedKeys))
	for _, key := range allowedKeys {
		if val, exists := os.LookupEnv(key); exists {
			sanitizedEnv = append(sanitizedEnv, key+"="+val)
		}
	}
	cmd.Env = sanitizedEnv

	var stdoutBuf bytes.Buffer
	multiOut := io.MultiWriter(cfg.LogWriter, &stdoutBuf)
	cmd.Stdout = multiOut
	cmd.Stderr = cfg.LogWriter

	res := ExecutionResult{}
	err := cmd.Run()
	if exitErr, ok := err.(*exec.ExitError); ok {
		res.ExitCode = exitErr.ExitCode()
	}

	parsed := ParseClaudeOutput(stdoutBuf.Bytes())
	res.SessionID = parsed.SessionID
	res.PromptTokens = parsed.PromptTokens
	res.CompletionTokens = parsed.CompletionTokens
	res.CacheReadTokens = parsed.CacheReadTokens
	res.CostUSD = parsed.CostUSD

	return res, err
}

type claudeJSONOutput struct {
	SessionID    string  `json:"session_id"`
	TotalCostUSD float64 `json:"total_cost_usd"`
	Usage        struct {
		InputTokens          int `json:"input_tokens"`
		OutputTokens         int `json:"output_tokens"`
		CacheReadInputTokens int `json:"cache_read_input_tokens"`
	} `json:"usage"`
}

func ParseClaudeOutput(raw []byte) ExecutionResult {
	res := ExecutionResult{}

	// 1. Try standard JSON parse
	var parsed claudeJSONOutput
	if parseErr := json.Unmarshal(raw, &parsed); parseErr == nil && parsed.SessionID != "" {
		res.SessionID = parsed.SessionID
		res.PromptTokens = parsed.Usage.InputTokens
		res.CompletionTokens = parsed.Usage.OutputTokens
		res.CacheReadTokens = parsed.Usage.CacheReadInputTokens
		res.CostUSD = parsed.TotalCostUSD
		return res
	}

	// 2. Fallback regex recovery for truncated/crashed output
	rawStr := string(raw)
	if m := reSessionID.FindStringSubmatch(rawStr); len(m) > 1 {
		res.SessionID = m[1]
	}
	if m := reTotalCost.FindStringSubmatch(rawStr); len(m) > 1 {
		res.CostUSD, _ = strconv.ParseFloat(m[1], 64)
	}
	if m := reInTokens.FindStringSubmatch(rawStr); len(m) > 1 {
		res.PromptTokens, _ = strconv.Atoi(m[1])
	}
	if m := reOutTokens.FindStringSubmatch(rawStr); len(m) > 1 {
		res.CompletionTokens, _ = strconv.Atoi(m[1])
	}
	if m := reCacheRead.FindStringSubmatch(rawStr); len(m) > 1 {
		res.CacheReadTokens, _ = strconv.Atoi(m[1])
	}

	return res
}
