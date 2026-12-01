package scaffold

import (
	"fmt"
	"os"
	"path/filepath"
)

type StackType string

const (
	StackGeneric StackType = "generic"
	StackNode    StackType = "node"
	StackGo      StackType = "go"
	StackRust    StackType = "rust"
	StackPython  StackType = "python"
)

// DetectStack examines files in dir to infer the project stack.
func DetectStack(dir string) StackType {
	if fileExists(filepath.Join(dir, "package.json")) {
		return StackNode
	}
	if fileExists(filepath.Join(dir, "go.mod")) {
		return StackGo
	}
	if fileExists(filepath.Join(dir, "Cargo.toml")) {
		return StackRust
	}
	if fileExists(filepath.Join(dir, "pyproject.toml")) || fileExists(filepath.Join(dir, "requirements.txt")) || fileExists(filepath.Join(dir, "setup.py")) {
		return StackPython
	}
	return StackGeneric
}

// GenerateMakefile produces a stack-tailored Makefile containing a 'verify' target.
func GenerateMakefile(stack StackType) string {
	switch stack {
	case StackNode:
		return `# Verification contract for Node / Vite / Web projects
.PHONY: verify test build

verify:
	test -f package.json
	npm install --prefer-offline || npm install
	npm run build
`
	case StackGo:
		return `# Verification contract for Go projects
.PHONY: verify test build fmt-check

fmt-check:
	test -z "$$(gofmt -l .)"

test:
	go test -race ./...

build:
	go build ./...

verify: fmt-check test build
`
	case StackRust:
		return `# Verification contract for Rust projects
.PHONY: verify test build

test:
	cargo test

build:
	cargo build

verify: test build
`
	case StackPython:
		return `# Verification contract for Python projects
.PHONY: verify test

test:
	pytest || python3 -m unittest || python -m unittest

verify: test
`
	default:
		return `# Verification contract
.PHONY: verify

verify:
	test -f AGENTS.md
`
	}
}

// GenerateAgentsMD produces a project-tailored AGENTS.md rule file.
func GenerateAgentsMD(projectName string, stack StackType) string {
	if projectName == "" {
		projectName = "Project"
	}

	return fmt.Sprintf(`# AGENTS.md — %s

Rules and guardrails for AI coding agents operating within this repository.

---

## Commands

- `+"`make verify`"+` : The ONLY definition of "done" (all verification recipes must pass clean).

---

## Hard rules

1. **TEST-DRIVEN & VERIFIED**:
   - Always run `+"`make verify`"+` before marking any task or turn complete.
   - Never consider a change done if verification is failing or untested.
   - Never skip, disable, or weaken existing tests, lint rules, or assertions.

2. **ISOLATION & MINIMAL DIFFS**:
   - Keep changes tightly scoped to the assigned task.
   - Keep diffs small (<600 lines). Decompose larger work into sequential tasks.
   - Never touch files outside the task's stated boundary.

3. **CLEAN TREE HYGIENE**:
   - Never check in temporary scratchpad files, unneeded logs, or machine-specific artifacts.
   - Adhere to the repository's established code style and naming conventions.
`, projectName)
}

// EnsureProjectScaffold checks if Makefile and AGENTS.md exist in repoPath and creates any missing ones.
func EnsureProjectScaffold(repoPath string) (bool, bool, error) {
	if repoPath == "" {
		repoPath = "."
	}

	stack := DetectStack(repoPath)
	projectName := filepath.Base(repoPath)
	if abs, err := filepath.Abs(repoPath); err == nil {
		projectName = filepath.Base(abs)
	}

	makefilePath := filepath.Join(repoPath, "Makefile")
	agentsPath := filepath.Join(repoPath, "AGENTS.md")

	createdMakefile := false
	createdAgents := false

	if !fileExists(makefilePath) {
		content := GenerateMakefile(stack)
		if err := os.WriteFile(makefilePath, []byte(content), 0644); err != nil {
			return false, false, fmt.Errorf("failed to create Makefile in %s: %w", repoPath, err)
		}
		createdMakefile = true
	}

	if !fileExists(agentsPath) {
		content := GenerateAgentsMD(projectName, stack)
		if err := os.WriteFile(agentsPath, []byte(content), 0644); err != nil {
			return createdMakefile, false, fmt.Errorf("failed to create AGENTS.md in %s: %w", repoPath, err)
		}
		createdAgents = true
	}

	return createdMakefile, createdAgents, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
