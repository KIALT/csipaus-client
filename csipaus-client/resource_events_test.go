package csipaus

import (
	"errors"
	"testing"
	"time"
)

func TestResourceEventLogRecordsAndCapsEvents(t *testing.T) {
	log := NewResourceEventLog(2)
	log.Record(ResourceEvent{Time: time.Unix(1, 0).UTC(), Type: ResourceEventUpdated, Resource: "one"})
	log.Record(ResourceEvent{Time: time.Unix(2, 0).UTC(), Type: ResourceEventError, Resource: "two", Error: "failed"})
	log.Record(ResourceEvent{Time: time.Unix(3, 0).UTC(), Type: ResourceEventStep, Resource: "three"})
	events := log.Snapshot()
	if len(events) != 2 {
		t.Fatalf("events = %#v", events)
	}
	if events[0].Resource != "two" || events[1].Resource != "three" {
		t.Fatalf("events not capped to latest = %#v", events)
	}
	events[0].Resource = "polluted"
	again := log.Snapshot()
	if again[0].Resource != "two" {
		t.Fatalf("snapshot polluted log = %#v", again)
	}
}

func TestStateResourceEventsForPollersAndErrors(t *testing.T) {
	state := NewState()
	first := &testPoller{}
	second := &testPoller{}
	state.SetPollableResource("time", first)
	state.SetPollableResource("time", second)
	state.RecordResourceError("time", errors.New("poll failed"))
	state.Destroy()

	events := state.ResourceEventSnapshot()
	if len(events) < 4 {
		t.Fatalf("events = %#v", events)
	}
	assertEvent(t, events[0], ResourceEventPollerSet, "time")
	assertEvent(t, events[1], ResourceEventPollerDestroyed, "time")
	assertEvent(t, events[2], ResourceEventPollerSet, "time")
	assertEvent(t, events[3], ResourceEventError, "time")
	if events[3].Error != "poll failed" {
		t.Fatalf("error event = %#v", events[3])
	}
}

func TestApplicationStatusIncludesResourceEvents(t *testing.T) {
	state := NewState()
	state.RecordResourceEvent(ResourceEvent{Time: time.Unix(1000, 0).UTC(), Type: ResourceEventUpdated, Resource: "registration"})
	status := NewApplicationStatusSnapshot(time.Unix(1001, 0).UTC(), ApplicationStepResult{}, state)
	if len(status.ResourceEvents) != 1 || status.ResourceEvents[0].Resource != "registration" {
		t.Fatalf("status events = %#v", status.ResourceEvents)
	}
}

func assertEvent(t *testing.T, event ResourceEvent, eventType ResourceEventType, resource string) {
	t.Helper()
	if event.Type != eventType || event.Resource != resource {
		t.Fatalf("event = %#v, want type=%s resource=%s", event, eventType, resource)
	}
}
