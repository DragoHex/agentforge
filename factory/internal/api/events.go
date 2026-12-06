package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"agentforge/factory/internal/events"
)

func (s *Server) SetEventHub(hub *events.Hub) {
	s.eventHub = hub
}

func (s *Server) handleSSEEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	if s.eventHub == nil {
		s.eventHub = events.NewHub()
	}

	subID, eventCh := s.eventHub.Subscribe()
	defer s.eventHub.Unsubscribe(subID)

	flusher.Flush()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-eventCh:
			if !ok {
				return
			}
			payloadBytes, err := json.Marshal(e)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, string(payloadBytes))
			flusher.Flush()
		}
	}
}
