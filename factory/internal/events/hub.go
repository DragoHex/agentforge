package events

import (
	"crypto/rand"
	"fmt"
	"sync"
	"time"
)

const (
	TypeTaskCreated          = "task_created"
	TypeTaskStatus           = "task_status"
	TypeTaskLog              = "task_log"
	TypeTaskDiff             = "task_diff"
	TypeTaskUsage            = "task_usage"
	TypeA2AMessage           = "a2a_message"
	TypeTraceSpan            = "trace_span"
	TypeGateApprovalRequired = "gate_approval_required"
)

type Event struct {
	Type      string         `json:"type"`
	TaskID    string         `json:"task_id,omitempty"`
	Timestamp int64          `json:"timestamp"`
	Payload   map[string]any `json:"payload,omitempty"`
}

type Hub struct {
	mu          sync.RWMutex
	subscribers map[string]chan Event
	bufferSize  int
}

func NewHub() *Hub {
	return &Hub{
		subscribers: make(map[string]chan Event),
		bufferSize:  128,
	}
}

func (h *Hub) Subscribe() (string, <-chan Event) {
	h.mu.Lock()
	defer h.mu.Unlock()

	var b [8]byte
	_, _ = rand.Read(b[:])
	id := fmt.Sprintf("sub-%d-%x", time.Now().UnixNano(), b)

	ch := make(chan Event, h.bufferSize)
	h.subscribers[id] = ch

	return id, ch
}

func (h *Hub) Unsubscribe(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if ch, exists := h.subscribers[id]; exists {
		delete(h.subscribers, id)
		close(ch)
	}
}

// Broadcast sends event to all active subscribers without blocking.
func (h *Hub) Broadcast(e Event) {
	if e.Timestamp == 0 {
		e.Timestamp = time.Now().Unix()
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	for _, ch := range h.subscribers {
		select {
		case ch <- e:
		default:
			// Non-blocking: drop or overwrite oldest if subscriber buffer is full
		}
	}
}
