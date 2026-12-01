package api_test

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentforge/factory/internal/adapters"
	"agentforge/factory/internal/api"
	"agentforge/factory/internal/db"
	"agentforge/factory/internal/engine"
	"agentforge/factory/internal/events"
	"agentforge/factory/internal/verifier"
	"agentforge/factory/internal/worktree"
)

func TestAPI_SSEStreamEndpoint(t *testing.T) {
	tempDir := t.TempDir()
	database, err := db.Open(filepath.Join(tempDir, "sse_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	wtMgr, _ := worktree.NewManager(filepath.Join(tempDir, "sandboxes"))
	v := verifier.NewVerifier("")
	hub := events.NewHub()

	eng := engine.NewEngine(database, wtMgr, v, map[string]adapters.AgentAdapter{}, tempDir, tempDir)
	eng.SetEventHub(hub)

	server := api.NewServer(database, eng)
	server.SetEventHub(hub)

	ts := httptest.NewServer(server.Router())
	defer ts.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /api/events failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Errorf("expected Content-Type text/event-stream, got %q", ct)
	}

	// Broadcast test event
	go func() {
		time.Sleep(50 * time.Millisecond)
		hub.Broadcast(events.Event{
			Type:   events.TypeTaskStatus,
			TaskID: "task-sse-1",
			Payload: map[string]any{
				"status": "running",
			},
		})
	}()

	scanner := bufio.NewScanner(resp.Body)
	var eventTypeReceived string
	var dataReceived string

	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "event: ") {
			eventTypeReceived = strings.TrimPrefix(line, "event: ")
		} else if strings.HasPrefix(line, "data: ") {
			dataReceived = strings.TrimPrefix(line, "data: ")
			break
		}
	}

	if eventTypeReceived != events.TypeTaskStatus {
		t.Errorf("expected event: task_status, got %q", eventTypeReceived)
	}
	if !strings.Contains(dataReceived, "task-sse-1") {
		t.Errorf("expected data to contain 'task-sse-1', got %q", dataReceived)
	}
}
