package csipaus

import (
	"sync"
	"time"
)

const defaultResourceEventLimit = 100

type ResourceEventType string

const (
	ResourceEventUpdated         ResourceEventType = "updated"
	ResourceEventError           ResourceEventType = "error"
	ResourceEventPollerSet       ResourceEventType = "pollerSet"
	ResourceEventPollerDestroyed ResourceEventType = "pollerDestroyed"
	ResourceEventStep            ResourceEventType = "step"
)

type ResourceEvent struct {
	Time     time.Time         `json:"time"`
	Type     ResourceEventType `json:"type"`
	Resource string            `json:"resource"`
	Message  string            `json:"message,omitempty"`
	Error    string            `json:"error,omitempty"`
}

type ResourceEventLog struct {
	mu     sync.Mutex
	limit  int
	events []ResourceEvent
}

func NewResourceEventLog(limit int) *ResourceEventLog {
	if limit <= 0 {
		limit = defaultResourceEventLimit
	}
	return &ResourceEventLog{limit: limit}
}

func (s *State) RecordResourceEvent(event ResourceEvent) {
	if s == nil {
		return
	}
	s.EnsureRuntimeState()
	s.ResourceEvents.Record(event)
}

func (s *State) RecordResourceUpdate(resource string, message string) {
	s.RecordResourceEvent(ResourceEvent{Type: ResourceEventUpdated, Resource: resource, Message: message})
}

func (s *State) RecordResourceError(resource string, err error) {
	event := ResourceEvent{Type: ResourceEventError, Resource: resource}
	if err != nil {
		event.Error = err.Error()
	}
	s.RecordResourceEvent(event)
}

func (s *State) ResourceEventSnapshot() []ResourceEvent {
	if s == nil || s.ResourceEvents == nil {
		return nil
	}
	return s.ResourceEvents.Snapshot()
}

func (l *ResourceEventLog) Record(event ResourceEvent) {
	if l == nil {
		return
	}
	if event.Time.IsZero() {
		event.Time = time.Now().UTC()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, event)
	if len(l.events) > l.limit {
		l.events = append([]ResourceEvent(nil), l.events[len(l.events)-l.limit:]...)
	}
}

func (l *ResourceEventLog) Snapshot() []ResourceEvent {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]ResourceEvent(nil), l.events...)
}
