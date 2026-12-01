package events_test

import (
	"testing"
	"time"

	"agentforge/factory/internal/events"
)

func TestEventHub_SubscribeBroadcastUnsubscribe(t *testing.T) {
	hub := events.NewHub()

	subID, ch := hub.Subscribe()
	if subID == "" || ch == nil {
		t.Fatalf("invalid subscription: id=%q", subID)
	}

	testEvent := events.Event{
		Type:      events.TypeTaskStatus,
		TaskID:    "task-123",
		Timestamp: time.Now().Unix(),
		Payload:   map[string]any{"status": "running"},
	}

	// Broadcast
	hub.Broadcast(testEvent)

	select {
	case received := <-ch:
		if received.Type != events.TypeTaskStatus || received.TaskID != "task-123" {
			t.Errorf("unexpected event received: %+v", received)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for event on channel")
	}

	// Unsubscribe
	hub.Unsubscribe(subID)

	// Broadcast again, should not receive
	hub.Broadcast(events.Event{Type: events.TypeTaskLog, TaskID: "task-123"})

	select {
	case extra, ok := <-ch:
		if ok {
			t.Errorf("expected channel closed or empty, got %+v", extra)
		}
	case <-time.After(50 * time.Millisecond):
		// Expected: nothing received
	}
}

func TestEventHub_SlowSubscriberNonBlocking(t *testing.T) {
	hub := events.NewHub()

	_, slowCh := hub.Subscribe()
	subFast, fastCh := hub.Subscribe()
	defer hub.Unsubscribe(subFast)

	for i := 0; i < 200; i++ {
		hub.Broadcast(events.Event{
			Type:   events.TypeTaskLog,
			TaskID: "task-burst",
		})
	}

	var receivedFast int
	for {
		select {
		case <-fastCh:
			receivedFast++
		default:
			goto done
		}
	}
done:
	if receivedFast == 0 {
		t.Error("fast subscriber should receive events despite slow subscriber")
	}
	_ = slowCh
}
