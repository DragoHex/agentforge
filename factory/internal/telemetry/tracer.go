package telemetry

import (
	"context"
	"fmt"
	"sync"
	"time"

	"agentforge/factory/internal/db"
)

type Tracer struct {
	db *db.DB
}

func NewTracer(database *db.DB) *Tracer {
	return &Tracer{db: database}
}

type ActiveSpan struct {
	tracer       *Tracer
	SpanID       string
	TraceID      string
	ParentSpanID string
	RunID        string
	Name         string
	SpanKind     string
	StartTimeNS  int64

	mu         sync.Mutex
	attributes map[string]any
	events     []db.SpanEvent
}

func (t *Tracer) StartSpan(traceID, parentSpanID, name, spanKind string) *ActiveSpan {
	spanID := fmt.Sprintf("spn-%d", time.Now().UnixNano())
	return &ActiveSpan{
		tracer:       t,
		SpanID:       spanID,
		TraceID:      traceID,
		ParentSpanID: parentSpanID,
		Name:         name,
		SpanKind:     spanKind,
		StartTimeNS:  time.Now().UnixNano(),
		attributes:   make(map[string]any),
		events:       make([]db.SpanEvent, 0),
	}
}

func (s *ActiveSpan) SetAttribute(key string, val any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attributes[key] = val
}

func (s *ActiveSpan) AddEvent(name string, attrs map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, db.SpanEvent{
		Name:        name,
		TimestampNS: time.Now().UnixNano(),
		Attributes:  attrs,
	})
}

func (s *ActiveSpan) End(statusCode, statusMessage string) {
	s.EndWithContext(context.Background(), statusCode, statusMessage)
}

func (s *ActiveSpan) EndWithContext(ctx context.Context, statusCode, statusMessage string) {
	s.mu.Lock()
	attrsCopy := make(map[string]any, len(s.attributes))
	for k, v := range s.attributes {
		attrsCopy[k] = v
	}
	eventsCopy := make([]db.SpanEvent, len(s.events))
	copy(eventsCopy, s.events)
	s.mu.Unlock()

	dbSpan := &db.Span{
		SpanID:        s.SpanID,
		TraceID:       s.TraceID,
		ParentSpanID:  s.ParentSpanID,
		RunID:         s.RunID,
		Name:          s.Name,
		SpanKind:      s.SpanKind,
		StatusCode:    statusCode,
		StatusMessage: statusMessage,
		StartTimeNS:   s.StartTimeNS,
		EndTimeNS:     time.Now().UnixNano(),
		Attributes:    attrsCopy,
		Events:        eventsCopy,
	}

	_ = s.tracer.db.CreateSpan(ctx, dbSpan)
}
