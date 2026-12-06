package worktree_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"agentforge/factory/internal/worktree"
)

func initTestGitRepoWithCommit(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@test.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@test.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %s (%v)", args, string(out), err)
		}
	}

	git("init", "-b", "main")
	_ = os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"test"}`), 0644)
	git("add", "-A")
	git("commit", "-m", "init")

	return dir
}

func TestWorktreeCache_SymlinksNodeModulesFromRepo(t *testing.T) {
	repoDir := initTestGitRepoWithCommit(t)
	sandboxesDir := t.TempDir()

	// Create node_modules in base repo
	pkgDir := filepath.Join(repoDir, "node_modules", "fake-lib")
	if err := os.MkdirAll(pkgDir, 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(pkgDir, "index.js"), []byte("module.exports = 'fake';"), 0644)

	mgr, err := worktree.NewManager(sandboxesDir)
	if err != nil {
		t.Fatal(err)
	}

	taskID := "task-cache-1"
	wtPath, _, err := mgr.Create(taskID, repoDir, "main")
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	// Verify node_modules exists in worktree
	wtModuleFile := filepath.Join(wtPath, "node_modules", "fake-lib", "index.js")
	content, err := os.ReadFile(wtModuleFile)
	if err != nil {
		t.Fatalf("expected node_modules to be available in worktree: %v", err)
	}
	if string(content) != "module.exports = 'fake';" {
		t.Errorf("unexpected content: %s", string(content))
	}
}

func TestWorktreeCache_SyncsCacheAcrossWorktrees(t *testing.T) {
	repoDir := initTestGitRepoWithCommit(t)
	sandboxesDir := t.TempDir()

	mgr, err := worktree.NewManager(sandboxesDir)
	if err != nil {
		t.Fatal(err)
	}

	// Worktree 1 installs a dependency
	taskID1 := "task-cache-sync-1"
	wtPath1, _, err := mgr.Create(taskID1, repoDir, "main")
	if err != nil {
		t.Fatal(err)
	}

	// Simulate worktree 1 creating a local node_modules
	wt1PkgDir := filepath.Join(wtPath1, "node_modules", "installed-pkg")
	if err := os.MkdirAll(wt1PkgDir, 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(wt1PkgDir, "main.js"), []byte("export const v = 1;"), 0644)

	// Sync cache from worktree 1
	if err := mgr.SyncCache(repoDir, wtPath1); err != nil {
		t.Fatalf("SyncCache failed: %v", err)
	}

	// Worktree 2 is created for subsequent task
	taskID2 := "task-cache-sync-2"
	wtPath2, _, err := mgr.Create(taskID2, repoDir, "main")
	if err != nil {
		t.Fatal(err)
	}

	// Verify worktree 2 automatically inherits the cached dependency
	wt2ModuleFile := filepath.Join(wtPath2, "node_modules", "installed-pkg", "main.js")
	content, err := os.ReadFile(wt2ModuleFile)
	if err != nil {
		t.Fatalf("expected worktree 2 to receive cached node_modules: %v", err)
	}
	if string(content) != "export const v = 1;" {
		t.Errorf("unexpected content in worktree 2: %s", string(content))
	}
}
