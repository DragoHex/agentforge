package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

// NewTaskID generates a collision-resistant task ID with nanosecond precision and random entropy.
func NewTaskID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("task-%d-%x", time.Now().UnixNano(), b)
}

type DB struct {
	*sql.DB
}

type Task struct {
	ID                    string    `json:"id"`
	ParentTaskID          string    `json:"parent_task_id,omitempty"`
	DelegatedBy           string    `json:"delegated_by,omitempty"`
	Title                 string    `json:"title"`
	Prompt                string    `json:"prompt"`
	SpecPath              string    `json:"spec_path,omitempty"`
	RepoPath              string    `json:"repo_path"`
	BaseBranch            string    `json:"base_branch"`
	TaskBranch            string    `json:"task_branch"`
	Agent                 string    `json:"agent"`
	Tier                  string    `json:"tier"`
	Status                string    `json:"status"`
	WorktreePath          string    `json:"worktree_path,omitempty"`
	SessionID             string    `json:"session_id,omitempty"`
	RetryCount            int       `json:"retry_count"`
	BlockedByTaskID       string    `json:"blocked_by_task_id,omitempty"`
	TotalPromptTokens     int       `json:"total_prompt_tokens"`
	TotalCompletionTokens int       `json:"total_completion_tokens"`
	TotalCostUSD          float64   `json:"total_cost_usd"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

type TaskRun struct {
	ID                   string     `json:"id"`
	TaskID               string     `json:"task_id"`
	AttemptNumber        int        `json:"attempt_number"`
	SessionID            string     `json:"session_id,omitempty"`
	PromptTokens         int        `json:"prompt_tokens"`
	CompletionTokens     int        `json:"completion_tokens"`
	CacheReadTokens      int        `json:"cache_read_tokens"`
	CostUSD              float64    `json:"cost_usd"`
	ExitCode             *int       `json:"exit_code,omitempty"`
	StdoutLogPath        string     `json:"stdout_log_path,omitempty"`
	StderrLogPath        string     `json:"stderr_log_path,omitempty"`
	VerificationExitCode *int       `json:"verification_exit_code,omitempty"`
	VerificationLogPath  string     `json:"verification_log_path,omitempty"`
	StartedAt            time.Time  `json:"started_at"`
	CompletedAt          *time.Time `json:"completed_at,omitempty"`
}

type SpanEvent struct {
	Name        string         `json:"name"`
	TimestampNS int64          `json:"timestamp_ns"`
	Attributes  map[string]any `json:"attributes,omitempty"`
}

type Span struct {
	SpanID        string         `json:"span_id"`
	TraceID       string         `json:"trace_id"`
	ParentSpanID  string         `json:"parent_span_id,omitempty"`
	RunID         string         `json:"run_id,omitempty"`
	Name          string         `json:"name"`
	SpanKind      string         `json:"span_kind"`
	StatusCode    string         `json:"status_code"`
	StatusMessage string         `json:"status_message,omitempty"`
	StartTimeNS   int64          `json:"start_time_ns"`
	EndTimeNS     int64          `json:"end_time_ns"`
	Attributes    map[string]any `json:"attributes,omitempty"`
	Events        []SpanEvent    `json:"events,omitempty"`
}

type A2AMessage struct {
	ID             string           `json:"id"`
	ContextID      string           `json:"context_id"`
	SenderAgent    string           `json:"sender_agent"`
	RecipientAgent string           `json:"recipient_agent"`
	Method         string           `json:"method"`
	MessageType    string           `json:"message_type"`
	Parts          []map[string]any `json:"parts"`
	Status         string           `json:"status"`
	CreatedAt      time.Time        `json:"created_at"`
}

func Open(path string) (*DB, error) {
	dsn := fmt.Sprintf("%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)", path)
	rawDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite database: %w", err)
	}

	if err := migrateSchema(rawDB); err != nil {
		rawDB.Close()
		return nil, fmt.Errorf("failed to migrate schema: %w", err)
	}

	if _, err := rawDB.Exec(schemaSQL); err != nil {
		rawDB.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return &DB{DB: rawDB}, nil
}

func migrateSchema(rawDB *sql.DB) error {
	migrations := []string{
		"ALTER TABLE tasks ADD COLUMN parent_task_id TEXT;",
		"ALTER TABLE tasks ADD COLUMN delegated_by TEXT;",
		"ALTER TABLE task_runs ADD COLUMN stdout_log TEXT;",
		"ALTER TABLE task_runs ADD COLUMN stdout_log_path TEXT;",
		"ALTER TABLE task_runs ADD COLUMN stderr_log_path TEXT;",
		"ALTER TABLE task_runs ADD COLUMN started_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP;",
		"ALTER TABLE tasks ADD COLUMN retry_count INTEGER DEFAULT 0;",
		"ALTER TABLE tasks ADD COLUMN blocked_by_task_id TEXT;",
	}
	for _, m := range migrations {
		_, _ = rawDB.Exec(m)
	}
	return nil
}

func (db *DB) CreateTask(ctx context.Context, t *Task) error {
	query := `
INSERT INTO tasks (
    id, parent_task_id, delegated_by, title, prompt, spec_path, repo_path, base_branch, task_branch,
    agent, tier, status, worktree_path, session_id, retry_count, blocked_by_task_id
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
`
	var parentID, delegatedBy, blockedBy sql.NullString
	if t.ParentTaskID != "" {
		parentID = sql.NullString{String: t.ParentTaskID, Valid: true}
	}
	if t.DelegatedBy != "" {
		delegatedBy = sql.NullString{String: t.DelegatedBy, Valid: true}
	}
	if t.BlockedByTaskID != "" {
		blockedBy = sql.NullString{String: t.BlockedByTaskID, Valid: true}
	}

	_, err := db.DB.ExecContext(ctx, query,
		t.ID, parentID, delegatedBy, t.Title, t.Prompt, t.SpecPath, t.RepoPath, t.BaseBranch, t.TaskBranch,
		t.Agent, t.Tier, t.Status, t.WorktreePath, t.SessionID, t.RetryCount, blockedBy,
	)
	return err
}

func (db *DB) GetTask(ctx context.Context, id string) (*Task, error) {
	query := `
SELECT id, parent_task_id, delegated_by, title, prompt, spec_path, repo_path, base_branch, task_branch,
       agent, tier, status, worktree_path, session_id,
       COALESCE(retry_count, 0), COALESCE(blocked_by_task_id, ''),
       total_prompt_tokens, total_completion_tokens, total_cost_usd,
       created_at, updated_at
FROM tasks WHERE id = ?;
`
	var t Task
	var parentID, delegatedBy, specPath, worktreePath, sessionID, blockedByID sql.NullString
	var createdAtStr, updatedAtStr string

	err := db.DB.QueryRowContext(ctx, query, id).Scan(
		&t.ID, &parentID, &delegatedBy, &t.Title, &t.Prompt, &specPath, &t.RepoPath, &t.BaseBranch, &t.TaskBranch,
		&t.Agent, &t.Tier, &t.Status, &worktreePath, &sessionID,
		&t.RetryCount, &blockedByID,
		&t.TotalPromptTokens, &t.TotalCompletionTokens, &t.TotalCostUSD,
		&createdAtStr, &updatedAtStr,
	)
	if err != nil {
		return nil, err
	}

	t.ParentTaskID = parentID.String
	t.DelegatedBy = delegatedBy.String
	t.SpecPath = specPath.String
	t.WorktreePath = worktreePath.String
	t.SessionID = sessionID.String
	t.BlockedByTaskID = blockedByID.String

	return &t, nil
}

func (db *DB) UpdateTaskStatus(ctx context.Context, id, status string) error {
	query := `UPDATE tasks SET status = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?;`
	_, err := db.DB.ExecContext(ctx, query, status, id)
	return err
}

func (db *DB) UpdateTaskSpecPath(ctx context.Context, id, specPath string) error {
	query := `UPDATE tasks SET spec_path = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?;`
	_, err := db.DB.ExecContext(ctx, query, specPath, id)
	return err
}

func (db *DB) UpdateTaskSession(ctx context.Context, id, sessionID string) error {
	query := `UPDATE tasks SET session_id = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?;`
	_, err := db.DB.ExecContext(ctx, query, sessionID, id)
	return err
}

func (db *DB) UpdateTaskTotals(ctx context.Context, id string, promptTokens, completionTokens int, costUSD float64) error {
	query := `
UPDATE tasks SET 
    total_prompt_tokens = total_prompt_tokens + ?,
    total_completion_tokens = total_completion_tokens + ?,
    total_cost_usd = total_cost_usd + ?,
    updated_at = CURRENT_TIMESTAMP
WHERE id = ?;`
	_, err := db.DB.ExecContext(ctx, query, promptTokens, completionTokens, costUSD, id)
	return err
}

func (db *DB) GetDanglingTasks(ctx context.Context) ([]*Task, error) {
	query := `
SELECT id, parent_task_id, delegated_by, title, prompt, spec_path, repo_path, base_branch, task_branch,
       agent, tier, status, worktree_path, session_id,
       total_prompt_tokens, total_completion_tokens, total_cost_usd
FROM tasks
WHERE status IN ('running', 'verifying')
ORDER BY created_at ASC;
`
	rows, err := db.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []*Task
	for rows.Next() {
		var t Task
		var parentID, delegatedBy, specPath, worktreePath, sessionID sql.NullString
		if err := rows.Scan(
			&t.ID, &parentID, &delegatedBy, &t.Title, &t.Prompt, &specPath, &t.RepoPath, &t.BaseBranch, &t.TaskBranch,
			&t.Agent, &t.Tier, &t.Status, &worktreePath, &sessionID,
			&t.TotalPromptTokens, &t.TotalCompletionTokens, &t.TotalCostUSD,
		); err != nil {
			return nil, err
		}
		t.ParentTaskID = parentID.String
		t.DelegatedBy = delegatedBy.String
		t.SpecPath = specPath.String
		t.WorktreePath = worktreePath.String
		t.SessionID = sessionID.String
		tasks = append(tasks, &t)
	}
	return tasks, rows.Err()
}

func (db *DB) CreateTaskRun(ctx context.Context, r *TaskRun) error {
	query := `
INSERT INTO task_runs (
    id, task_id, attempt_number, session_id, started_at
) VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP);`
	_, err := db.DB.ExecContext(ctx, query, r.ID, r.TaskID, r.AttemptNumber, r.SessionID)
	return err
}

func (db *DB) CompleteTaskRun(ctx context.Context, runID string, exitCode, promptTok, complTok, cacheReadTok int, cost float64, verifExitCode int, verifLog, stdoutLog string) error {
	query := `
UPDATE task_runs SET
    exit_code = ?,
    prompt_tokens = ?,
    completion_tokens = ?,
    cache_read_tokens = ?,
    cost_usd = ?,
    verification_exit_code = ?,
    verification_log_path = ?,
    stdout_log = ?,
    completed_at = CURRENT_TIMESTAMP
WHERE id = ?;`
	_, err := db.DB.ExecContext(ctx, query, exitCode, promptTok, complTok, cacheReadTok, cost, verifExitCode, verifLog, stdoutLog, runID)
	return err
}

func (db *DB) GetTaskLogs(ctx context.Context, taskID string) (string, error) {
	query := `
SELECT COALESCE(stdout_log, '')
FROM task_runs
WHERE task_id = ?
ORDER BY attempt_number ASC;
`
	rows, err := db.DB.QueryContext(ctx, query, taskID)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var allLogs strings.Builder
	for rows.Next() {
		var l string
		if err := rows.Scan(&l); err != nil {
			return "", err
		}
		if l != "" {
			allLogs.WriteString(l)
		}
	}
	return allLogs.String(), rows.Err()
}

func (db *DB) LogEvent(ctx context.Context, taskID, eventType string, payload any) error {
	bytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal event payload: %w", err)
	}
	query := `INSERT INTO task_events (task_id, event_type, payload) VALUES (?, ?, ?);`
	_, err = db.DB.ExecContext(ctx, query, taskID, eventType, string(bytes))
	return err
}
func (db *DB) HasTaskEvent(ctx context.Context, taskID, eventType string) (bool, error) {
	query := `SELECT COUNT(*) FROM task_events WHERE task_id = ? AND event_type = ?;`
	var count int
	err := db.DB.QueryRowContext(ctx, query, taskID, eventType).Scan(&count)
	return count > 0, err
}

func (db *DB) GetLatestEventPayload(ctx context.Context, taskID, eventType string) (string, error) {
	query := `SELECT payload FROM task_events WHERE task_id = ? AND event_type = ? ORDER BY id DESC LIMIT 1;`
	var payload string
	err := db.DB.QueryRowContext(ctx, query, taskID, eventType).Scan(&payload)
	return payload, err
}

func (db *DB) ListTasks(ctx context.Context) ([]*Task, error) {
	return db.listTasksWithFilter(ctx, "", "")
}

func (db *DB) ListTasksByStatus(ctx context.Context, status string) ([]*Task, error) {
	return db.listTasksWithFilter(ctx, "WHERE status = ?", status)
}

func (db *DB) listTasksWithFilter(ctx context.Context, whereClause string, args ...any) ([]*Task, error) {
	query := fmt.Sprintf(`
SELECT id, parent_task_id, delegated_by, title, prompt, spec_path, repo_path, base_branch, task_branch,
       agent, tier, status, worktree_path, session_id,
       COALESCE(retry_count, 0), COALESCE(blocked_by_task_id, ''),
       total_prompt_tokens, total_completion_tokens, total_cost_usd,
       created_at, updated_at
FROM tasks
%s
ORDER BY created_at DESC;
`, whereClause)

	rows, err := db.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []*Task
	for rows.Next() {
		var t Task
		var parentID, delegatedBy, specPath, worktreePath, sessionID sql.NullString
		var blockedByID sql.NullString
		var createdAtStr, updatedAtStr string
		if err := rows.Scan(
			&t.ID, &parentID, &delegatedBy, &t.Title, &t.Prompt, &specPath, &t.RepoPath, &t.BaseBranch, &t.TaskBranch,
			&t.Agent, &t.Tier, &t.Status, &worktreePath, &sessionID,
			&t.RetryCount, &blockedByID,
			&t.TotalPromptTokens, &t.TotalCompletionTokens, &t.TotalCostUSD,
			&createdAtStr, &updatedAtStr,
		); err != nil {
			return nil, err
		}
		t.ParentTaskID = parentID.String
		t.DelegatedBy = delegatedBy.String
		t.SpecPath = specPath.String
		t.WorktreePath = worktreePath.String
		t.SessionID = sessionID.String
		t.BlockedByTaskID = blockedByID.String
		tasks = append(tasks, &t)
	}
	return tasks, rows.Err()
}

func (db *DB) IncrementTaskRetry(ctx context.Context, taskID string) (int, error) {
	query := `UPDATE tasks SET retry_count = COALESCE(retry_count, 0) + 1, updated_at = CURRENT_TIMESTAMP WHERE id = ?;`
	res, err := db.DB.ExecContext(ctx, query, taskID)
	if err != nil {
		return 0, err
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if rowsAffected == 0 {
		return 0, fmt.Errorf("task %q not found", taskID)
	}
	var count int
	err = db.DB.QueryRowContext(ctx, "SELECT COALESCE(retry_count, 0) FROM tasks WHERE id = ?;", taskID).Scan(&count)
	return count, err
}

func (db *DB) ResetTaskRetry(ctx context.Context, taskID string) error {
	query := `UPDATE tasks SET retry_count = 0, updated_at = CURRENT_TIMESTAMP WHERE id = ?;`
	res, err := db.DB.ExecContext(ctx, query, taskID)
	if err != nil {
		return err
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return fmt.Errorf("task %q not found", taskID)
	}
	return nil
}

func (db *DB) HasPendingDependents(ctx context.Context, taskID string) (bool, error) {
	query := `
SELECT COUNT(*)
FROM tasks
WHERE (parent_task_id = ? OR blocked_by_task_id = ?)
  AND status IN ('pending', 'running', 'verifying', 'needs_review');`
	var count int
	err := db.DB.QueryRowContext(ctx, query, taskID, taskID).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// Spans Telemetry CRUD

func (db *DB) CreateSpan(ctx context.Context, s *Span) error {
	attrsJSON, err := json.Marshal(s.Attributes)
	if err != nil {
		attrsJSON = []byte("{}")
	}
	eventsJSON, err := json.Marshal(s.Events)
	if err != nil {
		eventsJSON = []byte("[]")
	}

	query := `
INSERT INTO spans (
    span_id, trace_id, parent_span_id, run_id, name, span_kind,
    status_code, status_message, start_time_ns, end_time_ns, attributes, events
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
`
	var parentSpanID, runID, statusMsg sql.NullString
	if s.ParentSpanID != "" {
		parentSpanID = sql.NullString{String: s.ParentSpanID, Valid: true}
	}
	if s.RunID != "" {
		runID = sql.NullString{String: s.RunID, Valid: true}
	}
	if s.StatusMessage != "" {
		statusMsg = sql.NullString{String: s.StatusMessage, Valid: true}
	}

	_, err = db.DB.ExecContext(ctx, query,
		s.SpanID, s.TraceID, parentSpanID, runID, s.Name, s.SpanKind,
		s.StatusCode, statusMsg, s.StartTimeNS, s.EndTimeNS, string(attrsJSON), string(eventsJSON),
	)
	return err
}

func (db *DB) ListSpans(ctx context.Context, traceID string) ([]*Span, error) {
	query := `
SELECT span_id, trace_id, parent_span_id, run_id, name, span_kind,
       status_code, status_message, start_time_ns, end_time_ns, attributes, events
FROM spans
WHERE trace_id = ?
ORDER BY start_time_ns ASC;
`
	rows, err := db.DB.QueryContext(ctx, query, traceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var spans []*Span
	for rows.Next() {
		var s Span
		var parentSpanID, runID, statusMsg sql.NullString
		var attrsRaw, eventsRaw string

		if err := rows.Scan(
			&s.SpanID, &s.TraceID, &parentSpanID, &runID, &s.Name, &s.SpanKind,
			&s.StatusCode, &statusMsg, &s.StartTimeNS, &s.EndTimeNS, &attrsRaw, &eventsRaw,
		); err != nil {
			return nil, err
		}

		s.ParentSpanID = parentSpanID.String
		s.RunID = runID.String
		s.StatusMessage = statusMsg.String

		if attrsRaw != "" {
			_ = json.Unmarshal([]byte(attrsRaw), &s.Attributes)
		}
		if eventsRaw != "" {
			_ = json.Unmarshal([]byte(eventsRaw), &s.Events)
		}

		spans = append(spans, &s)
	}
	return spans, rows.Err()
}

// A2A Messages CRUD

func (db *DB) RecordA2AMessage(ctx context.Context, m *A2AMessage) error {
	partsJSON, err := json.Marshal(m.Parts)
	if err != nil {
		return fmt.Errorf("failed to marshal A2A parts: %w", err)
	}

	query := `
INSERT INTO a2a_messages (
    id, context_id, sender_agent, recipient_agent, method, message_type, parts, status
) VALUES (?, ?, ?, ?, ?, ?, ?, ?);
`
	_, err = db.DB.ExecContext(ctx, query,
		m.ID, m.ContextID, m.SenderAgent, m.RecipientAgent, m.Method, m.MessageType, string(partsJSON), m.Status,
	)
	return err
}

func (db *DB) GetA2AMessages(ctx context.Context, contextID string) ([]*A2AMessage, error) {
	query := `
SELECT id, context_id, sender_agent, recipient_agent, method, message_type, parts, status, created_at
FROM a2a_messages
WHERE context_id = ?
ORDER BY created_at ASC;
`
	rows, err := db.DB.QueryContext(ctx, query, contextID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var msgs []*A2AMessage
	for rows.Next() {
		var m A2AMessage
		var partsRaw string
		var createdAtStr string

		if err := rows.Scan(
			&m.ID, &m.ContextID, &m.SenderAgent, &m.RecipientAgent, &m.Method,
			&m.MessageType, &partsRaw, &m.Status, &createdAtStr,
		); err != nil {
			return nil, err
		}

		if partsRaw != "" {
			_ = json.Unmarshal([]byte(partsRaw), &m.Parts)
		}

		msgs = append(msgs, &m)
	}
	return msgs, rows.Err()
}
