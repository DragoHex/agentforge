package verifier

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"agentforge/factory/internal/scaffold"
)

type VerificationResult struct {
	Passed           bool   `json:"passed"`
	ExitCode         int    `json:"exit_code"`
	Log              string `json:"log"`
	TamperedRestored bool   `json:"tampered_restored"`
}

type Verifier struct {
	SDLCDir string
}

func NewVerifier(sdlcDir string) *Verifier {
	absSDLC := sdlcDir
	if sdlcDir != "" {
		if abs, err := filepath.Abs(sdlcDir); err == nil {
			absSDLC = abs
		}
	}
	return &Verifier{SDLCDir: absSDLC}
}

// Verify runs `make verify` and `scripts/gate.sh` inside the worktree directory.
func (v *Verifier) Verify(ctx context.Context, worktreePath string) (*VerificationResult, error) {
	result := &VerificationResult{
		Passed:   true,
		ExitCode: 0,
	}

	var combinedLog bytes.Buffer

	// 0. Ensure project scaffolding (Makefile & AGENTS.md) exists
	makefilePath := filepath.Join(worktreePath, "Makefile")
	if _, err := os.Stat(makefilePath); os.IsNotExist(err) {
		_, _, _ = scaffold.EnsureProjectScaffold(worktreePath)
	}

	// 1. Run make verify
	makeCmd := exec.CommandContext(ctx, "make", "verify")
	makeCmd.Dir = worktreePath
	makeOut, makeErr := makeCmd.CombinedOutput()
	combinedLog.Write(makeOut)

	if makeErr != nil {
		result.Passed = false
		result.ExitCode = 1
		if exitErr, ok := makeErr.(*exec.ExitError); ok {
			result.ExitCode = exitErr.ExitCode()
		}
		result.Log = combinedLog.String()
		return result, nil
	}

	// Stage any modified files before running gate.sh
	_ = exec.CommandContext(ctx, "git", "-C", worktreePath, "add", "-A").Run()

	// 2. Run gate.sh if present in sdlcDir or worktreePath/scripts/gate.sh
	gatePath := ""
	if v.SDLCDir != "" {
		p := filepath.Join(v.SDLCDir, "scripts", "gate.sh")
		if _, err := os.Stat(p); err == nil {
			gatePath = p
		}
	}
	if gatePath == "" {
		p := filepath.Join(worktreePath, "scripts", "gate.sh")
		if _, err := os.Stat(p); err == nil {
			gatePath = p
		}
	}

	if gatePath != "" {
		gateCmd := exec.CommandContext(ctx, gatePath)
		gateCmd.Dir = worktreePath
		gateOut, gateErr := gateCmd.CombinedOutput()
		combinedLog.Write(gateOut)

		if gateErr != nil {
			result.Passed = false
			result.ExitCode = 1
			if exitErr, ok := gateErr.(*exec.ExitError); ok {
				result.ExitCode = exitErr.ExitCode()
			}

			// If locked tests were modified, restore them using test-lock.sh restore
			testLockPath := ""
			if v.SDLCDir != "" {
				p := filepath.Join(v.SDLCDir, "scripts", "test-lock.sh")
				if _, err := os.Stat(p); err == nil {
					testLockPath = p
				}
			}
			if testLockPath == "" {
				p := filepath.Join(worktreePath, "scripts", "test-lock.sh")
				if _, err := os.Stat(p); err == nil {
					testLockPath = p
				}
			}

			if testLockPath != "" && strings.Contains(string(gateOut), "tampered") {
				restoreCmd := exec.CommandContext(ctx, testLockPath, "restore")
				restoreCmd.Dir = worktreePath
				_ = restoreCmd.Run()
				result.TamperedRestored = true
				combinedLog.WriteString("\n[Auto-remediation] Tampered test files restored via test-lock.sh.")
			}

			result.Log = combinedLog.String()
			return result, nil
		}
	}

	result.Log = combinedLog.String()
	return result, nil
}

// CheckAndRebase tests if the task branch can be cleanly rebased on the base branch.
func (v *Verifier) CheckAndRebase(ctx context.Context, worktreePath, baseBranch string) (bool, error) {
	if baseBranch == "" {
		baseBranch = "main"
	}

	// 1. Fetch or check base ref
	revCmd := exec.CommandContext(ctx, "git", "-C", worktreePath, "rev-parse", "HEAD")
	if err := revCmd.Run(); err != nil {
		return false, fmt.Errorf("invalid worktree git repository: %w", err)
	}

	// 2. Check merge-base
	mergeBaseCmd := exec.CommandContext(ctx, "git", "-C", worktreePath, "merge-base", "HEAD", baseBranch)
	mbOut, err := mergeBaseCmd.Output()
	if err != nil {
		// Base branch may not exist locally; try origin/<baseBranch>
		remoteBase := "origin/" + baseBranch
		mbCmd2 := exec.CommandContext(ctx, "git", "-C", worktreePath, "merge-base", "HEAD", remoteBase)
		mbOut2, err2 := mbCmd2.Output()
		if err2 != nil {
			return false, nil // Assume up to date or independent
		}
		mbOut = mbOut2
		baseBranch = remoteBase
	}

	// 3. Get base head commit
	baseHeadCmd := exec.CommandContext(ctx, "git", "-C", worktreePath, "rev-parse", baseBranch)
	baseHeadOut, err := baseHeadCmd.Output()
	if err != nil {
		return false, nil
	}

	// If merge-base == base HEAD, we are up-to-date!
	if strings.TrimSpace(string(mbOut)) == strings.TrimSpace(string(baseHeadOut)) {
		return false, nil // No rebase needed
	}

	// Otherwise base has advanced! Attempt rebase
	rebaseCmd := exec.CommandContext(ctx, "git", "-C", worktreePath, "rebase", baseBranch)
	rebaseOut, err := rebaseCmd.CombinedOutput()
	if err != nil {
		// Abort failed rebase
		_ = exec.CommandContext(ctx, "git", "-C", worktreePath, "rebase", "--abort").Run()
		return false, fmt.Errorf("rebase on %s conflicted: %s", baseBranch, string(rebaseOut))
	}

	return true, nil // Successfully rebased
}
