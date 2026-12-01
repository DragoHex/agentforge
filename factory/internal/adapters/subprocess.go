package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

type SubprocessAdapter struct {
	name        string
	command     string
	defaultArgs []string
	defaultTier string
	allowedEnv  []string
}

func NewSubprocessAdapter(name, command string, defaultArgs []string, defaultTier string, allowedEnv []string) *SubprocessAdapter {
	if defaultTier == "" {
		defaultTier = "fast"
	}
	return &SubprocessAdapter{
		name:        name,
		command:     command,
		defaultArgs: defaultArgs,
		defaultTier: defaultTier,
		allowedEnv:  allowedEnv,
	}
}

func (s *SubprocessAdapter) Name() string {
	return s.name
}

type agentJSONOutput struct {
	ExitCode         *int    `json:"exit_code"`
	SessionID        string  `json:"session_id"`
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	CacheReadTokens  int     `json:"cache_read_tokens"`
	CostUSD          float64 `json:"cost_usd"`
}

func (s *SubprocessAdapter) Execute(ctx context.Context, cfg RunConfig) (ExecutionResult, error) {
	var args []string
	args = append(args, s.defaultArgs...)
	if cfg.Prompt != "" {
		args = append(args, cfg.Prompt)
	}

	cmd := exec.CommandContext(ctx, s.command, args...)
	if cfg.WorktreePath != "" {
		cmd.Dir = cfg.WorktreePath
	}

	// Environment setup
	cmd.Env = os.Environ()
	for _, envKey := range s.allowedEnv {
		if val, exists := os.LookupEnv(envKey); exists {
			cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", envKey, val))
		}
	}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return ExecutionResult{}, fmt.Errorf("failed to create stdout pipe: %w", err)
	}
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return ExecutionResult{}, err
	}

	var rawOutput strings.Builder
	var writers []io.Writer
	writers = append(writers, &rawOutput)
	if cfg.LogWriter != nil {
		writers = append(writers, cfg.LogWriter)
	}
	multiWriter := io.MultiWriter(writers...)

	_, _ = io.Copy(multiWriter, stdoutPipe)
	waitErr := cmd.Wait()

	result := ExecutionResult{
		SessionID: fmt.Sprintf("sub-%d", time.Now().UnixNano()),
	}

	if ctx.Err() != nil {
		return result, ctx.Err()
	}

	if waitErr != nil {
		if exitErr, ok := waitErr.(*exec.ExitError); ok {
			result.ExitCode = exitErr.ExitCode()
		} else {
			return result, waitErr
		}
	}

	// Edge case fallback: parse JSON if binary output structured JSON metrics
	text := rawOutput.String()
	var parsed agentJSONOutput
	if strings.Contains(text, "{") && strings.Contains(text, "}") {
		start := strings.LastIndex(text, "{")
		end := strings.LastIndex(text, "}")
		if start < end {
			jsonSlice := text[start : end+1]
			if json.Unmarshal([]byte(jsonSlice), &parsed) == nil {
				if parsed.ExitCode != nil {
					result.ExitCode = *parsed.ExitCode
				}
				if parsed.SessionID != "" {
					result.SessionID = parsed.SessionID
				}
				result.PromptTokens = parsed.PromptTokens
				result.CompletionTokens = parsed.CompletionTokens
				result.CacheReadTokens = parsed.CacheReadTokens
				result.CostUSD = parsed.CostUSD
			}
		}
	}

	return result, nil
}
