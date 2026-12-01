package engine

import (
	"io"

	"agentforge/factory/internal/events"
)

type EventLogWriter struct {
	taskID   string
	eventHub interface{ Broadcast(events.Event) }
	writer   io.Writer
}

func NewEventLogWriter(taskID string, hub interface{ Broadcast(events.Event) }, base io.Writer) *EventLogWriter {
	return &EventLogWriter{
		taskID:   taskID,
		eventHub: hub,
		writer:   base,
	}
}

func (w *EventLogWriter) Write(p []byte) (n int, err error) {
	if w.writer != nil {
		n, err = w.writer.Write(p)
	} else {
		n = len(p)
	}

	if w.eventHub != nil && len(p) > 0 {
		w.eventHub.Broadcast(events.Event{
			Type:   events.TypeTaskLog,
			TaskID: w.taskID,
			Payload: map[string]any{
				"chunk": string(p),
			},
		})
	}

	return n, err
}
