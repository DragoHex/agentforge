package adapters_test

import (
	"os"
	"path/filepath"
	"testing"

	"agentforge/factory/internal/adapters"
)

func TestAdapters_LoadConfig_NoFilesPresent(t *testing.T) {
	tempDir := t.TempDir()
	cfg, err := adapters.LoadAgentsConfig(filepath.Join(tempDir, "global.yaml"), filepath.Join(tempDir, "local.yaml"))
	if err != nil {
		t.Fatalf("expected nil error when files absent, got: %v", err)
	}
	if cfg == nil {
		t.Fatal("expected non-nil config")
	}
	// Default reviewer
	if cfg.Reviewer != "cursor-reviewer" {
		t.Errorf("expected default reviewer 'cursor-reviewer', got %q", cfg.Reviewer)
	}
	if len(cfg.Agents) != 0 {
		t.Errorf("expected 0 custom agents, got %d", len(cfg.Agents))
	}
}

func TestAdapters_LoadConfig_HierarchyMerge(t *testing.T) {
	tempDir := t.TempDir()
	globalPath := filepath.Join(tempDir, "global_agents.yaml")
	localPath := filepath.Join(tempDir, "local_agents.yaml")

	globalContent := `
reviewer: global-reviewer
agents:
  agent-one:
    command: echo
    args: ["hello"]
    default_tier: fast
  agent-two:
    command: /usr/bin/python3
    default_tier: frontier
`
	localContent := `
reviewer: local-reviewer
agents:
  agent-two:
    command: /usr/local/bin/python3
    args: ["--local"]
    default_tier: fast
  agent-three:
    command: ruby
`
	if err := os.WriteFile(globalPath, []byte(globalContent), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localPath, []byte(localContent), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := adapters.LoadAgentsConfig(globalPath, localPath)
	if err != nil {
		t.Fatalf("LoadAgentsConfig failed: %v", err)
	}

	// 1. Reviewer overridden by local
	if cfg.Reviewer != "local-reviewer" {
		t.Errorf("expected local-reviewer, got %q", cfg.Reviewer)
	}

	// 2. agent-one inherited from global
	a1, exists := cfg.Agents["agent-one"]
	if !exists || a1.Command != "echo" {
		t.Errorf("expected agent-one with command echo, got %+v", a1)
	}

	// 3. agent-two overridden by local
	a2, exists := cfg.Agents["agent-two"]
	if !exists || a2.Command != "/usr/local/bin/python3" || a2.DefaultTier != "fast" {
		t.Errorf("expected agent-two overridden by local, got %+v", a2)
	}

	// 4. agent-three added by local
	a3, exists := cfg.Agents["agent-three"]
	if !exists || a3.Command != "ruby" {
		t.Errorf("expected agent-three, got %+v", a3)
	}
}

func TestAdapters_LoadConfig_MissingCommand_ValidationFails(t *testing.T) {
	tempDir := t.TempDir()
	invalidFile := filepath.Join(tempDir, "invalid.yaml")
	content := `
agents:
  broken-agent:
    default_tier: fast
`
	_ = os.WriteFile(invalidFile, []byte(content), 0644)

	_, err := adapters.LoadAgentsConfig(invalidFile, "")
	if err == nil {
		t.Error("expected validation error for agent missing command, got nil")
	}
}

func TestAdapters_LoadConfig_MalformedYAML_GracefulFallback(t *testing.T) {
	tempDir := t.TempDir()
	corrupted := filepath.Join(tempDir, "corrupted.yaml")
	_ = os.WriteFile(corrupted, []byte(":::invalid: yaml :::\n\t\t---"), 0644)

	cfg, err := adapters.LoadAgentsConfig(corrupted, "")
	if err == nil {
		t.Error("expected error for malformed yaml, got nil")
	}
	if cfg == nil {
		t.Fatal("expected fallback non-nil config even on error")
	}
	if cfg.Reviewer != "cursor-reviewer" {
		t.Errorf("expected fallback reviewer 'cursor-reviewer', got %q", cfg.Reviewer)
	}
}
