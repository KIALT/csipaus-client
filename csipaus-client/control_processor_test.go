package csipaus

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestProcessStateControlsSchedulesRespondsAndReturnsLimits(t *testing.T) {
	statuses := []models.ResponseStatus{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/rsp" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		statuses = append(statuses, responseStatusFromBody(t, r))
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	now := time.Now().UTC()
	exportLimit := 5000.0
	limitControl := control("limit", now.Add(-time.Second).Unix(), 10, now.Add(-2*time.Second).Unix(), models.DERControlBase{
		OpModExpLimW: &models.ActivePower{Value: 1000},
	})
	limitControl.ResponseRequired = models.ResponseRequiredSpecific
	limitControl.ReplyToHref = "/rsp"

	result, err := ProcessStateControls(context.Background(), client, state, ControlProcessingOptions{
		Now: now,
		ProgramControls: []ProgramControls{{
			Program:  program("p0", 0),
			Controls: []models.DERControl{limitControl},
		}},
		FixedDefaultLimits: FixedDefaultLimits{ExportLimitWatts: &exportLimit},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantStatuses := []models.ResponseStatus{
		models.ResponseStatusEventReceived,
		models.ResponseStatusEventStarted,
	}
	if len(statuses) != len(wantStatuses) || statuses[0] != wantStatuses[0] || statuses[1] != wantStatuses[1] {
		t.Fatalf("statuses = %#v, want %#v", statuses, wantStatuses)
	}
	if len(state.LatestProgramControls) != 1 || state.LatestProgramControls[0].Controls[0].MRID != "limit" {
		t.Fatalf("LatestProgramControls = %#v", state.LatestProgramControls)
	}
	active := result.ActiveByControlType[ControlTypeOpModExpLimW]
	if active == nil || active.MRID != "limit" {
		t.Fatalf("active export schedule = %#v", active)
	}
	if result.Limits.OpModExpLimW == nil || result.Limits.OpModExpLimW.Source != LimitSourceActive || result.Limits.OpModExpLimW.Watts != 1000 {
		t.Fatalf("export limit = %#v", result.Limits.OpModExpLimW)
	}
	if result.RampedLimits.OpModExpLimW == nil || result.RampedLimits.OpModExpLimW.Watts != 1000 {
		t.Fatalf("ramped export limit = %#v", result.RampedLimits.OpModExpLimW)
	}
	if result.Limits.OpModImpLimW != nil {
		t.Fatalf("unexpected import limit = %#v", result.Limits.OpModImpLimW)
	}
}

func TestProcessStateControlsRetriesFailedEventReceivedOnNextRefresh(t *testing.T) {
	statusCounts := map[models.ResponseStatus]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status := responseStatusFromBody(t, r)
		statusCounts[status]++
		if status == models.ResponseStatusEventReceived && statusCounts[status] == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("temporary failure"))
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	now := time.Now().UTC()
	limitControl := control("limit", now.Add(-time.Second).Unix(), 10, now.Add(-2*time.Second).Unix(), models.DERControlBase{
		OpModExpLimW: &models.ActivePower{Value: 1000},
	})
	limitControl.ResponseRequired = models.ResponseRequiredSpecific
	limitControl.ReplyToHref = "/rsp"
	opts := ControlProcessingOptions{
		Now: now,
		ProgramControls: []ProgramControls{{
			Program:  program("p0", 0),
			Controls: []models.DERControl{limitControl},
		}},
	}
	first, err := ProcessStateControls(context.Background(), client, state, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.ResponseErrors) != 1 || first.ResponseErrors[0].Event.Status != models.ResponseStatusEventReceived {
		t.Fatalf("first response errors = %#v", first.ResponseErrors)
	}
	second, err := ProcessStateControls(context.Background(), client, state, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.ResponseErrors) != 0 {
		t.Fatalf("second response errors = %#v", second.ResponseErrors)
	}
	if statusCounts[models.ResponseStatusEventReceived] != 2 {
		t.Fatalf("EventReceived attempts = %d", statusCounts[models.ResponseStatusEventReceived])
	}
	if statusCounts[models.ResponseStatusEventStarted] != 1 {
		t.Fatalf("EventStarted attempts = %d", statusCounts[models.ResponseStatusEventStarted])
	}
}

func TestProcessStateControlsDoesNotBlockUntilEventEndForStartedResponse(t *testing.T) {
	statusCounts := map[models.ResponseStatus]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status := responseStatusFromBody(t, r)
		statusCounts[status]++
		if status == models.ResponseStatusEventStarted {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("temporary failure"))
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	now := time.Now().UTC()
	limitControl := control("limit", now.Add(-time.Second).Unix(), 2, now.Add(-2*time.Second).Unix(), models.DERControlBase{
		OpModExpLimW: &models.ActivePower{Value: 1000},
	})
	limitControl.ResponseRequired = models.ResponseRequiredSpecific
	limitControl.ReplyToHref = "/rsp"
	start := time.Now()
	result, err := ProcessStateControls(context.Background(), client, state, ControlProcessingOptions{
		Now: now,
		ProgramControls: []ProgramControls{{
			Program:  program("p0", 0),
			Controls: []models.DERControl{limitControl},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("ProcessStateControls blocked too long: %s", time.Since(start))
	}
	if len(result.ResponseErrors) != 1 || result.ResponseErrors[0].Event.Status != models.ResponseStatusEventStarted {
		t.Fatalf("response errors = %#v", result.ResponseErrors)
	}
	if len(state.ControlResponseOutbox.Pending()) != 1 {
		t.Fatalf("pending responses = %#v", state.ControlResponseOutbox.Pending())
	}
}

func TestProcessStateControlsCanRetryStartedResponseUntilEventEnd(t *testing.T) {
	statusCounts := map[models.ResponseStatus]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status := responseStatusFromBody(t, r)
		statusCounts[status]++
		if status == models.ResponseStatusEventStarted && statusCounts[status] < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("temporary failure"))
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	now := time.Now().UTC()
	limitControl := control("limit", now.Add(-time.Second).Unix(), 2, now.Add(-2*time.Second).Unix(), models.DERControlBase{
		OpModExpLimW: &models.ActivePower{Value: 1000},
	})
	limitControl.ResponseRequired = models.ResponseRequiredSpecific
	limitControl.ReplyToHref = "/rsp"
	result, err := ProcessStateControls(context.Background(), client, state, ControlProcessingOptions{
		Now: now,
		ProgramControls: []ProgramControls{{
			Program:  program("p0", 0),
			Controls: []models.DERControl{limitControl},
		}},
		ResponseRetryDelay:         time.Millisecond,
		ResponseRetryUntilDeadline: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.ResponseErrors) != 0 {
		t.Fatalf("response errors = %#v", result.ResponseErrors)
	}
	if statusCounts[models.ResponseStatusEventReceived] != 1 {
		t.Fatalf("EventReceived attempts = %d", statusCounts[models.ResponseStatusEventReceived])
	}
	if statusCounts[models.ResponseStatusEventStarted] != 3 {
		t.Fatalf("EventStarted attempts = %d", statusCounts[models.ResponseStatusEventStarted])
	}
	if len(state.ControlResponseOutbox.Pending()) != 0 {
		t.Fatalf("pending responses = %#v", state.ControlResponseOutbox.Pending())
	}
}

func TestProcessStateControlsRetriesFailedCompletedResponseFromOutbox(t *testing.T) {
	statusCounts := map[models.ResponseStatus]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status := responseStatusFromBody(t, r)
		statusCounts[status]++
		if status == models.ResponseStatusEventCompleted && statusCounts[status] == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("temporary failure"))
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	now := time.Now().UTC()
	limitControl := control("limit", now.Add(-time.Second).Unix(), 2, now.Add(-2*time.Second).Unix(), models.DERControlBase{
		OpModExpLimW: &models.ActivePower{Value: 1000},
	})
	limitControl.ResponseRequired = models.ResponseRequiredSpecific
	limitControl.ReplyToHref = "/rsp"
	opts := ControlProcessingOptions{
		Now: now,
		ProgramControls: []ProgramControls{{
			Program:  program("p0", 0),
			Controls: []models.DERControl{limitControl},
		}},
	}
	if _, err := ProcessStateControls(context.Background(), client, state, opts); err != nil {
		t.Fatal(err)
	}
	opts.Now = now.Add(3 * time.Second)
	second, err := ProcessStateControls(context.Background(), client, state, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.ResponseErrors) != 1 || second.ResponseErrors[0].Event.Status != models.ResponseStatusEventCompleted {
		t.Fatalf("second response errors = %#v", second.ResponseErrors)
	}
	if len(state.ControlResponseOutbox.Pending()) != 1 {
		t.Fatalf("pending after failed completed = %#v", state.ControlResponseOutbox.Pending())
	}
	third, err := ProcessStateControls(context.Background(), client, state, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(third.ResponseErrors) != 0 {
		t.Fatalf("third response errors = %#v", third.ResponseErrors)
	}
	if statusCounts[models.ResponseStatusEventCompleted] != 2 {
		t.Fatalf("completed attempts = %d", statusCounts[models.ResponseStatusEventCompleted])
	}
	if len(state.ControlResponseOutbox.Pending()) != 0 {
		t.Fatalf("pending after completed retry = %#v", state.ControlResponseOutbox.Pending())
	}
}

func TestProcessStateControlsAppliesFixedDefaultsAndRampTms(t *testing.T) {
	state := NewState()
	now := time.Now().UTC()
	exportLimit := 5000.0
	first, err := ProcessStateControls(context.Background(), nil, state, ControlProcessingOptions{
		Now:                now,
		FixedDefaultLimits: FixedDefaultLimits{ExportLimitWatts: &exportLimit},
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.Limits.OpModExpLimW == nil || first.Limits.OpModExpLimW.Source != LimitSourceFixedDefault || first.Limits.OpModExpLimW.Watts != 5000 {
		t.Fatalf("fixed default export = %#v", first.Limits.OpModExpLimW)
	}
	if first.RampedLimits.OpModExpLimW == nil || first.RampedLimits.OpModExpLimW.Watts != 5000 {
		t.Fatalf("ramped fixed default export = %#v", first.RampedLimits.OpModExpLimW)
	}

	rampTms := 1000
	active := control("limit", now.Add(4*time.Second).Unix(), 20, now.Unix(), models.DERControlBase{
		RampTms:      &rampTms,
		OpModExpLimW: &models.ActivePower{Value: 1000},
	})
	second, err := ProcessStateControls(context.Background(), nil, state, ControlProcessingOptions{
		Now: now.Add(5 * time.Second),
		ProgramControls: []ProgramControls{{
			Program:  program("p0", 0),
			Controls: []models.DERControl{active},
		}},
		FixedDefaultLimits: FixedDefaultLimits{ExportLimitWatts: &exportLimit},
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Limits.OpModExpLimW == nil || second.Limits.OpModExpLimW.Watts != 1000 {
		t.Fatalf("active export = %#v", second.Limits.OpModExpLimW)
	}
	if second.RampedLimits.OpModExpLimW == nil || second.RampedLimits.OpModExpLimW.Watts <= 1000 || second.RampedLimits.OpModExpLimW.Watts >= 5000 {
		t.Fatalf("ramped active export = %#v", second.RampedLimits.OpModExpLimW)
	}
}

func responseStatusFromBody(t *testing.T, r *http.Request) models.ResponseStatus {
	t.Helper()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	start := strings.Index(text, "<status>")
	end := strings.Index(text, "</status>")
	if start < 0 || end < 0 || end <= start {
		t.Fatalf("response body missing status: %s", text)
	}
	value, err := strconv.Atoi(text[start+len("<status>") : end])
	if err != nil {
		t.Fatal(err)
	}
	return models.ResponseStatus(value)
}
