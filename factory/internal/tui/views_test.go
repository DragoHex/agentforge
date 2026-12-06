package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"agentforge/factory/internal/db"
	"agentforge/factory/internal/tui"
)

func TestViews_RetroLayoutAndPanes(t *testing.T) {
	initialTasks := []db.Task{
		{
			ID:                    "task-fn-101",
			Title:                 "Fix Auth Expiry",
			Status:                "running",
			Agent:                 "cursor",
			Tier:                  "fast",
			TotalPromptTokens:     14200,
			TotalCompletionTokens: 520,
			TotalCostUSD:          0.048,
		},
		{
			ID:                    "task-fn-102",
			Title:                 "Add JWT TTL",
			Status:                "needs_review",
			Agent:                 "claude",
			Tier:                  "frontier",
			TotalPromptTokens:     8500,
			TotalCompletionTokens: 310,
			TotalCostUSD:          0.015,
		},
	}

	m := tui.NewModel("http://127.0.0.1:8080", initialTasks)

	rendered := m.RenderView()
	if !strings.Contains(rendered, "AGENTFORGE FACTORY") {
		t.Errorf("expected header in rendered view, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Fix Auth Expiry") {
		t.Errorf("expected task title in tasks pane, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "cursor") {
		t.Errorf("expected agent badge in tasks pane, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "[1] Logs") || !strings.Contains(rendered, "[2] Diff") {
		t.Errorf("expected tab bar in detail pane, got:\n%s", rendered)
	}

	spans := []*db.Span{
		{
			SpanID:      "root",
			Name:        "task.execute",
			SpanKind:    "CHAIN",
			StatusCode:  "OK",
			StartTimeNS: 1000,
			EndTimeNS:   2500000000,
		},
		{
			SpanID:       "turn1",
			ParentSpanID: "root",
			Name:         "agent.turn.1",
			SpanKind:     "AGENT",
			StatusCode:   "OK",
			StartTimeNS:  2000,
			EndTimeNS:    1800000000,
		},
		{
			SpanID:       "gate",
			ParentSpanID: "root",
			Name:         "gate.verify",
			SpanKind:     "CHAIN",
			StatusCode:   "OK",
			StartTimeNS:  1900000000,
			EndTimeNS:    2400000000,
		},
	}
	m.SetActiveSpans(spans)
	m.SetShowTraces(true)

	traceRendered := m.RenderView()
	if !strings.Contains(traceRendered, "task.execute") || !strings.Contains(traceRendered, "gate.verify") {
		t.Errorf("expected trace spans in waterfall view, got:\n%s", traceRendered)
	}
}

func TestViews_SmallTerminalNoPanic(t *testing.T) {
	m := tui.NewModel("", []db.Task{})
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("render view panicked on small terminal dimensions: %v", r)
		}
	}()
	_ = m.RenderView()
}

func TestViews_FullScreenResponsiveDimensions(t *testing.T) {
	initialTasks := []db.Task{
		{ID: "t-1", Title: "Task 1", Status: "running", Agent: "claude"},
		{ID: "t-2", Title: "Task 2", Status: "pending", Agent: "cursor"},
	}

	m := tui.NewModel("", initialTasks)

	mModel, _ := m.Update(tea.WindowSizeMsg{Width: 160, Height: 50})
	largeM := mModel.(tui.Model)

	renderedLarge := largeM.RenderView()
	linesLarge := strings.Split(renderedLarge, "\n")

	if len(linesLarge) < 30 {
		t.Errorf("expected view to scale with terminal height (50 rows), got %d lines", len(linesLarge))
	}
}

func TestViews_HistoricalLogsDisplayOnSelection(t *testing.T) {
	initialTasks := []db.Task{
		{ID: "task-done", Title: "Completed Task", Status: "completed"},
	}

	m := tui.NewModel("", initialTasks)
	m.SetActiveLogs("Past execution output:\n=== RUN TestSuccess\n--- PASS: TestSuccess (0.01s)\nPASS\n")

	rendered := m.RenderView()
	if !strings.Contains(rendered, "Past execution output") || !strings.Contains(rendered, "TestSuccess") {
		t.Errorf("expected view to render historical logs for completed task, got:\n%s", rendered)
	}
}

func TestViews_ActiveAndHistoricalTaskSplit(t *testing.T) {
	tasks := []db.Task{
		{ID: "t-active-1", Title: "Running Task", Status: "running", Agent: "cursor"},
		{ID: "t-hist-1", Title: "Failed Task", Status: "failed", Agent: "claude"},
		{ID: "t-hist-2", Title: "Completed Task", Status: "completed", Agent: "codex"},
	}

	m := tui.NewModel("", tasks)

	rendered := m.RenderView()
	if !strings.Contains(rendered, "ACTIVE TASKS (1)") {
		t.Errorf("expected view to contain ACTIVE TASKS (1), got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "COMPLETED TASKS (2)") {
		t.Errorf("expected view to contain COMPLETED TASKS (2), got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Running Task") || !strings.Contains(rendered, "Failed Task") || !strings.Contains(rendered, "Completed Task") {
		t.Errorf("expected all tasks to be rendered across splits, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "cursor (1)") {
		t.Errorf("expected running agent cursor (1) to be visible in view, got:\n%s", rendered)
	}

	// Test when 0 active tasks exist
	histOnlyTasks := []db.Task{
		{ID: "t-hist-1", Title: "Old Task 1", Status: "completed"},
		{ID: "t-hist-2", Title: "Old Task 2", Status: "failed"},
	}
	mHist := tui.NewModel("", histOnlyTasks)
	renderedHist := mHist.RenderView()
	if !strings.Contains(renderedHist, "ACTIVE TASKS (0)") || !strings.Contains(renderedHist, "No active tasks") {
		t.Errorf("expected empty active tasks box indicator, got:\n%s", renderedHist)
	}
	if !strings.Contains(renderedHist, "COMPLETED TASKS (2)") {
		t.Errorf("expected COMPLETED TASKS (2), got:\n%s", renderedHist)
	}
	if !strings.Contains(renderedHist, "IDLE") {
		t.Errorf("expected IDLE agent status when no tasks running, got:\n%s", renderedHist)
	}
}

func TestViews_SpecReviewBadgeAndTabRendering(t *testing.T) {
	tasks := []db.Task{
		{
			ID:     "t-spec-1",
			Title:  "Auth Spec Review",
			Status: "spec_review",
			Agent:  "claude",
			Tier:   "frontier",
			Prompt: "Implement OAuth2 with EGM",
		},
	}

	m := tui.NewModel("", tasks)
	rendered := m.RenderView()

	// 1. Verify [SPEC] badge rendered in tasks pane
	if !strings.Contains(rendered, "[SPEC]") {
		t.Errorf("expected [SPEC] badge in rendered view, got:\n%s", rendered)
	}

	// 2. Switch to Spec tab (activeTab = 3)
	mModel, _ := m.Update(tea.KeyPressMsg{Code: '4'})
	m = mModel.(tui.Model)

	specTabRendered := m.RenderView()
	if !strings.Contains(specTabRendered, "Auth Spec Review") {
		t.Errorf("expected spec tab to contain task title, got:\n%s", specTabRendered)
	}
	if !strings.Contains(specTabRendered, "Implement OAuth2 with EGM") {
		t.Errorf("expected spec tab to contain prompt, got:\n%s", specTabRendered)
	}
}

func TestViews_EqualSizeActiveAndCompletedBoxes(t *testing.T) {
	tasks := []db.Task{
		{ID: "t-active-1", Title: "Running Task 1", Status: "running", Agent: "cursor"},
		{ID: "t-active-2", Title: "Running Task 2", Status: "verifying", Agent: "cursor"},
		{ID: "t-done-1", Title: "Completed Task 1", Status: "completed", Agent: "claude"},
		{ID: "t-done-2", Title: "Completed Task 2", Status: "completed", Agent: "claude"},
		{ID: "t-fail-1", Title: "Failed Task 1", Status: "failed", Agent: "claude"},
	}

	testHeights := []int{24, 30, 50}

	for _, h := range testHeights {
		m := tui.NewModel("", tasks)
		mModel, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: h})
		m = mModel.(tui.Model)

		// 1. Verify tasks pane has equal-height active and completed frames
		paneStr := m.TasksPaneView()
		paneLines := strings.Split(paneStr, "\n")
		if len(paneLines) == 0 {
			t.Fatalf("h=%d: empty tasks pane", h)
		}

		// Count top rounded border '╭' in the tasks pane (should be exactly 2 boxes)
		var topBorderIndices []int
		var bottomBorderIndices []int
		for idx, line := range paneLines {
			if strings.Contains(line, "╭") {
				topBorderIndices = append(topBorderIndices, idx)
			}
			if strings.Contains(line, "╰") {
				bottomBorderIndices = append(bottomBorderIndices, idx)
			}
		}

		if len(topBorderIndices) != 2 || len(bottomBorderIndices) != 2 {
			t.Fatalf("h=%d: expected 2 stacked boxes, got %d top borders and %d bottom borders in pane:\n%s",
				h, len(topBorderIndices), len(bottomBorderIndices), paneStr)
		}

		activeBoxHeight := bottomBorderIndices[0] - topBorderIndices[0] + 1
		completedBoxHeight := bottomBorderIndices[1] - topBorderIndices[1] + 1

		if activeBoxHeight != completedBoxHeight {
			t.Errorf("h=%d: active box height (%d) != completed box height (%d)",
				h, activeBoxHeight, completedBoxHeight)
		}

		// 2. Verify total screen rendered height <= h (zero screen overflow)
		screen := m.RenderView()
		screenLines := strings.Split(screen, "\n")
		if len(screenLines) > h {
			t.Errorf("h=%d: screen overflow! rendered %d lines, max allowed is %d",
				h, len(screenLines), h)
		}
	}

	// 3. Verify equal heights when active tasks = 0 (completed tasks exist)
	histOnlyTasks := []db.Task{
		{ID: "t-done-1", Title: "Past Task 1", Status: "completed"},
		{ID: "t-done-2", Title: "Past Task 2", Status: "completed"},
	}
	mHist := tui.NewModel("", histOnlyTasks)
	mHistModel, _ := mHist.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	mHist = mHistModel.(tui.Model)

	paneStr := mHist.TasksPaneView()
	paneLines := strings.Split(paneStr, "\n")

	var topBorders []int
	var bottomBorders []int
	for idx, line := range paneLines {
		if strings.Contains(line, "╭") {
			topBorders = append(topBorders, idx)
		}
		if strings.Contains(line, "╰") {
			bottomBorders = append(bottomBorders, idx)
		}
	}
	if len(topBorders) != 2 || len(bottomBorders) != 2 {
		t.Fatalf("expected 2 stacked boxes for histOnlyTasks, got top=%v, bottom=%v", topBorders, bottomBorders)
	}

	hActive := bottomBorders[0] - topBorders[0] + 1
	hComp := bottomBorders[1] - topBorders[1] + 1
	if hActive != hComp {
		t.Errorf("expected equal heights with 0 active tasks, got active=%d, completed=%d", hActive, hComp)
	}

	// Verify no screen overflow for 0 active tasks
	screen := mHist.RenderView()
	if lines := len(strings.Split(screen, "\n")); lines > 24 {
		t.Errorf("screen overflow with 0 active tasks: %d lines > 24", lines)
	}
}
