package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"agentforge/factory/internal/engine"
)

func TestParseSpecFile(t *testing.T) {
	tempDir := t.TempDir()
	specFile := filepath.Join(tempDir, "auth.md")

	content := `# Feature: User JWT Authentication

## Goal
Provide secure stateless authentication using JWT with 15-minute TTL.

## Non-goals
- Social OAuth logins.

## Acceptance criteria
- AC-1: Given valid credentials, when POST /login, then return JWT token.
- AC-2: Given expired token, when access protected route, then return 401.

## Constraints
- HMAC-SHA256 signature algorithm.

## Decisions
- Use standard library or existing auth package.

## Tasks
- [x] T1 (AC-1): Implement JWT token creation helper
- [ ] T2 (AC-1): Add POST /login handler endpoint
- [ ] T3 (AC-2): Add JWT verification middleware

## Open questions
- None.
`

	if err := os.WriteFile(specFile, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write spec file: %v", err)
	}

	spec, err := engine.ParseSpecFile(specFile)
	if err != nil {
		t.Fatalf("ParseSpecFile failed: %v", err)
	}

	if spec.Title != "Feature: User JWT Authentication" {
		t.Errorf("expected title 'Feature: User JWT Authentication', got %q", spec.Title)
	}

	expectedGoal := "Provide secure stateless authentication using JWT with 15-minute TTL."
	if spec.Goal != expectedGoal {
		t.Errorf("expected goal %q, got %q", expectedGoal, spec.Goal)
	}

	if len(spec.AcceptanceCriteria) != 2 {
		t.Fatalf("expected 2 ACs, got %d", len(spec.AcceptanceCriteria))
	}
	if spec.AcceptanceCriteria[0] != "AC-1: Given valid credentials, when POST /login, then return JWT token." {
		t.Errorf("unexpected AC-1: %s", spec.AcceptanceCriteria[0])
	}

	if len(spec.Tasks) != 2 {
		t.Fatalf("expected 2 pending tasks (T2 and T3), got %d (%v)", len(spec.Tasks), spec.Tasks)
	}
	if spec.Tasks[0] != "T2 (AC-1): Add POST /login handler endpoint" {
		t.Errorf("unexpected first pending task: %s", spec.Tasks[0])
	}

	if spec.FirstPendingTask() != "T2 (AC-1): Add POST /login handler endpoint" {
		t.Errorf("expected FirstPendingTask 'T2 (AC-1): Add POST /login handler endpoint', got %q", spec.FirstPendingTask())
	}
}

func TestParseSpecFile_NotFound(t *testing.T) {
	_, err := engine.ParseSpecFile("/nonexistent/spec.md")
	if err == nil {
		t.Fatal("expected error for nonexistent file, got nil")
	}
}
