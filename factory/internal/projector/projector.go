package projector

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ProjectContext projects canonical repo rules and agent hooks into the target worktree sandbox.
func ProjectContext(agent, sourceFactoryDir, sdlcDir, targetWorktreePath string) error {
	// 1. Read memory.md if present
	var memoryContent []byte
	memoryPath := filepath.Join(sourceFactoryDir, "memory.md")
	if content, err := os.ReadFile(memoryPath); err == nil {
		memoryContent = content
	}

	// 2. Project memory based on target agent
	switch agent {
	case "claude":
		if len(memoryContent) > 0 {
			if err := os.WriteFile(filepath.Join(targetWorktreePath, "CLAUDE.md"), memoryContent, 0644); err != nil {
				return fmt.Errorf("failed to write CLAUDE.md: %w", err)
			}
		}

		// Copy .claude settings and hooks from sdlcDir if it exists
		sdlcClaudeDir := filepath.Join(sdlcDir, ".claude")
		if info, err := os.Stat(sdlcClaudeDir); err == nil && info.IsDir() {
			targetClaudeDir := filepath.Join(targetWorktreePath, ".claude")
			if err := copyDir(sdlcClaudeDir, targetClaudeDir); err != nil {
				return fmt.Errorf("failed to copy .claude hooks: %w", err)
			}
		}
	case "cursor":
		if len(memoryContent) > 0 {
			rulesDir := filepath.Join(targetWorktreePath, ".cursor", "rules")
			if err := os.MkdirAll(rulesDir, 0755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(rulesDir, "factory-rules.mdc"), memoryContent, 0644); err != nil {
				return err
			}
		}
	case "agy":
		if len(memoryContent) > 0 {
			if err := os.WriteFile(filepath.Join(targetWorktreePath, "AGENTS.md"), memoryContent, 0644); err != nil {
				return err
			}
		}
	}

	return nil
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		targetPath := filepath.Join(dst, rel)

		if info.IsDir() {
			return os.MkdirAll(targetPath, info.Mode())
		}

		return copyFile(path, targetPath, info.Mode())
	})
}

func copyFile(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}
