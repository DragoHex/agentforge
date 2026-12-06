package tui

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"agentforge/factory/internal/db"
	"agentforge/factory/internal/events"
)

type EventMsg events.Event

type TaskListMsg []db.Task

type TaskItem = db.Task

type TabType int

const (
	TabLogs TabType = iota
	TabDiff
	TabTraces
	TabSpec
)

type AgentStatus struct {
	Name      string
	TaskCount int
}

func isTaskActive(status string) bool {
	switch status {
	case "running", "pending", "verifying", "needs_review", "spec_review":
		return true
	default:
		return false
	}
}

func partitionTasks(tasks []TaskItem) []TaskItem {
	var active, historical []TaskItem
	for _, t := range tasks {
		if isTaskActive(t.Status) {
			active = append(active, t)
		} else {
			historical = append(historical, t)
		}
	}
	return append(active, historical...)
}

type Model struct {
	daemonURL   string
	database    *db.DB
	tasks       []TaskItem
	cursorIndex int
	activeTab   TabType
	activeLogs  string
	activeDiff  string
	activeSpans []*db.Span
	showTraces  bool
	width       int
	height      int
	scrollPos   int
	statusMsg   string
}

func NewModel(daemonURL string, initialTasks []db.Task, database ...*db.DB) Model {
	var dbConn *db.DB
	if len(database) > 0 {
		dbConn = database[0]
	}
	return Model{
		daemonURL:   daemonURL,
		database:    dbConn,
		tasks:       partitionTasks(initialTasks),
		cursorIndex: 0,
		activeTab:   TabLogs,
		width:       80,
		height:      24,
	}
}

func (m *Model) SetDB(d *db.DB) {
	m.database = d
}

func (m Model) Tasks() []TaskItem {
	return m.tasks
}

func (m Model) ActiveTasks() []TaskItem {
	var active []TaskItem
	for _, t := range m.tasks {
		if isTaskActive(t.Status) {
			active = append(active, t)
		}
	}
	return active
}

func (m Model) CompletedTasks() []TaskItem {
	var completed []TaskItem
	for _, t := range m.tasks {
		if !isTaskActive(t.Status) {
			completed = append(completed, t)
		}
	}
	return completed
}

// HistoricalTasks is an alias for CompletedTasks to preserve backwards compatibility.
func (m Model) HistoricalTasks() []TaskItem {
	return m.CompletedTasks()
}

func (m Model) RunningAgents() []AgentStatus {
	counts := make(map[string]int)
	for _, t := range m.tasks {
		if t.Status == "running" || t.Status == "verifying" {
			name := t.Agent
			if name == "" {
				name = "claude"
			}
			counts[name]++
		}
	}
	if len(counts) == 0 {
		return nil
	}
	var names []string
	for n := range counts {
		names = append(names, n)
	}
	sort.Strings(names)
	var agents []AgentStatus
	for _, n := range names {
		agents = append(agents, AgentStatus{
			Name:      n,
			TaskCount: counts[n],
		})
	}
	return agents
}

func (m Model) CursorIndex() int {
	return m.cursorIndex
}

func (m Model) ShowTraces() bool {
	return m.showTraces
}

func (m Model) ActiveTab() TabType {
	return m.activeTab
}

func (m Model) ActiveLogs() string {
	return m.activeLogs
}

func (m Model) SelectedTask() *TaskItem {
	if len(m.tasks) == 0 || m.cursorIndex < 0 || m.cursorIndex >= len(m.tasks) {
		return nil
	}
	return &m.tasks[m.cursorIndex]
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		listenToSSE(m.daemonURL),
		m.fetchCurrentTaskDetails(),
		fetchTaskListCmd(m.daemonURL, m.database),
		tickCmd(),
	)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "up", "k":
			if m.cursorIndex > 0 {
				m.cursorIndex--
				m.scrollPos = 0
				m.activeLogs = ""
				m.activeDiff = ""
				m.activeSpans = nil
				return m, m.fetchCurrentTaskDetails()
			}
		case "down", "j":
			if m.cursorIndex < len(m.tasks)-1 {
				m.cursorIndex++
				m.scrollPos = 0
				m.activeLogs = ""
				m.activeDiff = ""
				m.activeSpans = nil
				return m, m.fetchCurrentTaskDetails()
			}
		case "h":
			// Toggle between Active and Completed task sections
			numActive := len(m.ActiveTasks())
			numCompleted := len(m.CompletedTasks())
			if numActive > 0 && numCompleted > 0 {
				if m.cursorIndex < numActive {
					// Currently in active, jump to first completed
					m.cursorIndex = numActive
				} else {
					// Currently in completed, jump to first active
					m.cursorIndex = 0
				}
				m.scrollPos = 0
				m.activeLogs = ""
				m.activeDiff = ""
				m.activeSpans = nil
				return m, m.fetchCurrentTaskDetails()
			}
		case "g":
			if len(m.tasks) > 0 {
				m.cursorIndex = 0
				m.scrollPos = 0
				m.activeLogs = ""
				m.activeDiff = ""
				m.activeSpans = nil
				return m, m.fetchCurrentTaskDetails()
			}
		case "G":
			if len(m.tasks) > 0 {
				m.cursorIndex = len(m.tasks) - 1
				m.scrollPos = 0
				m.activeLogs = ""
				m.activeDiff = ""
				m.activeSpans = nil
				return m, m.fetchCurrentTaskDetails()
			}
		case "1":
			m.activeTab = TabLogs
			m.showTraces = false
		case "2":
			m.activeTab = TabDiff
			m.showTraces = false
			return m, m.fetchCurrentTaskDetails()
		case "3":
			m.activeTab = TabTraces
			m.showTraces = true
			return m, m.fetchCurrentTaskDetails()
		case "4":
			m.activeTab = TabSpec
			m.showTraces = false
		case "tab":
			m.activeTab = (m.activeTab + 1) % 4
			if m.activeTab == TabTraces {
				m.showTraces = true
			} else {
				m.showTraces = false
			}
			return m, m.fetchCurrentTaskDetails()
		case "t":
			m.showTraces = !m.showTraces
			if m.showTraces {
				m.activeTab = TabTraces
			} else {
				m.activeTab = TabLogs
			}
		case "a":
			if cur := m.SelectedTask(); cur != nil {
				m.statusMsg = fmt.Sprintf("[APPROVING] %s...", cur.ID)
				return m, approveTaskCmd(m.daemonURL, cur.ID, m.database)
			}
		case "R":
			m.statusMsg = "Refreshing task list..."
			return m, fetchTaskListCmd(m.daemonURL, m.database)
		case "r":
			if cur := m.SelectedTask(); cur != nil {
				m.statusMsg = fmt.Sprintf("[RESUMING] %s...", cur.ID)
				return m, resumeTaskCmd(m.daemonURL, cur.ID, m.database)
			}
		case "p":
			if cur := m.SelectedTask(); cur != nil {
				m.statusMsg = fmt.Sprintf("Launching preview for %s...", cur.ID)
				return m, previewTaskCmd(m.daemonURL, cur.ID)
			}
		case "x":
			if cur := m.SelectedTask(); cur != nil {
				m.statusMsg = fmt.Sprintf("[ABORTING] %s...", cur.ID)
				return m, abortTaskCmd(m.daemonURL, cur.ID, m.database)
			}
		case "pgup":
			if m.scrollPos > 5 {
				m.scrollPos -= 5
			} else {
				m.scrollPos = 0
			}
		case "pgdown":
			m.scrollPos += 5
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case TaskListMsg:
		curID := ""
		if cur := m.SelectedTask(); cur != nil {
			curID = cur.ID
		}
		m.tasks = partitionTasks([]TaskItem(msg))
		if curID != "" {
			for i, t := range m.tasks {
				if t.ID == curID {
					m.cursorIndex = i
					break
				}
			}
		}
		if m.cursorIndex >= len(m.tasks) && len(m.tasks) > 0 {
			m.cursorIndex = len(m.tasks) - 1
		}
		return m, m.fetchCurrentTaskDetails()

	case tickMsg:
		return m, tea.Batch(fetchTaskListCmd(m.daemonURL, m.database), tickCmd())

	case taskActionDoneMsg:
		if msg.success {
			m.statusMsg = fmt.Sprintf("[%s] %s", strings.ToUpper(msg.action), msg.taskID)
		} else if msg.err != "" {
			m.statusMsg = fmt.Sprintf("[%s ERROR] %s: %s", strings.ToUpper(msg.action), msg.taskID, msg.err)
		}
		return m, fetchTaskListCmd(m.daemonURL, m.database)

	case previewResultMsg:
		if msg.err != "" {
			m.statusMsg = fmt.Sprintf("[PREVIEW ERROR: %s]", msg.err)
		} else {
			m.statusMsg = fmt.Sprintf("[PREVIEW ACTIVE: %s]", msg.url)
		}

	case taskDetailsMsg:
		if cur := m.SelectedTask(); cur != nil && cur.ID == msg.taskID {
			m.activeDiff = msg.diff
			m.activeSpans = msg.spans
			if msg.logs != "" || cur.Status != "running" {
				m.activeLogs = msg.logs
			}
		}

	case EventMsg:
		e := events.Event(msg)
		found := false
		for i := range m.tasks {
			if m.tasks[i].ID == e.TaskID {
				found = true
				switch e.Type {
				case events.TypeTaskStatus:
					if st, ok := e.Payload["status"].(string); ok {
						m.tasks[i].Status = st
						curID := ""
						if cur := m.SelectedTask(); cur != nil {
							curID = cur.ID
						}
						m.tasks = partitionTasks(m.tasks)
						if curID != "" {
							for j, t := range m.tasks {
								if t.ID == curID {
									m.cursorIndex = j
									break
								}
							}
						}
					}
				case events.TypeTaskLog:
					if ch, ok := e.Payload["chunk"].(string); ok {
						if cur := m.SelectedTask(); cur != nil && cur.ID == e.TaskID {
							m.activeLogs += ch
						}
					}
				case events.TypeTaskUsage:
					if inTok, ok := e.Payload["prompt_tokens"].(float64); ok {
						m.tasks[i].TotalPromptTokens = int(inTok)
					}
					if outTok, ok := e.Payload["completion_tokens"].(float64); ok {
						m.tasks[i].TotalCompletionTokens = int(outTok)
					}
					if cost, ok := e.Payload["cost_usd"].(float64); ok {
						m.tasks[i].TotalCostUSD = cost
					}
				}
				break
			}
		}
		if !found && m.daemonURL != "" {
			return m, fetchTaskListCmd(m.daemonURL, m.database)
		}
	}

	return m, nil
}

func (m Model) View() tea.View {
	rendered := m.RenderView()
	v := tea.NewView(rendered)
	v.AltScreen = true
	return v
}

func (m Model) fetchCurrentTaskDetails() tea.Cmd {
	cur := m.SelectedTask()
	if cur == nil {
		return nil
	}
	taskID := cur.ID
	url := m.daemonURL
	dbConn := m.database
	worktreePath := cur.WorktreePath
	baseBranch := cur.BaseBranch
	if baseBranch == "" {
		baseBranch = "main"
	}

	return func() tea.Msg {
		msg := taskDetailsMsg{taskID: taskID}

		var httpSuccess bool
		if url != "" {
			client := &http.Client{Timeout: 800 * time.Millisecond}

			// Diff
			if resp, err := client.Get(fmt.Sprintf("%s/api/tasks/%s/diff", url, taskID)); err == nil {
				if resp.StatusCode == http.StatusOK {
					var p map[string]string
					if json.NewDecoder(resp.Body).Decode(&p) == nil {
						msg.diff = p["diff"]
						httpSuccess = true
					}
				}
				resp.Body.Close()
			}

			// Spans
			if resp, err := client.Get(fmt.Sprintf("%s/api/tasks/%s/spans", url, taskID)); err == nil {
				if resp.StatusCode == http.StatusOK {
					var spans []*db.Span
					if json.NewDecoder(resp.Body).Decode(&spans) == nil {
						msg.spans = spans
						httpSuccess = true
					}
				}
				resp.Body.Close()
			}

			// Past logs
			if resp, err := client.Get(fmt.Sprintf("%s/api/tasks/%s/logs", url, taskID)); err == nil {
				if resp.StatusCode == http.StatusOK {
					var p map[string]string
					if json.NewDecoder(resp.Body).Decode(&p) == nil {
						msg.logs = p["logs"]
						httpSuccess = true
					}
				}
				resp.Body.Close()
			}
		}

		// Fallback to local database if daemon is offline
		if !httpSuccess && dbConn != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			defer cancel()

			if logs, err := dbConn.GetTaskLogs(ctx, taskID); err == nil && logs != "" {
				msg.logs = logs
			}
			if spans, err := dbConn.ListSpans(ctx, taskID); err == nil {
				msg.spans = spans
			}
			if worktreePath != "" {
				if fi, err := os.Stat(worktreePath); err == nil && fi.IsDir() {
					cmd := exec.CommandContext(ctx, "git", "-C", worktreePath, "diff", baseBranch)
					if out, err := cmd.Output(); err == nil {
						msg.diff = string(out)
					}
				}
			}
		}

		return msg
	}
}

type taskDetailsMsg struct {
	taskID string
	diff   string
	spans  []*db.Span
	logs   string
}

func listenToSSE(daemonURL string) tea.Cmd {
	if daemonURL == "" {
		return nil
	}
	return func() tea.Msg {
		req, err := http.NewRequestWithContext(context.Background(), "GET", daemonURL+"/api/events", nil)
		if err != nil {
			return nil
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil
		}
		defer resp.Body.Close()

		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data: ") {
				dataStr := strings.TrimPrefix(line, "data: ")
				var e events.Event
				if err := json.Unmarshal([]byte(dataStr), &e); err == nil {
					return EventMsg(e)
				}
			}
		}
		return nil
	}
}

type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

type taskActionDoneMsg struct {
	taskID  string
	action  string
	success bool
	err     string
}

func approveTaskCmd(daemonURL, taskID string, database *db.DB) tea.Cmd {
	return func() tea.Msg {
		var approved bool
		if daemonURL != "" {
			client := &http.Client{Timeout: 800 * time.Millisecond}
			resp, err := client.Post(fmt.Sprintf("%s/api/tasks/%s/approve", daemonURL, taskID), "application/json", nil)
			if err == nil && resp != nil {
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					approved = true
				}
			}
		}
		if !approved && database != nil {
			ctx := context.Background()
			task, err := database.GetTask(ctx, taskID)
			if err == nil {
				if task.Status == "spec_review" {
					_ = database.LogEvent(ctx, task.ID, "egm_spec_approved", map[string]any{"override": true})
					_ = database.UpdateTaskStatus(ctx, task.ID, "pending")
				} else {
					if task.WorktreePath != "" && task.RepoPath != "" {
						_ = exec.Command("git", "-C", task.RepoPath, "checkout", task.BaseBranch).Run()
						_ = exec.Command("git", "-C", task.RepoPath, "merge", "--squash", task.TaskBranch).Run()
						commitMsg := fmt.Sprintf("feat: %s (task %s)", task.Title, task.ID)
						_ = exec.Command("git", "-C", task.RepoPath, "commit", "-m", commitMsg).Run()
						_ = exec.Command("git", "-C", task.RepoPath, "worktree", "remove", "--force", task.WorktreePath).Run()
						_ = exec.Command("git", "-C", task.RepoPath, "branch", "-D", task.TaskBranch).Run()
					}
					_ = database.UpdateTaskStatus(ctx, task.ID, "completed")
					_ = database.LogEvent(ctx, task.ID, "task_approved_and_merged", nil)
				}
				approved = true
			}
		}
		return taskActionDoneMsg{taskID: taskID, action: "approved", success: approved}
	}
}

func resumeTaskCmd(daemonURL, taskID string, database *db.DB) tea.Cmd {
	return func() tea.Msg {
		var resumed bool
		if daemonURL != "" {
			client := &http.Client{Timeout: 800 * time.Millisecond}
			resp, err := client.Post(fmt.Sprintf("%s/api/tasks/%s/resume", daemonURL, taskID), "application/json", nil)
			if err == nil && resp != nil {
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					resumed = true
				}
			}
		}
		if !resumed && database != nil {
			ctx := context.Background()
			_ = database.ResetTaskRetry(ctx, taskID)
			_ = database.UpdateTaskStatus(ctx, taskID, "pending")
			_ = database.LogEvent(ctx, taskID, "task_resumed", nil)
			resumed = true
		}
		return taskActionDoneMsg{taskID: taskID, action: "resumed", success: resumed}
	}
}

func abortTaskCmd(daemonURL, taskID string, database *db.DB) tea.Cmd {
	return func() tea.Msg {
		var aborted bool
		if daemonURL != "" {
			client := &http.Client{Timeout: 800 * time.Millisecond}
			resp, err := client.Post(fmt.Sprintf("%s/api/tasks/%s/abort", daemonURL, taskID), "application/json", nil)
			if err == nil && resp != nil {
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					aborted = true
				}
			}
		}
		if !aborted && database != nil {
			ctx := context.Background()
			task, err := database.GetTask(ctx, taskID)
			if err == nil {
				if task.WorktreePath != "" && task.RepoPath != "" {
					_ = exec.Command("git", "-C", task.RepoPath, "worktree", "remove", "--force", task.WorktreePath).Run()
					_ = exec.Command("git", "-C", task.RepoPath, "branch", "-D", task.TaskBranch).Run()
				}
				_ = database.UpdateTaskStatus(ctx, task.ID, "aborted")
				_ = database.LogEvent(ctx, task.ID, "task_aborted", nil)
				aborted = true
			}
		}
		return taskActionDoneMsg{taskID: taskID, action: "aborted", success: aborted}
	}
}

func fetchTaskListCmd(daemonURL string, database *db.DB) tea.Cmd {
	return func() tea.Msg {
		if daemonURL != "" {
			client := &http.Client{Timeout: 300 * time.Millisecond}
			resp, err := client.Get(fmt.Sprintf("%s/api/tasks", daemonURL))
			if err == nil {
				defer resp.Body.Close()
				var tasks []db.Task
				if err := json.NewDecoder(resp.Body).Decode(&tasks); err == nil && len(tasks) > 0 {
					return TaskListMsg(tasks)
				}
			}
		}
		if database != nil {
			tasks, err := database.ListTasks(context.Background())
			if err == nil {
				var items []db.Task
				for _, t := range tasks {
					items = append(items, *t)
				}
				return TaskListMsg(items)
			}
		}
		return nil
	}
}

type previewResultMsg struct {
	url string
	err string
}

func previewTaskCmd(daemonURL, taskID string) tea.Cmd {
	return func() tea.Msg {
		if daemonURL == "" {
			return previewResultMsg{err: "daemon offline"}
		}
		resp, err := http.Post(fmt.Sprintf("%s/api/tasks/%s/preview", daemonURL, taskID), "application/json", nil)
		if err != nil {
			return previewResultMsg{err: err.Error()}
		}
		defer resp.Body.Close()
		var p map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
			return previewResultMsg{err: "invalid response"}
		}
		if u, ok := p["preview_url"].(string); ok {
			_ = exec.Command("open", u).Start()
			return previewResultMsg{url: u}
		}
		if errMsg, ok := p["error"].(string); ok {
			return previewResultMsg{err: errMsg}
		}
		return previewResultMsg{err: "no web build found"}
	}
}
