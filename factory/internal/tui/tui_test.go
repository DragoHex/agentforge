package tui_test

import (
	"context"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"agentforge/factory/internal/db"
	"agentforge/factory/internal/events"
	"agentforge/factory/internal/tui"
)

func TestModel_InitAndKeyNavigation(t *testing.T) {
	initialTasks := []db.Task{
		{ID: "task-1", Title: "Task 1", Status: "running"},
		{ID: "task-2", Title: "Task 2", Status: "pending"},
		{ID: "task-3", Title: "Task 3", Status: "needs_review"},
	}

	m := tui.NewModel("http://127.0.0.1:8080", initialTasks)

	if m.CursorIndex() != 0 {
		t.Errorf("expected cursor index 0, got %d", m.CursorIndex())
	}

	mModel, _ := m.Update(tea.KeyPressMsg{Code: 'j'})
	m = mModel.(tui.Model)
	if m.CursorIndex() != 1 {
		t.Errorf("expected cursor index 1 after 'j', got %d", m.CursorIndex())
	}

	mModel, _ = m.Update(tea.KeyPressMsg{Code: 'j'})
	m = mModel.(tui.Model)
	if m.CursorIndex() != 2 {
		t.Errorf("expected cursor index 2 after 'j', got %d", m.CursorIndex())
	}

	// Boundary check
	mModel, _ = m.Update(tea.KeyPressMsg{Code: 'j'})
	m = mModel.(tui.Model)
	if m.CursorIndex() != 2 {
		t.Errorf("cursor should stay at 2 at bottom boundary, got %d", m.CursorIndex())
	}

	// Press up / k
	mModel, _ = m.Update(tea.KeyPressMsg{Code: 'k'})
	m = mModel.(tui.Model)
	if m.CursorIndex() != 1 {
		t.Errorf("expected cursor index 1 after 'k', got %d", m.CursorIndex())
	}

	// Toggle traces: 't'
	if m.ShowTraces() {
		t.Error("showTraces should default to false")
	}
	mModel, _ = m.Update(tea.KeyPressMsg{Code: 't'})
	m = mModel.(tui.Model)
	if !m.ShowTraces() {
		t.Error("showTraces should be true after 't'")
	}
	mModel, _ = m.Update(tea.KeyPressMsg{Code: 't'})
	m = mModel.(tui.Model)
	if m.ShowTraces() {
		t.Error("showTraces should toggle back to false")
	}
}

func TestModel_EventMsgUpdatesState(t *testing.T) {
	initialTasks := []db.Task{
		{ID: "task-1", Title: "Task 1", Status: "running"},
	}

	m := tui.NewModel("http://127.0.0.1:8080", initialTasks)

	// Status update event
	eventStatus := events.Event{
		Type:   events.TypeTaskStatus,
		TaskID: "task-1",
		Payload: map[string]any{
			"status": "needs_review",
		},
	}
	mModel, _ := m.Update(tui.EventMsg(eventStatus))
	m = mModel.(tui.Model)

	task := m.SelectedTask()
	if task == nil || task.Status != "needs_review" {
		t.Errorf("expected task status updated to 'needs_review', got %+v", task)
	}

	// Log chunk event
	eventLog := events.Event{
		Type:   events.TypeTaskLog,
		TaskID: "task-1",
		Payload: map[string]any{
			"chunk": "Compiling pkg/auth/token.go...\n",
		},
	}
	mModel, _ = m.Update(tui.EventMsg(eventLog))
	m = mModel.(tui.Model)
	if m.ActiveLogs() != "Compiling pkg/auth/token.go...\n" {
		t.Errorf("expected active logs appended, got %q", m.ActiveLogs())
	}
}

func TestModel_OfflineApproveMovesToCompleted(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "offline_tui.db")
	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	task := &db.Task{
		ID:         "task-wait-1",
		Title:      "Waiting Task",
		Prompt:     "test",
		RepoPath:   tempDir,
		TaskBranch: "factory/task-wait-1",
		Agent:      "cursor",
		Tier:       "fast",
		Status:     "needs_review",
	}
	_ = database.CreateTask(context.Background(), task)
	_ = database.UpdateTaskStatus(context.Background(), task.ID, "needs_review")

	m := tui.NewModel("", []db.Task{*task}, database)
	if len(m.ActiveTasks()) != 1 {
		t.Fatalf("expected 1 active task before approve, got %d", len(m.ActiveTasks()))
	}

	// Press 'a' (Approve)
	mModel, cmd := m.Update(tea.KeyPressMsg{Code: 'a'})
	m = mModel.(tui.Model)
	if cmd == nil {
		t.Fatal("expected non-nil cmd from pressing 'a'")
	}

	// Execute command (should approve offline in SQLite)
	msg := cmd()
	if msg != nil {
		mModel, _ = m.Update(msg)
		m = mModel.(tui.Model)
	}

	// Verify task in SQLite transitioned to 'completed'
	updated, _ := database.GetTask(context.Background(), task.ID)
	if updated.Status != "completed" {
		t.Errorf("expected task in SQLite to be 'completed', got %q", updated.Status)
	}
}

func TestModel_OfflineAbortMovesToCompleted(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "offline_abort.db")
	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	task := &db.Task{
		ID:         "task-running-zombie",
		Title:      "Stuck Running Task",
		Prompt:     "test",
		RepoPath:   tempDir,
		TaskBranch: "factory/task-running-zombie",
		Agent:      "cursor",
		Tier:       "fast",
		Status:     "running",
	}
	_ = database.CreateTask(context.Background(), task)
	_ = database.UpdateTaskStatus(context.Background(), task.ID, "running")

	m := tui.NewModel("", []db.Task{*task}, database)

	// Press 'x' (Abort)
	mModel, cmd := m.Update(tea.KeyPressMsg{Code: 'x'})
	m = mModel.(tui.Model)
	if cmd == nil {
		t.Fatal("expected non-nil cmd from pressing 'x'")
	}

	// Execute command (should abort offline in SQLite)
	msg := cmd()
	if msg != nil {
		mModel, _ = m.Update(msg)
		m = mModel.(tui.Model)
	}

	// Verify task in SQLite transitioned to 'aborted'
	updated, _ := database.GetTask(context.Background(), task.ID)
	if updated.Status != "aborted" {
		t.Errorf("expected task in SQLite to be 'aborted', got %q", updated.Status)
	}
}

func TestModel_OfflineRefreshFetchesFromDB(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "offline_refresh.db")
	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	m := tui.NewModel("", []db.Task{}, database)
	if len(m.Tasks()) != 0 {
		t.Fatalf("expected 0 initial tasks, got %d", len(m.Tasks()))
	}

	// Add new task in SQLite
	newTask := &db.Task{
		ID:         "task-external-new",
		Title:      "Externally Added Task",
		Prompt:     "test",
		RepoPath:   tempDir,
		TaskBranch: "factory/task-external-new",
		Agent:      "claude",
		Tier:       "fast",
		Status:     "completed",
	}
	_ = database.CreateTask(context.Background(), newTask)

	// Press 'R' to refresh
	mModel, cmd := m.Update(tea.KeyPressMsg{Code: 'R'})
	m = mModel.(tui.Model)
	if cmd == nil {
		t.Fatal("expected non-nil cmd from pressing 'R'")
	}

	msg := cmd()
	if msg != nil {
		mModel, _ = m.Update(msg)
		m = mModel.(tui.Model)
	}

	if len(m.Tasks()) != 1 || m.Tasks()[0].ID != "task-external-new" {
		t.Errorf("expected task list to be refreshed from SQLite, got %+v", m.Tasks())
	}
}
