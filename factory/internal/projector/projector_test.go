package projector_test

import (
	"os"
	"path/filepath"
	"testing"

	"agentforge/factory/internal/projector"
)

func TestProjectContext_Claude(t *testing.T) {
	tempDir := t.TempDir()
	sourceFactoryDir := filepath.Join(tempDir, ".factory")
	sdlcDir := filepath.Join(tempDir, "sdlc")
	targetWorktree := filepath.Join(tempDir, "sandbox-1")

	if err := os.MkdirAll(sourceFactoryDir, 0755); err != nil {
		t.Fatalf("failed to create sourceFactoryDir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(sdlcDir, ".claude", "hooks"), 0755); err != nil {
		t.Fatalf("failed to create sdlcDir: %v", err)
	}
	if err := os.MkdirAll(targetWorktree, 0755); err != nil {
		t.Fatalf("failed to create targetWorktree: %v", err)
	}

	// Create sample memory.md in source
	loreContent := "# Project Lore\n- Rule 1: Always check errors.\n"
	if err := os.WriteFile(filepath.Join(sourceFactoryDir, "memory.md"), []byte(loreContent), 0644); err != nil {
		t.Fatalf("failed to write memory.md: %v", err)
	}

	// Create sample .claude settings and hooks in sdlcDir
	settingsJSON := `{"hooks": {"PreToolUse": []}}`
	guardScript := "#!/usr/bin/env bash\nexit 0\n"
	if err := os.WriteFile(filepath.Join(sdlcDir, ".claude", "settings.json"), []byte(settingsJSON), 0644); err != nil {
		t.Fatalf("failed to write settings.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sdlcDir, ".claude", "hooks", "guard.sh"), []byte(guardScript), 0755); err != nil {
		t.Fatalf("failed to write guard.sh: %v", err)
	}

	// Execute projector
	err := projector.ProjectContext("claude", sourceFactoryDir, sdlcDir, targetWorktree)
	if err != nil {
		t.Fatalf("ProjectContext failed: %v", err)
	}

	// Verify CLAUDE.md was written
	claudeMDPath := filepath.Join(targetWorktree, "CLAUDE.md")
	content, err := os.ReadFile(claudeMDPath)
	if err != nil {
		t.Fatalf("failed to read CLAUDE.md: %v", err)
	}
	if string(content) != loreContent {
		t.Errorf("CLAUDE.md content mismatch: got %q, expected %q", string(content), loreContent)
	}

	// Verify .claude hooks and settings copied
	targetSettingsPath := filepath.Join(targetWorktree, ".claude", "settings.json")
	if _, err := os.Stat(targetSettingsPath); err != nil {
		t.Errorf("expected target settings.json to exist: %v", err)
	}

	targetGuardPath := filepath.Join(targetWorktree, ".claude", "hooks", "guard.sh")
	guardInfo, err := os.Stat(targetGuardPath)
	if err != nil {
		t.Errorf("expected target guard.sh to exist: %v", err)
	} else if guardInfo.Mode()&0111 == 0 {
		t.Errorf("expected target guard.sh to be executable, got mode %v", guardInfo.Mode())
	}
}
