package a2a_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"agentforge/factory/internal/a2a"
	"agentforge/factory/internal/db"
)

func TestA2A_AgentCardManifest(t *testing.T) {
	tempDir := t.TempDir()
	database, err := db.Open(filepath.Join(tempDir, "a2a_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	router := a2a.NewRouter(database, nil)
	ts := httptest.NewServer(router.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/.well-known/agent-card.json")
	if err != nil {
		t.Fatalf("GET agent-card.json failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var card a2a.AgentCard
	if err := json.NewDecoder(resp.Body).Decode(&card); err != nil {
		t.Fatalf("failed to decode agent card: %v", err)
	}

	if card.Name != "factory-agents" {
		t.Errorf("expected card name 'factory-agents', got %q", card.Name)
	}
	if len(card.Skills) < 2 {
		t.Errorf("expected at least 2 skills in agent card, got %d", len(card.Skills))
	}
}

func TestA2A_SendMessageValidation(t *testing.T) {
	tempDir := t.TempDir()
	database, err := db.Open(filepath.Join(tempDir, "a2a_test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	router := a2a.NewRouter(database, nil)
	ts := httptest.NewServer(router.Handler())
	defer ts.Close()

	// 1. Invalid JSON-RPC method
	badReq := map[string]any{
		"jsonrpc": "2.0",
		"id":      "msg-1",
		"method":  "UnknownMethod",
		"params":  map[string]any{},
	}
	body, _ := json.Marshal(badReq)
	resp, err := http.Post(ts.URL+"/a2a/v1/message:send", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 for unknown method, got %d", resp.StatusCode)
	}

	// 2. Valid SendMessage JSON-RPC call
	validReq := a2a.SendMessageRequest{
		JSONRPC: "2.0",
		ID:      "msg-2",
		Method:  "SendMessage",
		Params: a2a.MessageParams{
			Sender:    "claude-builder",
			Recipient: "cursor-reviewer",
			ContextID: "task-100",
			Message: a2a.A2AMessagePayload{
				Role: "user",
				Parts: []map[string]any{
					{"type": "text", "text": "Please review changes."},
				},
			},
		},
	}
	validBody, _ := json.Marshal(validReq)
	postResp, err := http.Post(ts.URL+"/a2a/v1/message:send", "application/json", bytes.NewReader(validBody))
	if err != nil {
		t.Fatal(err)
	}
	if postResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", postResp.StatusCode)
	}

	var res a2a.SendMessageResponse
	if err := json.NewDecoder(postResp.Body).Decode(&res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if res.ID != "msg-2" || res.Result.Task.Status == "" {
		t.Errorf("unexpected SendMessage response: %+v", res)
	}
}
