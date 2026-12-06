package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"agentforge/factory/internal/a2a"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/engine"
	"agentforge/factory/internal/events"
)

type Server struct {
	db         *db.DB
	engine     *engine.Engine
	eventHub   *events.Hub
	mux        *http.ServeMux
	previewMgr *PreviewManager
}

func NewServer(database *db.DB, eng *engine.Engine) *Server {
	s := &Server{
		db:         database,
		engine:     eng,
		eventHub:   events.NewHub(),
		mux:        http.NewServeMux(),
		previewMgr: NewPreviewManager(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Router() http.Handler {
	return s.mux
}

func (s *Server) MountA2A(a2aRouter *a2a.Router) {
	s.mux.Handle("/.well-known/", a2aRouter.Handler())
	s.mux.Handle("/a2a/", a2aRouter.Handler())
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("/health", s.handleHealth)
	s.mux.HandleFunc("/api/events", s.handleSSEEvents)
	s.mux.HandleFunc("/api/tasks", s.handleTasks)
	s.mux.HandleFunc("/api/tasks/", s.handleTaskSubroutes)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		tasks, err := s.db.ListTasks(r.Context())
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to list tasks: %v", err), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(tasks)

	case http.MethodPost:
		var req struct {
			Title      string `json:"title"`
			Prompt     string `json:"prompt"`
			SpecPath   string `json:"spec_path"`
			RepoPath   string `json:"repo_path"`
			BaseBranch string `json:"base_branch"`
			Agent      string `json:"agent"`
			Tier       string `json:"tier"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request JSON", http.StatusBadRequest)
			return
		}

		if req.Title == "" {
			req.Title = "Untitled Task"
		}
		if req.BaseBranch == "" {
			req.BaseBranch = "main"
		}
		if req.Agent == "" {
			req.Agent = "claude"
		}
		if req.Tier == "" {
			req.Tier = "fast"
		}

		taskID := db.NewTaskID()
		task := &db.Task{
			ID:         taskID,
			Title:      req.Title,
			Prompt:     req.Prompt,
			SpecPath:   req.SpecPath,
			RepoPath:   req.RepoPath,
			BaseBranch: req.BaseBranch,
			TaskBranch: fmt.Sprintf("factory/%s", taskID),
			Agent:      req.Agent,
			Tier:       req.Tier,
			Status:     "pending",
		}

		if err := s.db.CreateTask(r.Context(), task); err != nil {
			http.Error(w, fmt.Sprintf("Failed to create task: %v", err), http.StatusInternalServerError)
			return
		}

		if s.eventHub != nil {
			s.eventHub.Broadcast(events.Event{
				Type:   events.TypeTaskCreated,
				TaskID: task.ID,
				Payload: map[string]any{
					"task_id":     task.ID,
					"title":       task.Title,
					"status":      task.Status,
					"agent":       task.Agent,
					"tier":        task.Tier,
					"task_branch": task.TaskBranch,
				},
			})
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(task)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleTaskSubroutes(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/tasks/")
	parts := strings.Split(trimmed, "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	taskID := parts[0]

	if len(parts) == 1 {
		// GET /api/tasks/{id}
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		task, err := s.db.GetTask(r.Context(), taskID)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(task)
		return
	}

	action := parts[1]
	switch action {
	case "spans":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		spans, err := s.db.ListSpans(r.Context(), taskID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(spans)

	case "diff":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		diffText, err := s.engine.GetTaskDiff(r.Context(), taskID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"diff": diffText})

	case "logs":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		logsText, err := s.db.GetTaskLogs(r.Context(), taskID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"logs": logsText})

	case "approve":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := s.engine.ApproveTask(r.Context(), taskID); err != nil {
			http.Error(w, fmt.Sprintf("Approval failed: %v", err), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "approved"})

	case "resume":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		task, err := s.db.GetTask(r.Context(), taskID)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		go func() {
			_ = s.engine.ExecuteTask(r.Context(), task)
		}()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "resumed"})

	case "preview":
		switch r.Method {
		case http.MethodPost:
			task, err := s.db.GetTask(r.Context(), taskID)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			url, port, err := s.previewMgr.Start(taskID, task.WorktreePath)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"preview_url": url,
				"port":        port,
				"status":      "running",
			})
		case http.MethodDelete:
			_ = s.previewMgr.Stop(taskID)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "stopped"})
		case http.MethodGet:
			url, port, ok := s.previewMgr.Get(taskID)
			if !ok {
				http.Error(w, "no active preview", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"preview_url": url,
				"port":        port,
				"status":      "running",
			})
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}

	case "abort":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := s.engine.AbortTask(r.Context(), taskID); err != nil {
			http.Error(w, fmt.Sprintf("Abort failed: %v", err), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "aborted"})

	default:
		http.NotFound(w, r)
	}
}
