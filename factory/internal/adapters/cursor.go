package adapters

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

var (
	reCursorSession = regexp.MustCompile(`"session_id":\s*"([^"]+)"`)
	reCursorInput   = regexp.MustCompile(`"(?:input_tokens|inputTokens)":\s*([0-9]+)`)
	reCursorOutput  = regexp.MustCompile(`"(?:output_tokens|outputTokens)":\s*([0-9]+)`)
	reCursorCache   = regexp.MustCompile(`"(?:cache_read_input_tokens|cacheReadTokens)":\s*([0-9]+)`)
)

type CursorAdapter struct {
	binaryPath string
}

func resolveCursorBinary() string {
	if path, err := exec.LookPath("agent"); err == nil {
		return path
	}
	if path, err := exec.LookPath("cursor-agent"); err == nil {
		return path
	}
	return "agent"
}

func NewCursorAdapter(binaryPath string) *CursorAdapter {
	if binaryPath == "" {
		binaryPath = resolveCursorBinary()
	}
	return &CursorAdapter{binaryPath: binaryPath}
}

func (a *CursorAdapter) Name() string {
	return "cursor"
}

func (a *CursorAdapter) Execute(ctx context.Context, cfg RunConfig) (ExecutionResult, error) {
	// Include --force and --trust to allow non-interactive tool operations (write, edit, terminal)
	args := []string{"-p", cfg.Prompt, "--output-format", "json", "--force", "--trust"}

	// Check model override from env
	model := os.Getenv("CURSOR_AGENT_MODEL")
	if model == "" {
		if cfg.Tier == "frontier" {
			model = "gemini-3.8-flash-high"
		} else {
			model = "gemini-3.8-flash-medium"
		}
	}
	args = append(args, "--model", model)

	if cfg.ResumeSessionID != "" {
		args = append(args, "--resume", cfg.ResumeSessionID)
	}

	cmd := exec.CommandContext(ctx, a.binaryPath, args...)
	cmd.Dir = cfg.WorktreePath

	allowedKeys := []string{
		"PATH", "HOME", "USER", "LANG", "TERM",
		"CURSOR_API_KEY", "CURSOR_API_ENDPOINT",
		"OPENAI_API_KEY", "ANTHROPIC_API_KEY",
	}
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

	parsed := ParseCursorOutput(stdoutBuf.Bytes())
	res.SessionID = parsed.SessionID
	res.PromptTokens = parsed.PromptTokens
	res.CompletionTokens = parsed.CompletionTokens
	res.CacheReadTokens = parsed.CacheReadTokens
	res.CostUSD = parsed.CostUSD
	if res.CostUSD == 0 && (res.PromptTokens > 0 || res.CompletionTokens > 0) {
		res.CostUSD = CalculateModelCost(model, res.PromptTokens, res.CompletionTokens, res.CacheReadTokens)
	}

	return res, err
}

type cursorJSONLine struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	IsError   bool   `json:"is_error"`
	SessionID string `json:"session_id"`
	Result    string `json:"result"`
	Usage     struct {
		InputTokens     int `json:"inputTokens"`
		OutputTokens    int `json:"outputTokens"`
		CacheReadTokens int `json:"cacheReadTokens"`
		InputTokensAlt  int `json:"input_tokens"`
		OutputTokensAlt int `json:"output_tokens"`
		CacheReadAlt    int `json:"cache_read_input_tokens"`
	} `json:"usage"`
	InputTokensTop  int `json:"input_tokens"`
	OutputTokensTop int `json:"output_tokens"`
}

func ParseCursorOutput(raw []byte) ExecutionResult {
	res := ExecutionResult{}
	var finalResultFound bool
	var accumulated ExecutionResult

	scanner := bufio.NewScanner(bytes.NewReader(raw))

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var parsed cursorJSONLine
		if err := json.Unmarshal([]byte(line), &parsed); err == nil {
			if parsed.SessionID != "" {
				res.SessionID = parsed.SessionID
				accumulated.SessionID = parsed.SessionID
			}

			inTok := parsed.Usage.InputTokens
			if inTok == 0 {
				inTok = parsed.Usage.InputTokensAlt
			}
			if inTok == 0 {
				inTok = parsed.InputTokensTop
			}

			outTok := parsed.Usage.OutputTokens
			if outTok == 0 {
				outTok = parsed.Usage.OutputTokensAlt
			}
			if outTok == 0 {
				outTok = parsed.OutputTokensTop
			}

			cacheTok := parsed.Usage.CacheReadTokens
			if cacheTok == 0 {
				cacheTok = parsed.Usage.CacheReadAlt
			}

			// If this is the authoritative terminal result line and has usage metrics, capture it directly
			if (parsed.Type == "result" || parsed.Subtype == "success") && (inTok > 0 || outTok > 0) {
				res.PromptTokens = inTok
				res.CompletionTokens = outTok
				res.CacheReadTokens = cacheTok
				finalResultFound = true
			} else {
				accumulated.PromptTokens += inTok
				accumulated.CompletionTokens += outTok
				accumulated.CacheReadTokens += cacheTok
			}
		} else {
			// Regex fallback per line for truncated chunks
			if m := reCursorSession.FindStringSubmatch(line); len(m) > 1 {
				res.SessionID = m[1]
				accumulated.SessionID = m[1]
			}
			if m := reCursorInput.FindStringSubmatch(line); len(m) > 1 {
				n, _ := strconv.Atoi(m[1])
				accumulated.PromptTokens += n
			}
			if m := reCursorOutput.FindStringSubmatch(line); len(m) > 1 {
				n, _ := strconv.Atoi(m[1])
				accumulated.CompletionTokens += n
			}
			if m := reCursorCache.FindStringSubmatch(line); len(m) > 1 {
				n, _ := strconv.Atoi(m[1])
				accumulated.CacheReadTokens += n
			}
		}
	}

	if !finalResultFound {
		res.PromptTokens = accumulated.PromptTokens
		res.CompletionTokens = accumulated.CompletionTokens
		res.CacheReadTokens = accumulated.CacheReadTokens
	}

	return res
}
