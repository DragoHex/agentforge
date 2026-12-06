package worktree_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"agentforge/factory/internal/worktree"
)

func initTestGitRepo(t *testing.T) string {
	t.Helper()
	repoDir := t.TempDir()

	runCmd := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = repoDir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %s (%v)", args, string(out), err)
		}
	}

	runCmd("init", "-b", "main")
	testFile := filepath.Join(repoDir, "README.md")
	if err := os.WriteFile(testFile, []byte("# Test Repo\n"), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}
	runCmd("add", "README.md")
	runCmd("commit", "-m", "initial commit")

	return repoDir
}

func TestWorktreeManager_CreateAndRemove(t *testing.T) {
	repoDir := initTestGitRepo(t)
	sandboxesDir := t.TempDir()

	mgr, err := worktree.NewManager(sandboxesDir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	taskID := "task-test-1"
	wtPath, branch, err := mgr.Create(taskID, repoDir, "main")
	if err != nil {
		t.Fatalf("mgr.Create failed: %v", err)
	}

	expectedBranch := "factory/" + taskID
	if branch != expectedBranch {
		t.Errorf("expected branch %q, got %q", expectedBranch, branch)
	}

	// Verify worktree exists on disk
	if info, err := os.Stat(wtPath); err != nil || !info.IsDir() {
		t.Fatalf("expected worktree dir %q to exist", wtPath)
	}

	// Verify worktree HEAD is on the expected branch
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = wtPath
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse failed in worktree: %v", err)
	}
	if string(out) != expectedBranch+"\n" {
		t.Errorf("worktree branch: expected %q, got %q", expectedBranch, string(out))
	}

	// Remove worktree with keepBranch = true
	if err := mgr.Remove(repoDir, wtPath, branch, true); err != nil {
		t.Fatalf("mgr.Remove failed: %v", err)
	}

	// Worktree directory should be gone
	if _, err := os.Stat(wtPath); !os.IsNotExist(err) {
		t.Errorf("expected worktree dir %q to be removed", wtPath)
	}

	// Branch should still exist because keepBranch = true
	branchCheck := exec.Command("git", "rev-parse", "--verify", expectedBranch)
	branchCheck.Dir = repoDir
	if err := branchCheck.Run(); err != nil {
		t.Errorf("expected branch %q to remain in repo", expectedBranch)
	}

	// Clean up remaining branch
	_ = exec.Command("git", "-C", repoDir, "branch", "-D", expectedBranch).Run()
}

func TestWorktreeManager_RemoveDeleteBranch(t *testing.T) {
	repoDir := initTestGitRepo(t)
	sandboxesDir := t.TempDir()

	mgr, err := worktree.NewManager(sandboxesDir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	taskID := "task-test-2"
	wtPath, branch, err := mgr.Create(taskID, repoDir, "main")
	if err != nil {
		t.Fatalf("mgr.Create failed: %v", err)
	}

	// Remove worktree with keepBranch = false
	if err := mgr.Remove(repoDir, wtPath, branch, false); err != nil {
		t.Fatalf("mgr.Remove failed: %v", err)
	}

	// Branch should be deleted
	branchCheck := exec.Command("git", "rev-parse", "--verify", branch)
	branchCheck.Dir = repoDir
	if err := branchCheck.Run(); err == nil {
		t.Errorf("expected branch %q to be deleted", branch)
	}
}
