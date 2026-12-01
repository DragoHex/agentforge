package a2a

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"agentforge/factory/internal/db"
)

type Router struct {
	db     *db.DB
	bridge BridgeInterface
	mux    *http.ServeMux
}

type BridgeInterface interface {
	HandleMessage(req SendMessageRequest) (*SendMessageResponse, error)
}

func NewRouter(database *db.DB, bridge BridgeInterface) *Router {
	r := &Router{
		db:     database,
		bridge: bridge,
		mux:    http.NewServeMux(),
	}
	r.registerRoutes()
	return r
}

func (r *Router) Handler() http.Handler {
	return r.mux
}

func (r *Router) registerRoutes() {
	r.mux.HandleFunc("/.well-known/agent-card.json", r.handleAgentCard)
	r.mux.HandleFunc("/a2a/v1/message:send", r.handleSendMessage)
}

func (r *Router) handleAgentCard(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	card := AgentCard{
		Name:         "factory-agents",
		Description:  "AgentForge peer review and subtask delegation agents",
		URL:          "http://127.0.0.1:8080/a2a/v1",
		Organization: "AgentForge Factory",
		Version:      "1.0.0",
		Skills: []SkillDefinition{
			{
				ID:          "code-review",
				Name:        "Automated Code Review",
				Description: "Reviews git diff against acceptance criteria, security, and repo standards",
			},
			{
				ID:          "subtask-delegation",
				Name:        "Subtask Delegation",
				Description: "Delegates focused sub-problem to a specialist agent",
			},
		},
		Interfaces: []AgentInterface{
			{
				URL:             "http://127.0.0.1:8080/a2a/v1/message:send",
				ProtocolBinding: "HTTP+JSON",
				ProtocolVersion: "1.0",
			},
		},
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(card)
}

func (r *Router) handleSendMessage(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var rpcReq SendMessageRequest
	if err := json.NewDecoder(req.Body).Decode(&rpcReq); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(SendMessageResponse{
			JSONRPC: "2.0",
			Error:   &RPCError{Code: -32700, Message: "Parse error"},
		})
		return
	}

	if rpcReq.Method != "SendMessage" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(SendMessageResponse{
			JSONRPC: "2.0",
			ID:      rpcReq.ID,
			Error:   &RPCError{Code: -32601, Message: fmt.Sprintf("Method %q not found", rpcReq.Method)},
		})
		return
	}

	// Persist message in SQLite
	dbMsg := &db.A2AMessage{
		ID:             fmt.Sprintf("msg-%d", time.Now().UnixNano()),
		ContextID:      rpcReq.Params.ContextID,
		SenderAgent:    rpcReq.Params.Sender,
		RecipientAgent: rpcReq.Params.Recipient,
		Method:         rpcReq.Method,
		MessageType:    "rpc_message",
		Parts:          rpcReq.Params.Message.Parts,
		Status:         "delivered",
	}
	_ = r.db.RecordA2AMessage(req.Context(), dbMsg)

	// If a custom bridge is provided, delegate to it
	if r.bridge != nil {
		resp, err := r.bridge.HandleMessage(rpcReq)
		if err == nil && resp != nil {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
	}

	// Default immediate working task response
	res := SendMessageResponse{
		JSONRPC: "2.0",
		ID:      rpcReq.ID,
		Result: TaskResult{
			Task: A2ATask{
				ID:        fmt.Sprintf("a2a-task-%d", time.Now().UnixMilli()),
				ContextID: rpcReq.Params.ContextID,
				Status:    "WORKING",
			},
		},
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}
