package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"agentforge/factory/internal/db"
)

func (m *Model) SetActiveSpans(spans []*db.Span) {
	m.activeSpans = spans
}

func (m *Model) SetActiveLogs(logs string) {
	m.activeLogs = logs
}

func (m *Model) SetShowTraces(show bool) {
	m.showTraces = show
	if show {
		m.activeTab = TabTraces
	}
}

func (m *Model) SetActiveDiff(diff string) {
	m.activeDiff = diff
}

func (m *Model) SetStatusMessage(msg string) {
	m.statusMsg = msg
}

func (m Model) dimensions() (contentWidth, contentHeight, tasksWidth, detailWidth int) {
	w := m.width
	if w <= 0 {
		w = 80
	}
	h := m.height
	if h <= 0 {
		h = 24
	}

	targetPaneHeight := h - 4
	if targetPaneHeight%2 != 0 {
		targetPaneHeight--
	}
	if targetPaneHeight < 8 {
		targetPaneHeight = 8
	}

	contentHeight = targetPaneHeight

	tasksWidth = w * 30 / 100
	if tasksWidth < 30 {
		tasksWidth = 30
	}
	if tasksWidth > 45 {
		tasksWidth = 45
	}

	detailWidth = w - tasksWidth - 4
	if detailWidth < 30 {
		detailWidth = 30
	}

	contentWidth = w
	return
}

func (m Model) RenderView() string {
	w := m.width
	if w <= 0 {
		w = 80
	}
	h := m.height
	if h <= 0 {
		h = 24
	}

	if w < 50 || h < 10 {
		return fmt.Sprintf("Terminal window too small (%dx%d). Please resize.\n", w, h)
	}

	header := m.headerView(w)
	tasks := m.tasksPaneView()
	detail := m.detailPaneView()
	footer := m.footerView(w)

	mainPanes := lipgloss.JoinHorizontal(lipgloss.Top, tasks, detail)
	return lipgloss.JoinVertical(lipgloss.Left, header, mainPanes, footer)
}

func (m Model) headerView(fullWidth int) string {
	var totalTokens int
	var totalCost float64
	for _, t := range m.tasks {
		totalTokens += t.TotalPromptTokens + t.TotalCompletionTokens
		totalCost += t.TotalCostUSD
	}

	running := m.RunningAgents()
	var agentStr string
	if len(running) == 0 {
		agentStr = "AGENTS: " + AgentIdleBadge.Render("○ IDLE")
	} else {
		var parts []string
		for _, a := range running {
			parts = append(parts, fmt.Sprintf("%s (%d)", a.Name, a.TaskCount))
		}
		agentStr = "AGENTS: " + AgentRunningBadge.Render("● "+strings.Join(parts, ", "))
	}

	title := "AGENTFORGE FACTORY v2.1"
	stats := fmt.Sprintf("TASKS: %d | TOKENS: %dk | COST: $%.3f", len(m.tasks), totalTokens/1000, totalCost)

	rendered := fmt.Sprintf("%-26s │ %s │ %s", title, agentStr, stats)
	return HeaderStyle.Width(fullWidth - 2).Render(rendered)
}

func (m Model) TasksPaneView() string {
	return m.tasksPaneView()
}

func (m Model) tasksPaneView() string {
	_, contentHeight, tasksWidth, _ := m.dimensions()

	activeTasks := m.ActiveTasks()
	completedTasks := m.CompletedTasks()
	numActive := len(activeTasks)
	numCompleted := len(completedTasks)
	runningAgents := m.RunningAgents()

	sepWidth := tasksWidth - 4
	if sepWidth < 10 {
		sepWidth = 10
	}

	maxTitleLen := tasksWidth - 14
	if maxTitleLen < 8 {
		maxTitleLen = 8
	}

	var runningSummary string
	if len(runningAgents) == 0 {
		runningSummary = "AGENTS: " + AgentIdleBadge.Render("○ IDLE")
	} else {
		var parts []string
		for _, a := range runningAgents {
			parts = append(parts, fmt.Sprintf("%s (%d)", a.Name, a.TaskCount))
		}
		runningSummary = "AGENTS: " + AgentRunningBadge.Render("● "+strings.Join(parts, ", "))
	}

	renderCard := func(t TaskItem, isSelected bool) string {
		badge := "[RUN]"
		badgeStyle := BadgeRunning
		switch t.Status {
		case "spec_review":
			badge = "[SPEC]"
			badgeStyle = BadgeSpecReview
		case "needs_review":
			badge = "[WAIT]"
			badgeStyle = BadgeNeedsReview
		case "completed":
			badge = "[PASS]"
			badgeStyle = BadgeNeedsReview
		case "failed":
			badge = "[FAIL]"
			badgeStyle = BadgeFailed
		case "aborted":
			badge = "[ABRT]"
			badgeStyle = BadgeFailed
		case "pending":
			badge = "[IDLE]"
		}

		cursor := "  "
		if isSelected {
			cursor = "> "
		}

		title := t.Title
		if len(title) > maxTitleLen {
			title = title[:maxTitleLen-2] + ".."
		}

		line := fmt.Sprintf("%s%s %s\n   %s (%dk tok)\n",
			cursor,
			badgeStyle.Render(badge),
			title,
			t.Agent,
			(t.TotalPromptTokens+t.TotalCompletionTokens)/1000,
		)

		if isSelected {
			return SelectedTaskStyle.Render(line)
		}
		return line
	}

	// Compact fallback for very short terminals
	if contentHeight < 14 {
		var b strings.Builder
		b.WriteString(fmt.Sprintf("ACTIVE (%d) • %s\n%s\n", numActive, runningSummary, strings.Repeat("─", sepWidth)))
		if numActive == 0 {
			b.WriteString(" (No active tasks)\n")
		} else {
			for i, t := range activeTasks {
				b.WriteString(renderCard(t, i == m.cursorIndex))
			}
		}
		b.WriteString(fmt.Sprintf("COMPLETED (%d)\n%s\n", numCompleted, strings.Repeat("─", sepWidth)))
		if numCompleted == 0 {
			b.WriteString(" (No completed tasks)\n")
		} else {
			for i, t := range completedTasks {
				b.WriteString(renderCard(t, i+numActive == m.cursorIndex))
			}
		}
		return BoxStyle.Width(tasksWidth).Height(contentHeight).Render(b.String())
	}

	targetPaneHeight := contentHeight

	// Strictly equal outer box heights for Active and Completed tasks
	boxTotalHeight := targetPaneHeight / 2
	if boxTotalHeight < 4 {
		boxTotalHeight = 4
	}
	activeHeight := boxTotalHeight
	completedHeight := boxTotalHeight

	innerActiveLines := activeHeight - 2
	innerCompletedLines := completedHeight - 2

	// Upper Box: Active Tasks
	var ab strings.Builder
	ab.WriteString(fmt.Sprintf("ACTIVE TASKS (%d)\n%s\n%s\n", numActive, runningSummary, strings.Repeat("─", sepWidth)))
	if numActive == 0 {
		ab.WriteString(" (No active tasks)\n")
	} else {
		availLines := innerActiveLines - 3
		visibleCount := availLines / 2
		if visibleCount <= 0 {
			visibleCount = 1
		}
		scrollOffset := 0
		if m.cursorIndex < numActive && m.cursorIndex >= visibleCount {
			scrollOffset = m.cursorIndex - visibleCount + 1
		}
		endIndex := scrollOffset + visibleCount
		if endIndex > numActive {
			endIndex = numActive
		}
		for i := scrollOffset; i < endIndex; i++ {
			ab.WriteString(renderCard(activeTasks[i], i == m.cursorIndex))
		}
	}
	activeContent := truncateToMaxLines(ab.String(), innerActiveLines)
	activeBox := BoxStyle.Width(tasksWidth).Height(activeHeight).Render(activeContent)

	// Lower Box: Completed Tasks
	var hb strings.Builder
	hb.WriteString(fmt.Sprintf("COMPLETED TASKS (%d)\n%s\n", numCompleted, strings.Repeat("─", sepWidth)))
	if numCompleted == 0 {
		hb.WriteString(" (No completed tasks)\n")
	} else {
		availLines := innerCompletedLines - 2
		visibleCount := availLines / 2
		if visibleCount <= 0 {
			visibleCount = 1
		}
		relCursor := m.cursorIndex - numActive
		scrollOffset := 0
		if relCursor >= 0 && relCursor >= visibleCount {
			scrollOffset = relCursor - visibleCount + 1
		}
		endIndex := scrollOffset + visibleCount
		if endIndex > numCompleted {
			endIndex = numCompleted
		}
		for i := scrollOffset; i < endIndex; i++ {
			hb.WriteString(renderCard(completedTasks[i], i+numActive == m.cursorIndex))
		}
	}
	completedContent := truncateToMaxLines(hb.String(), innerCompletedLines)
	historyBox := BoxStyle.Width(tasksWidth).Height(completedHeight).Render(completedContent)

	return lipgloss.JoinVertical(lipgloss.Left, activeBox, historyBox)
}

func (m Model) detailPaneView() string {
	_, contentHeight, _, detailWidth := m.dimensions()

	var b strings.Builder
	cur := m.SelectedTask()
	if cur == nil {
		b.WriteString("Select a task to inspect output.")
		detailContent := truncateToMaxLines(b.String(), contentHeight-2)
		return BoxStyle.Width(detailWidth).Height(contentHeight).Render(detailContent)
	}

	b.WriteString(m.renderTabBar(detailWidth))
	b.WriteString("\n")

	switch m.activeTab {
	case TabDiff:
		b.WriteString(m.renderDiffTab(cur, contentHeight-3))
	case TabTraces:
		b.WriteString(m.renderTracesTab(cur, contentHeight-3))
	case TabSpec:
		b.WriteString(m.renderSpecTab(cur, contentHeight-3))
	default:
		b.WriteString(m.renderLogsTab(cur, contentHeight-3))
	}

	return BoxStyle.Width(detailWidth).Height(contentHeight).Render(b.String())
}

func (m Model) renderTabBar(detailWidth int) string {
	tabs := []struct {
		name string
		tab  TabType
	}{
		{"[1] Logs", TabLogs},
		{"[2] Diff", TabDiff},
		{"[3] Traces", TabTraces},
		{"[4] Spec", TabSpec},
	}

	var renderedTabs []string
	for _, t := range tabs {
		if m.activeTab == t.tab {
			renderedTabs = append(renderedTabs, TabActiveStyle.Render(t.name))
		} else {
			renderedTabs = append(renderedTabs, TabInactiveStyle.Render(t.name))
		}
	}

	tabBar := strings.Join(renderedTabs, " ")
	sepWidth := detailWidth - 4
	if sepWidth < 20 {
		sepWidth = 20
	}
	return tabBar + "\n" + strings.Repeat("─", sepWidth)
}

func (m Model) renderLogsTab(cur *TaskItem, maxLines int) string {
	if m.activeLogs == "" {
		if isTaskActive(cur.Status) {
			return fmt.Sprintf("Waiting for agent logs...\nPrompt: %s\n", cur.Prompt)
		}
		return fmt.Sprintf("[No execution logs recorded for task %s]\n\nPROMPT:\n%s\n", cur.ID, cur.Prompt)
	}

	lines := strings.Split(m.activeLogs, "\n")
	return sliceLinesWithOffset(lines, m.scrollPos, maxLines)
}

func (m Model) renderDiffTab(cur *TaskItem, maxLines int) string {
	if m.activeDiff == "" {
		return fmt.Sprintf("[No modified files in sandbox or diff clean for task %s]\n", cur.ID)
	}

	lines := strings.Split(m.activeDiff, "\n")
	var colorized []string
	for _, line := range lines {
		if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
			colorized = append(colorized, DiffAddStyle.Render(line))
		} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
			colorized = append(colorized, DiffRemoveStyle.Render(line))
		} else if strings.HasPrefix(line, "@@") {
			colorized = append(colorized, DiffHunkStyle.Render(line))
		} else {
			colorized = append(colorized, line)
		}
	}

	return sliceLinesWithOffset(colorized, m.scrollPos, maxLines)
}

func (m Model) renderTracesTab(cur *TaskItem, maxLines int) string {
	if len(m.activeSpans) == 0 {
		return fmt.Sprintf("[No execution traces recorded for task %s]\n", cur.ID)
	}

	var traceLines []string
	for _, s := range m.activeSpans {
		durMs := float64(s.EndTimeNS-s.StartTimeNS) / 1e6
		status := s.StatusCode
		statusFormatted := BadgeRunning.Render("[" + status + "]")
		if status == "OK" {
			statusFormatted = BadgeNeedsReview.Render("[OK]")
		} else if status == "ERROR" {
			statusFormatted = BadgeFailed.Render("[ERR]")
		}

		if s.ParentSpanID == "" {
			traceLines = append(traceLines, fmt.Sprintf("▼ %-18s (%.1fms) %s", s.Name, durMs, statusFormatted))
		} else {
			traceLines = append(traceLines, fmt.Sprintf("  ├ %-16s (%.1fms) %s", s.Name, durMs, statusFormatted))
		}
	}

	return sliceLinesWithOffset(traceLines, m.scrollPos, maxLines)
}

func (m Model) renderSpecTab(cur *TaskItem, maxLines int) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("TASK ID:       %s\n", cur.ID))
	b.WriteString(fmt.Sprintf("TITLE:         %s\n", cur.Title))
	b.WriteString(fmt.Sprintf("STATUS:        %s\n", cur.Status))
	b.WriteString(fmt.Sprintf("AGENT / TIER:  %s / %s\n", cur.Agent, cur.Tier))
	if cur.RepoPath != "" {
		b.WriteString(fmt.Sprintf("REPO PATH:     %s\n", cur.RepoPath))
	}
	if cur.BaseBranch != "" {
		b.WriteString(fmt.Sprintf("BASE BRANCH:   %s\n", cur.BaseBranch))
	}
	if cur.TaskBranch != "" {
		b.WriteString(fmt.Sprintf("TASK BRANCH:   %s\n", cur.TaskBranch))
	}
	if cur.SpecPath != "" {
		b.WriteString(fmt.Sprintf("SPEC PATH:     %s\n", cur.SpecPath))
	}
	if cur.WorktreePath != "" {
		b.WriteString(fmt.Sprintf("WORKTREE:      %s\n", cur.WorktreePath))
	}
	if cur.SessionID != "" {
		b.WriteString(fmt.Sprintf("SESSION ID:    %s\n", cur.SessionID))
	}
	b.WriteString(fmt.Sprintf("TOKENS:        prompt=%d, compl=%d\n", cur.TotalPromptTokens, cur.TotalCompletionTokens))
	b.WriteString(fmt.Sprintf("COST:          $%.4f\n", cur.TotalCostUSD))
	if !cur.CreatedAt.IsZero() {
		b.WriteString(fmt.Sprintf("CREATED AT:    %s\n", cur.CreatedAt.Format("2006-01-02 15:04:05")))
	}
	if !cur.UpdatedAt.IsZero() {
		b.WriteString(fmt.Sprintf("UPDATED AT:    %s\n", cur.UpdatedAt.Format("2006-01-02 15:04:05")))
	}

	// If database is present, check for EGM Review Report
	if m.database != nil {
		if payload, err := m.database.GetLatestEventPayload(context.Background(), cur.ID, "egm_review_report"); err == nil && payload != "" {
			var report map[string]any
			if json.Unmarshal([]byte(payload), &report) == nil {
				b.WriteString("\n=== EGM GOLDFISH REVIEW REPORT ===\n")
				if verdict, ok := report["verdict"].(string); ok {
					b.WriteString(fmt.Sprintf("VERDICT: %s\n", verdict))
				}
				if raw, ok := report["raw_markdown"].(string); ok && raw != "" {
					b.WriteString("\n" + raw + "\n")
				}
			}
		}
	}

	b.WriteString("\n--- PROMPT / SPEC ---\n")
	b.WriteString(cur.Prompt)
	b.WriteString("\n")

	lines := strings.Split(b.String(), "\n")
	return sliceLinesWithOffset(lines, m.scrollPos, maxLines)
}

func truncateToMaxLines(s string, maxLines int) string {
	if maxLines <= 0 {
		return ""
	}
	rawLines := strings.Split(s, "\n")
	var lines []string
	for _, l := range rawLines {
		lines = append(lines, l)
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	return strings.Join(lines, "\n")
}
func sliceLinesWithOffset(lines []string, offset, maxLines int) string {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(lines) {
		offset = len(lines) - 1
		if offset < 0 {
			offset = 0
		}
	}

	end := offset + maxLines
	if end > len(lines) {
		end = len(lines)
	}

	return strings.Join(lines[offset:end], "\n")
}

func (m Model) footerView(fullWidth int) string {
	keys := "[↑/↓] Nav   [h] Active/Completed   [1..4/Tab] Tabs   [p] Preview   [a] Approve   [r] Resume   [x] Abort   [pgup/pgdn] Scroll   [q] Quit"
	if fullWidth < 105 {
		keys = "[↑/↓] Nav [h] Pane [1..4] Tabs [p] Prev [a] Appr [r] Retry [x] Abort [q] Quit"
	}

	if m.statusMsg != "" {
		statusLine := StatusAlertStyle.Render(m.statusMsg)
		return FooterStyle.Width(fullWidth - 2).Render(keys + "\n" + statusLine)
	}

	return FooterStyle.Width(fullWidth - 2).Render(keys)
}
