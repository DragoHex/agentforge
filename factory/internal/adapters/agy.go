package adapters

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
)

var (
	reAgyTokens = regexp.MustCompile(`Tokens:\s+([0-9.]+)(k)?\s+sent,\s+([0-9.]+)(k)?\s+received\.(?:\s+Cost:\s+\$([0-9.]+))?`)
)

type AgyAdapter struct {
	binaryPath string
}

func NewAgyAdapter(binaryPath string) *AgyAdapter {
	if binaryPath == "" {
		binaryPath = "agy"
	}
	return &AgyAdapter{binaryPath: binaryPath}
}

func (a *AgyAdapter) Name() string {
	return "agy"
}

func (a *AgyAdapter) Execute(ctx context.Context, cfg RunConfig) (ExecutionResult, error) {
	args := []string{"-m"}
	if cfg.Tier == "frontier" {
		args = append(args, "claude-3-7-sonnet")
	} else {
		args = append(args, "gpt-4o-mini")
	}

	args = append(args, "--message", cfg.Prompt, "--yes")

	if cfg.ResumeSessionID != "" {
		args = append(args, "--restore-chat-history")
	}

	cmd := exec.CommandContext(ctx, a.binaryPath, args...)
	cmd.Dir = cfg.WorktreePath

	allowedKeys := []string{"PATH", "HOME", "USER", "LANG", "TERM", "ANTHROPIC_API_KEY", "OPENAI_API_KEY"}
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
	var stderrBuf bytes.Buffer
	multiOut := io.MultiWriter(cfg.LogWriter, &stdoutBuf)
	multiErr := io.MultiWriter(cfg.LogWriter, &stderrBuf)
	cmd.Stdout = multiOut
	cmd.Stderr = multiErr

	res := ExecutionResult{}
	err := cmd.Run()
	if exitErr, ok := err.(*exec.ExitError); ok {
		res.ExitCode = exitErr.ExitCode()
	}

	combined := append(stdoutBuf.Bytes(), stderrBuf.Bytes()...)
	parsed := ParseAgyOutput(combined)
	res.SessionID = parsed.SessionID
	res.PromptTokens = parsed.PromptTokens
	res.CompletionTokens = parsed.CompletionTokens
	res.CostUSD = parsed.CostUSD

	return res, err
}

func ParseAgyOutput(raw []byte) ExecutionResult {
	res := ExecutionResult{}
	m := reAgyTokens.FindSubmatch(raw)
	if len(m) > 4 {
		sentVal, _ := strconv.ParseFloat(string(m[1]), 64)
		if len(m[2]) > 0 { // 'k' suffix
			sentVal *= 1000
		}
		res.PromptTokens = int(sentVal)

		recvVal, _ := strconv.ParseFloat(string(m[3]), 64)
		if len(m[4]) > 0 { // 'k' suffix
			recvVal *= 1000
		}
		res.CompletionTokens = int(recvVal)

		if len(m) > 5 && len(m[5]) > 0 {
			costVal, _ := strconv.ParseFloat(string(m[5]), 64)
			res.CostUSD = costVal
		}
	}
	return res
}
