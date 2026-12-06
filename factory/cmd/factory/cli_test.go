package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFactoryCLI_TUIHelp(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "help")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("factory help failed: %v\nOutput: %s", err, string(out))
	}

	output := string(out)
	if !strings.Contains(output, "factory tui") {
		t.Errorf("expected help output to mention 'factory tui', got:\n%s", output)
	}
}

func TestFactoryCLI_HelpMentionsRetry(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "help")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("factory help failed: %v\nOutput: %s", err, string(out))
	}
	output := string(out)
	if !strings.Contains(output, "factory retry") {
		t.Errorf("expected help output to mention 'factory retry', got:\n%s", output)
	}
	if !strings.Contains(output, "-status") {
		t.Errorf("expected help output to mention '-status', got:\n%s", output)
	}
}

func TestFactoryCLI_HelpMentionsReviewer(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "help")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("factory help failed: %v\nOutput: %s", err, string(out))
	}
	output := string(out)
	if !strings.Contains(output, "-reviewer") {
		t.Errorf("expected help output to mention '-reviewer', got:\n%s", output)
	}
}

func TestFactoryCLI_HelpMentionsNoSpec(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "help")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("factory help failed: %v\nOutput: %s", err, string(out))
	}
	output := string(out)
	if !strings.Contains(output, "-no-spec") {
		t.Errorf("expected help output to mention '-no-spec', got:\n%s", output)
	}
}

func TestFactoryCLI_HelpMentionsInit(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "help")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("factory help failed: %v\nOutput: %s", err, string(out))
	}
	output := string(out)
	if !strings.Contains(output, "factory init") {
		t.Errorf("expected help output to mention 'factory init', got:\n%s", output)
	}
}

func TestFactoryCLI_InitCommand(t *testing.T) {
	tempDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(tempDir, "package.json"), []byte(`{"name":"test-init"}`), 0644)

	cmd := exec.Command("go", "run", ".", "init", tempDir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("factory init failed: %v\nOutput: %s", err, string(out))
	}

	output := string(out)
	if !strings.Contains(output, "Makefile") || !strings.Contains(output, "AGENTS.md") {
		t.Errorf("expected output to report created files, got:\n%s", output)
	}

	if _, err := os.Stat(filepath.Join(tempDir, "Makefile")); os.IsNotExist(err) {
		t.Error("expected Makefile to exist after factory init")
	}
	if _, err := os.Stat(filepath.Join(tempDir, "AGENTS.md")); os.IsNotExist(err) {
		t.Error("expected AGENTS.md to exist after factory init")
	}
}

func TestFactoryCLI_RetryMissingArg_Fails(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "retry")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected error running factory retry without args, got output: %s", string(out))
	}
	output := string(out)
	if !strings.Contains(output, "Usage: factory retry") {
		t.Errorf("expected usage message, got:\n%s", output)
	}
}

func TestFactoryCLI_RetryNonExistentTask_Fails(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "retry", "nonexistent-task-999")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected error retrying non-existent task, got output: %s", string(out))
	}
	output := string(out)
	if !strings.Contains(output, "Task not found") {
		t.Errorf("expected 'Task not found' in output, got:\n%s", output)
	}
}

func TestFactoryCLI_TasksStatusFilter(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "tasks", "-status", "nonexistent_status_123")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("tasks command failed: %v, out: %s", err, string(out))
	}
	output := string(out)
	if !strings.Contains(output, "No tasks recorded.") {
		t.Errorf("expected 'No tasks recorded.' for filter with no matches, got: %s", output)
	}
}

func TestFactoryCLI_HelpMentionsApprove(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "help")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("factory help failed: %v\nOutput: %s", err, string(out))
	}
	output := string(out)
	if !strings.Contains(output, "factory approve") {
		t.Errorf("expected help output to mention 'factory approve', got:\n%s", output)
	}
}

func TestFactoryCLI_ApproveMissingArg_Fails(t *testing.T) {
	cmd := exec.Command("go", "run", ".", "approve")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected error running factory approve without args, got output: %s", string(out))
	}
	output := string(out)
	if !strings.Contains(output, "Usage: factory approve") {
		t.Errorf("expected usage message, got:\n%s", output)
	}
}
