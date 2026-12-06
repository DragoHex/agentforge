package adapters

import (
	"context"
	"io"
	"sync"
)

type SyncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func NewSyncWriter(w io.Writer) *SyncWriter {
	if sw, ok := w.(*SyncWriter); ok {
		return sw
	}
	return &SyncWriter{w: w}
}

func (s *SyncWriter) Write(p []byte) (n int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

type RunConfig struct {
	TaskID          string
	Prompt          string
	WorktreePath    string
	Tier            string // "frontier", "fast"
	ResumeSessionID string
	LogWriter       io.Writer
	AllowedEnv      []string
}

type ExecutionResult struct {
	ExitCode         int
	SessionID        string
	PromptTokens     int
	CompletionTokens int
	CacheReadTokens  int
	CostUSD          float64
}

type AgentAdapter interface {
	Name() string
	Execute(ctx context.Context, cfg RunConfig) (ExecutionResult, error)
}
