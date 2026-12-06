CREATE TABLE IF NOT EXISTS tasks (
    id TEXT PRIMARY KEY,
    parent_task_id TEXT REFERENCES tasks(id) ON DELETE SET NULL,
    delegated_by TEXT,
    title TEXT NOT NULL,
    prompt TEXT NOT NULL,
    spec_path TEXT,
    repo_path TEXT NOT NULL,
    base_branch TEXT NOT NULL DEFAULT 'main',
    task_branch TEXT NOT NULL,
    agent TEXT NOT NULL DEFAULT 'claude',
    tier TEXT NOT NULL DEFAULT 'fast',
    status TEXT NOT NULL DEFAULT 'pending',
    worktree_path TEXT,
    session_id TEXT,
    retry_count INTEGER DEFAULT 0,
    blocked_by_task_id TEXT REFERENCES tasks(id) ON DELETE SET NULL,
    total_prompt_tokens INTEGER DEFAULT 0,
    total_completion_tokens INTEGER DEFAULT 0,
    total_cost_usd REAL DEFAULT 0.0,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS a2a_messages (
    id TEXT PRIMARY KEY,
    context_id TEXT NOT NULL,
    sender_agent TEXT NOT NULL,
    recipient_agent TEXT NOT NULL,
    method TEXT NOT NULL DEFAULT 'SendMessage',
    message_type TEXT NOT NULL,
    parts JSON NOT NULL,
    status TEXT NOT NULL DEFAULT 'delivered',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS task_runs (
    id TEXT PRIMARY KEY,
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    attempt_number INTEGER NOT NULL DEFAULT 1,
    session_id TEXT,
    prompt_tokens INTEGER DEFAULT 0,
    completion_tokens INTEGER DEFAULT 0,
    cache_read_tokens INTEGER DEFAULT 0,
    cost_usd REAL DEFAULT 0.0,
    exit_code INTEGER,
    stdout_log TEXT,
    stdout_log_path TEXT,
    stderr_log_path TEXT,
    verification_exit_code INTEGER,
    verification_log_path TEXT,
    started_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    completed_at TIMESTAMP
);

CREATE TABLE IF NOT EXISTS task_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL,
    payload JSON NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS spans (
    span_id TEXT PRIMARY KEY,
    trace_id TEXT NOT NULL,
    parent_span_id TEXT,
    run_id TEXT REFERENCES task_runs(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    span_kind TEXT NOT NULL DEFAULT 'INTERNAL',
    status_code TEXT NOT NULL DEFAULT 'OK',
    status_message TEXT,
    start_time_ns INTEGER NOT NULL,
    end_time_ns INTEGER,
    attributes JSON NOT NULL DEFAULT '{}',
    events JSON NOT NULL DEFAULT '[]'
);

CREATE VIRTUAL TABLE IF NOT EXISTS knowledge_fts USING fts5(
    item_id UNINDEXED,
    item_type,
    title,
    triggers,
    content,
    tokenize = 'porter unicode61'
);

CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status);
CREATE INDEX IF NOT EXISTS idx_tasks_parent ON tasks(parent_task_id);
CREATE INDEX IF NOT EXISTS idx_task_runs_task ON task_runs(task_id);
CREATE INDEX IF NOT EXISTS idx_task_events_task ON task_events(task_id);
CREATE INDEX IF NOT EXISTS idx_spans_trace ON spans(trace_id);
CREATE INDEX IF NOT EXISTS idx_spans_run ON spans(run_id);
CREATE INDEX IF NOT EXISTS idx_spans_status ON spans(status_code);
CREATE INDEX IF NOT EXISTS idx_a2a_context ON a2a_messages(context_id);
