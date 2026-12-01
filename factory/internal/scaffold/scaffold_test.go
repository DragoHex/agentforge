package scaffold_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentforge/factory/internal/scaffold"
)

func TestScaffold_DetectStack(t *testing.T) {
	tempDir := t.TempDir()

	// 1. Empty dir -> Generic
	if stack := scaffold.DetectStack(tempDir); stack != scaffold.StackGeneric {
		t.Errorf("expected Generic for empty dir, got %v", stack)
	}

	// 2. Node -> package.json
	_ = os.WriteFile(filepath.Join(tempDir, "package.json"), []byte(`{"name":"test"}`), 0644)
	if stack := scaffold.DetectStack(tempDir); stack != scaffold.StackNode {
		t.Errorf("expected Node, got %v", stack)
	}
	_ = os.Remove(filepath.Join(tempDir, "package.json"))

	// 3. Go -> go.mod
	_ = os.WriteFile(filepath.Join(tempDir, "go.mod"), []byte("module test"), 0644)
	if stack := scaffold.DetectStack(tempDir); stack != scaffold.StackGo {
		t.Errorf("expected Go, got %v", stack)
	}
	_ = os.Remove(filepath.Join(tempDir, "go.mod"))

	// 4. Rust -> Cargo.toml
	_ = os.WriteFile(filepath.Join(tempDir, "Cargo.toml"), []byte("[package]\nname = \"test\""), 0644)
	if stack := scaffold.DetectStack(tempDir); stack != scaffold.StackRust {
		t.Errorf("expected Rust, got %v", stack)
	}
	_ = os.Remove(filepath.Join(tempDir, "Cargo.toml"))

	// 5. Python -> pyproject.toml
	_ = os.WriteFile(filepath.Join(tempDir, "pyproject.toml"), []byte("[project]\nname = \"test\""), 0644)
	if stack := scaffold.DetectStack(tempDir); stack != scaffold.StackPython {
		t.Errorf("expected Python, got %v", stack)
	}
}

func TestScaffold_EnsureProjectScaffold_CreatesMissing(t *testing.T) {
	tempDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(tempDir, "package.json"), []byte(`{"name":"my-app"}`), 0644)

	createdMakefile, createdAgents, err := scaffold.EnsureProjectScaffold(tempDir)
	if err != nil {
		t.Fatalf("EnsureProjectScaffold failed: %v", err)
	}
	if !createdMakefile {
		t.Error("expected Makefile to be created")
	}
	if !createdAgents {
		t.Error("expected AGENTS.md to be created")
	}

	// Verify Makefile content
	makeContent, err := os.ReadFile(filepath.Join(tempDir, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(makeContent), "verify:") || !strings.Contains(string(makeContent), "npm run build") {
		t.Errorf("unexpected Makefile content:\n%s", string(makeContent))
	}

	// Verify AGENTS.md content
	agentsContent, err := os.ReadFile(filepath.Join(tempDir, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(agentsContent), "make verify") || !strings.Contains(string(agentsContent), "Hard rules") {
		t.Errorf("unexpected AGENTS.md content:\n%s", string(agentsContent))
	}

	// Idempotency: Second call should not overwrite existing files
	createdMakefile2, createdAgents2, err := scaffold.EnsureProjectScaffold(tempDir)
	if err != nil {
		t.Fatalf("second call failed: %v", err)
	}
	if createdMakefile2 || createdAgents2 {
		t.Errorf("expected false for existing files, got makefile=%v, agents=%v", createdMakefile2, createdAgents2)
	}
}

func TestScaffold_ExistingFilesPreserved(t *testing.T) {
	tempDir := t.TempDir()
	customMake := "custom_target: ; echo custom\n"
	_ = os.WriteFile(filepath.Join(tempDir, "Makefile"), []byte(customMake), 0644)

	createdMakefile, createdAgents, err := scaffold.EnsureProjectScaffold(tempDir)
	if err != nil {
		t.Fatal(err)
	}
	if createdMakefile {
		t.Error("should not overwrite existing Makefile")
	}
	if !createdAgents {
		t.Error("should create missing AGENTS.md")
	}

	content, _ := os.ReadFile(filepath.Join(tempDir, "Makefile"))
	if string(content) != customMake {
		t.Errorf("custom Makefile was modified: %s", string(content))
	}
}
