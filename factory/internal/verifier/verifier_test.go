package verifier_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"agentforge/factory/internal/verifier"
)

func setupGitRepoWithCommits(t *testing.T) string {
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
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Base\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("add", "README.md")
	git("commit", "-m", "initial")

	return dir
}

func TestVerifier_MakeVerifyPass(t *testing.T) {
	worktreeDir := t.TempDir()
	sdlcDir := t.TempDir()

	makeContent := "verify:\n\t@echo 'all checks green'\n"
	if err := os.WriteFile(filepath.Join(worktreeDir, "Makefile"), []byte(makeContent), 0644); err != nil {
		t.Fatal(err)
	}

	scriptsDir := filepath.Join(sdlcDir, "scripts")
	if err := os.MkdirAll(scriptsDir, 0755); err != nil {
		t.Fatal(err)
	}
	gateScript := "#!/bin/sh\necho 'gate pass'\nexit 0\n"
	if err := os.WriteFile(filepath.Join(scriptsDir, "gate.sh"), []byte(gateScript), 0755); err != nil {
		t.Fatal(err)
	}

	v := verifier.NewVerifier(sdlcDir)
	res, err := v.Verify(context.Background(), worktreeDir)
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if !res.Passed {
		t.Errorf("expected verification to pass, got failed: %s", res.Log)
	}
	if res.ExitCode != 0 {
		t.Errorf("expected exit code 0, got %d", res.ExitCode)
	}
}

func TestVerifier_MakeVerifyFailure(t *testing.T) {
	worktreeDir := t.TempDir()
	sdlcDir := t.TempDir()

	makeContent := "verify:\n\t@echo 'compiler error on line 42' >&2; exit 1\n"
	if err := os.WriteFile(filepath.Join(worktreeDir, "Makefile"), []byte(makeContent), 0644); err != nil {
		t.Fatal(err)
	}

	v := verifier.NewVerifier(sdlcDir)
	res, err := v.Verify(context.Background(), worktreeDir)
	if err != nil {
		t.Fatalf("Verify execution error: %v", err)
	}
	if res.Passed {
		t.Error("expected verification to fail")
	}
	if res.ExitCode == 0 {
		t.Errorf("expected non-zero exit code, got %d", res.ExitCode)
	}
	if res.Log == "" {
		t.Error("expected captured error log, got empty")
	}
}

func TestVerifier_CheckAndRebase(t *testing.T) {
	repoDir := setupGitRepoWithCommits(t)

	cmd := exec.Command("git", "checkout", "-b", "feature")
	cmd.Dir = repoDir
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(repoDir, "feature.txt"), []byte("feat\n"), 0644); err != nil {
		t.Fatal(err)
	}
	_ = exec.Command("git", "-C", repoDir, "add", "feature.txt").Run()
	_ = exec.Command("git", "-C", repoDir, "commit", "-m", "feature commit").Run()

	v := verifier.NewVerifier("")

	rebased, err := v.CheckAndRebase(context.Background(), repoDir, "main")
	if err != nil {
		t.Fatalf("CheckAndRebase failed: %v", err)
	}
	if rebased {
		t.Errorf("expected rebased=false when branch is up to date, got true")
	}

	_ = exec.Command("git", "-C", repoDir, "checkout", "main").Run()
	if err := os.WriteFile(filepath.Join(repoDir, "main_update.txt"), []byte("update\n"), 0644); err != nil {
		t.Fatal(err)
	}
	_ = exec.Command("git", "-C", repoDir, "add", "main_update.txt").Run()
	_ = exec.Command("git", "-C", repoDir, "commit", "-m", "main updated").Run()

	_ = exec.Command("git", "-C", repoDir, "checkout", "feature").Run()

	rebased, err = v.CheckAndRebase(context.Background(), repoDir, "main")
	if err != nil {
		t.Fatalf("CheckAndRebase clean rebase failed: %v", err)
	}
	if !rebased {
		t.Errorf("expected rebased=true after main advanced, got false")
	}
}

func TestVerifier_MissingMakefile_AutoScaffoldsAndVerifies(t *testing.T) {
	repoDir := setupGitRepoWithCommits(t)
	// Has no Makefile, but has AGENTS.md
	if err := os.WriteFile(filepath.Join(repoDir, "AGENTS.md"), []byte("# Rules"), 0644); err != nil {
		t.Fatal(err)
	}

	v := verifier.NewVerifier("")
	res, err := v.Verify(context.Background(), repoDir)
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if !res.Passed {
		t.Errorf("expected auto-scaffolded generic verify to pass, log:\n%s", res.Log)
	}

	// Verify Makefile was generated
	if _, err := os.Stat(filepath.Join(repoDir, "Makefile")); os.IsNotExist(err) {
		t.Error("expected Makefile to be auto-scaffolded")
	}
}
