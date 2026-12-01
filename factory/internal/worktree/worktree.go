package worktree

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Manager struct {
	BaseDir string
	mu      sync.Mutex
}

func NewManager(baseDir string) (*Manager, error) {
	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create base sandboxes directory %q: %w", baseDir, err)
	}
	return &Manager{BaseDir: baseDir}, nil
}

func (m *Manager) Create(taskID, repoPath, baseBranch string) (string, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	branchName := fmt.Sprintf("factory/%s", taskID)
	worktreePath := filepath.Join(m.BaseDir, taskID)

	// Remove stale directory if present from crashed previous run
	_ = exec.Command("git", "-C", repoPath, "worktree", "remove", "--force", worktreePath).Run()
	_ = os.RemoveAll(worktreePath)

	// Retry loop in case git lock is momentarily held
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		cmd := exec.Command("git", "-C", repoPath, "worktree", "add", "-b", branchName, worktreePath, baseBranch)
		out, err := cmd.CombinedOutput()
		if err == nil {
			m.injectCaches(repoPath, worktreePath)
			return worktreePath, branchName, nil
		}
		// If branch already exists from previous attempt, attach to existing branch
		if strings.Contains(string(out), "already exists") {
			cmdExisting := exec.Command("git", "-C", repoPath, "worktree", "add", worktreePath, branchName)
			outExisting, errExisting := cmdExisting.CombinedOutput()
			if errExisting == nil {
				m.injectCaches(repoPath, worktreePath)
				return worktreePath, branchName, nil
			}
			lastErr = fmt.Errorf("failed to attach existing branch worktree at %q: %s (%w)", worktreePath, string(outExisting), errExisting)
		} else {
			lastErr = fmt.Errorf("failed to create worktree at %q: %s (%w)", worktreePath, string(out), err)
		}
		time.Sleep(100 * time.Millisecond)
	}

	return "", "", lastErr
}

func (m *Manager) Remove(repoPath, worktreePath, branchName string, keepBranch bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	cmd := exec.Command("git", "-C", repoPath, "worktree", "remove", "--force", worktreePath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to remove worktree at %q: %s (%w)", worktreePath, string(out), err)
	}

	if !keepBranch && branchName != "" {
		delCmd := exec.Command("git", "-C", repoPath, "branch", "-D", branchName)
		_ = delCmd.Run()
	}

	return nil
}
