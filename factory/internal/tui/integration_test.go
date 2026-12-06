package tui_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/api"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/engine"
	"agentforge/factory/internal/events"
	"agentforge/factory/internal/tui"
	"agentforge/factory/internal/verifier"
	"agentforge/factory/internal/worktree"
)

func setupLiveIntegrationGitRepo(t *testing.T) string {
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
	makeContent := "all: verify\nverify: test\ntest:\n\tgo test ./...\n"
	_ = os.WriteFile(filepath.Join(dir, "Makefile"), []byte(makeContent), 0644)
	goModContent := "module tui.live.test\n\ngo 1.22\n"
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goModContent), 0644)
	git("add", "-A")
	git("commit", "-m", "init tui test repo")

	return dir
}

func TestTUI_LiveCursorAgent_Integration(t *testing.T) {
	agentBin, err := exec.LookPath("agent")
	if err != nil {
		t.Skip("skipping live test: 'agent' binary not found on PATH")
	}

	ctx := context.Background()
	repoDir := setupLiveIntegrationGitRepo(t)
	sandboxesDir := t.TempDir()

	dbPath := filepath.Join(t.TempDir(), "tui_live.db")
	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, err := worktree.NewManager(sandboxesDir)
	if err != nil {
		t.Fatal(err)
	}

	hub := events.NewHub()
	v := verifier.NewVerifier("")
	adapterMap := map[string]adapters.AgentAdapter{
		"cursor": adapters.NewCursorAdapter(agentBin),
	}

	eng := engine.NewEngine(database, wtMgr, v, adapterMap, t.TempDir(), "")
	eng.SetEventHub(hub)

	server := api.NewServer(database, eng)
	server.SetEventHub(hub)
	ts := httptest.NewServer(server.Router())
	defer ts.Close()

	// 1. Create a task in database
	taskID := db.NewTaskID()
	task := &db.Task{
		ID:         taskID,
		Title:      "Add Health Probe",
		Prompt:     "Create pkg/health/probe.go with function Probe() string returning 'OK' and a test in pkg/health/probe_test.go. Verify 'go test ./...' passes.",
		RepoPath:   repoDir,
		BaseBranch: "main",
		TaskBranch: fmt.Sprintf("factory/%s", taskID),
		Agent:      "cursor",
		Tier:       "fast",
		Status:     "pending",
	}
	if err := database.CreateTask(ctx, task); err != nil {
		t.Fatal(err)
	}

	// 2. Initialize TUI Model pointing to daemon URL
	initialTasks := []db.Task{*task}
	m := tui.NewModel(ts.URL, initialTasks)

	// Test responsive terminal window resize
	mModel, _ := m.Update(tea.WindowSizeMsg{Width: 160, Height: 45})
	m = mModel.(tui.Model)

	// 3. Launch live Cursor Agent task in background
	taskDone := make(chan error, 1)
	go func() {
		taskDone <- eng.ExecuteTask(ctx, task)
	}()

	// 4. Connect to SSE stream
	subID, eventCh := hub.Subscribe()
	defer hub.Unsubscribe(subID)

	var receivedStatusRunning, receivedGateApproval bool
	timeout := time.After(90 * time.Second)

loop:
	for {
		select {
		case <-timeout:
			t.Fatal("timed out waiting for live task execution and stream")
		case err := <-taskDone:
			if err != nil {
				t.Fatalf("task execution failed: %v", err)
			}
			break loop
		case e := <-eventCh:
			mModel, _ := m.Update(tui.EventMsg(e))
			m = mModel.(tui.Model)
			if e.Type == events.TypeTaskStatus {
				if st, ok := e.Payload["status"].(string); ok && st == "running" {
					receivedStatusRunning = true
				}
			}
			if e.Type == events.TypeGateApprovalRequired {
				receivedGateApproval = true
			}
		}
	}

	if !receivedStatusRunning {
		t.Error("expected TUI model to receive running status event via stream")
	}
	if !receivedGateApproval {
		t.Error("expected TUI model to receive gate_approval_required event via stream")
	}

	// Verify task in TUI model updated to needs_review
	cur := m.SelectedTask()
	if cur == nil || cur.Status != "needs_review" {
		t.Errorf("expected selected task status 'needs_review', got %+v", cur)
	}

	// 5. Test tab switching in TUI
	// Tab 2: Diff
	mModel, cmd := m.Update(tea.KeyPressMsg{Code: '2'})
	m = mModel.(tui.Model)
	if m.ActiveTab() != tui.TabDiff {
		t.Errorf("expected active tab TabDiff, got %d", m.ActiveTab())
	}
	if cmd != nil {
		mModel, _ = m.Update(cmd())
		m = mModel.(tui.Model)
	}

	// Tab 3: Traces
	mModel, cmd = m.Update(tea.KeyPressMsg{Code: '3'})
	m = mModel.(tui.Model)
	if m.ActiveTab() != tui.TabTraces {
		t.Errorf("expected active tab TabTraces, got %d", m.ActiveTab())
	}
	if cmd != nil {
		mModel, _ = m.Update(cmd())
		m = mModel.(tui.Model)
	}

	// Tab 4: Spec
	mModel, _ = m.Update(tea.KeyPressMsg{Code: '4'})
	m = mModel.(tui.Model)
	if m.ActiveTab() != tui.TabSpec {
		t.Errorf("expected active tab TabSpec, got %d", m.ActiveTab())
	}

	// Verify rendered full-screen layout has >= 30 lines
	renderedFull := m.RenderView()
	if len(strings.Split(renderedFull, "\n")) < 30 {
		t.Errorf("expected full-screen rendered lines >= 30, got %d", len(strings.Split(renderedFull, "\n")))
	}

	// 6. Test TUI hotkey 'a' to approve task
	t.Log("==> Testing TUI approval hotkey 'a'...")
	mModel, cmd = m.Update(tea.KeyPressMsg{Code: 'a'})
	m = mModel.(tui.Model)
	if cmd != nil {
		_ = cmd() // executes approveTaskCmd
	}

	// Allow approval commit
	time.Sleep(500 * time.Millisecond)

	approved, err := database.GetTask(ctx, taskID)
	if err != nil {
		t.Fatal(err)
	}
	if approved.Status != "completed" {
		t.Errorf("expected approved task status 'completed', got %q", approved.Status)
	}

	// Verify git log on main
	gitLogCmd := exec.Command("git", "log", "--oneline")
	gitLogCmd.Dir = repoDir
	out, _ := gitLogCmd.CombinedOutput()
	t.Logf("Main git log after TUI approval:\n%s", string(out))
}
