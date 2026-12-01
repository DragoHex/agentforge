package adapters_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"agentforge/factory/internal/adapters"
)

func TestSubprocessAdapter_Execute_Success(t *testing.T) {
	var logBuf bytes.Buffer
	syncWriter := adapters.NewSyncWriter(&logBuf)

	adp := adapters.NewSubprocessAdapter("custom-echo", "echo", []string{"hello from subprocess agent"}, "fast", nil)
	if adp.Name() != "custom-echo" {
		t.Errorf("expected name 'custom-echo', got %q", adp.Name())
	}

	res, err := adp.Execute(context.Background(), adapters.RunConfig{
		TaskID:    "t-sub-1",
		Prompt:    "dummy prompt",
		LogWriter: syncWriter,
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	if res.ExitCode != 0 {
		t.Errorf("expected exit code 0, got %d", res.ExitCode)
	}
	if !strings.Contains(logBuf.String(), "hello from subprocess agent") {
		t.Errorf("expected output in log writer, got %q", logBuf.String())
	}
}

func TestSubprocessAdapter_Execute_BinaryNotFound(t *testing.T) {
	adp := adapters.NewSubprocessAdapter("missing-bin", "nonexistent-binary-xyz-12345", nil, "fast", nil)
	_, err := adp.Execute(context.Background(), adapters.RunConfig{
		TaskID: "t-sub-2",
	})
	if err == nil {
		t.Fatal("expected error for nonexistent binary, got nil")
	}
	if !strings.Contains(err.Error(), "executable file not found") && !strings.Contains(err.Error(), "no such file") {
		t.Errorf("expected executable not found error, got: %v", err)
	}
}

func TestSubprocessAdapter_Execute_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	adp := adapters.NewSubprocessAdapter("sleeper", "sleep", []string{"10"}, "fast", nil)

	errChan := make(chan error, 1)
	go func() {
		_, err := adp.Execute(ctx, adapters.RunConfig{
			TaskID: "t-sub-3",
		})
		errChan <- err
	}()

	time.Sleep(50 * time.Millisecond)
	cancel() // Cancel context

	select {
	case err := <-errChan:
		if err == nil {
			t.Fatal("expected error on context cancellation, got nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for process to be killed on context cancellation")
	}
}
