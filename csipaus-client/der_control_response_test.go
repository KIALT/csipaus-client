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

func TestDERControlResponderSendsStatusesAndDeduplicates(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	bodies := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/rsp" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, string(body))
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{
		BaseURL:     server.URL + "/dcap",
		HTTPClient:  server.Client(),
		Identifiers: CertificateIdentifiers{LFDI: lfdi},
	})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	responder := state.DERControlResponder(client)
	statuses := []models.ResponseStatus{
		models.ResponseStatusEventReceived,
		models.ResponseStatusEventStarted,
		models.ResponseStatusEventCompleted,
		models.ResponseStatusEventCancelled,
		models.ResponseStatusEventSuperseded,
	}
	for _, status := range statuses {
		sent, err := responder.RespondDERControl(context.Background(), models.ResponseRequiredMessageReceived|models.ResponseRequiredSpecific, "/rsp", "control-1", status)
		if err != nil {
			t.Fatal(err)
		}
		if !sent {
			t.Fatalf("status %v was not sent", status)
		}
	}
	sent, err := responder.RespondDERControl(context.Background(), models.ResponseRequiredMessageReceived|models.ResponseRequiredSpecific, "/rsp", "control-1", models.ResponseStatusEventStarted)
	if err != nil {
		t.Fatal(err)
	}
	if sent {
		t.Fatal("duplicate response was sent")
	}
	sent, err = state.DERControlResponder(client).RespondDERControl(context.Background(), models.ResponseRequiredMessageReceived|models.ResponseRequiredSpecific, "/rsp", "control-1", models.ResponseStatusEventStarted)
	if err != nil {
		t.Fatal(err)
	}
	if sent {
		t.Fatal("duplicate response from second responder was sent")
	}
	if len(bodies) != len(statuses) {
		t.Fatalf("bodies length = %d", len(bodies))
	}
	for i, status := range statuses {
		body := bodies[i]
		if !strings.HasPrefix(body, xmlDeclaration) ||
			!strings.Contains(body, `<DERControlResponse xmlns="urn:ieee:std:2030.5:ns">`) ||
			!strings.Contains(body, `<endDeviceLFDI>`+lfdi+`</endDeviceLFDI>`) ||
			!strings.Contains(body, `<status>`+strconv.Itoa(int(status))+`</status>`) ||
			!strings.Contains(body, `<subject>control-1</subject>`) {
			t.Fatalf("body %d = %s", i, body)
		}
	}
}

func TestDERControlResponderSkipsByResponseRequiredAndReplyTo(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	responder := NewDERControlResponder(client)
	cases := []struct {
		name             string
		responseRequired models.ResponseRequired
		replyTo          string
		status           models.ResponseStatus
	}{
		{name: "none", responseRequired: 0, replyTo: "/rsp", status: models.ResponseStatusEventReceived},
		{name: "message received only skips started", responseRequired: models.ResponseRequiredMessageReceived, replyTo: "/rsp", status: models.ResponseStatusEventStarted},
		{name: "empty replyTo", responseRequired: models.ResponseRequiredSpecific, replyTo: "", status: models.ResponseStatusEventStarted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sent, err := responder.RespondDERControl(context.Background(), tc.responseRequired, tc.replyTo, "control-1", tc.status)
			if err != nil {
				t.Fatal(err)
			}
			if sent {
				t.Fatal("response was sent")
			}
		})
	}
	if requests != 0 {
		t.Fatalf("requests = %d", requests)
	}
}

func TestDERControlResponderAllowsMessageReceivedOnlyForEventReceived(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	sent, err := NewDERControlResponder(client).RespondDERControl(context.Background(), models.ResponseRequiredMessageReceived, "/rsp", "control-1", models.ResponseStatusEventReceived)
	if err != nil {
		t.Fatal(err)
	}
	if !sent || requests != 1 {
		t.Fatalf("sent=%v requests=%d", sent, requests)
	}
}

func TestDERControlResponderDoesNotDeduplicateFailedPost(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests == 1 {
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
	responder := NewDERControlResponder(client)
	sent, err := responder.RespondDERControl(context.Background(), models.ResponseRequiredSpecific, "/rsp", "control-1", models.ResponseStatusEventStarted)
	if !sent || err == nil || !strings.Contains(err.Error(), "temporary failure") {
		t.Fatalf("first sent=%v err=%v", sent, err)
	}
	sent, err = responder.RespondDERControl(context.Background(), models.ResponseRequiredSpecific, "/rsp", "control-1", models.ResponseStatusEventStarted)
	if err != nil {
		t.Fatal(err)
	}
	if !sent || requests != 2 {
		t.Fatalf("second sent=%v requests=%d", sent, requests)
	}
	sent, err = responder.RespondDERControl(context.Background(), models.ResponseRequiredSpecific, "/rsp", "control-1", models.ResponseStatusEventStarted)
	if err != nil {
		t.Fatal(err)
	}
	if sent || requests != 2 {
		t.Fatalf("third sent=%v requests=%d", sent, requests)
	}
}

func TestDERControlResponderRetriesUntilSuccessBeforeEventEnd(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests < 3 {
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
	responder := NewDERControlResponder(client)
	sent, err := responder.RespondDERControlUntil(context.Background(), models.ResponseRequiredSpecific, "/rsp", "control-1", models.ResponseStatusEventStarted, time.Now().Add(time.Second), time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if !sent || requests != 3 {
		t.Fatalf("sent=%v requests=%d", sent, requests)
	}
	sent, err = responder.RespondDERControlUntil(context.Background(), models.ResponseRequiredSpecific, "/rsp", "control-1", models.ResponseStatusEventStarted, time.Now().Add(time.Second), time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if sent || requests != 3 {
		t.Fatalf("duplicate sent=%v requests=%d", sent, requests)
	}
}

func TestDERControlResponderRetriesUntilDeadlineThenDoesNotDeduplicate(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("temporary failure"))
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	responder := NewDERControlResponder(client)
	sent, err := responder.RespondDERControlUntil(context.Background(), models.ResponseRequiredSpecific, "/rsp", "control-1", models.ResponseStatusEventStarted, time.Now().Add(10*time.Millisecond), time.Second)
	if !sent || err == nil || !strings.Contains(err.Error(), "temporary failure") {
		t.Fatalf("sent=%v err=%v", sent, err)
	}
	if requests != 1 {
		t.Fatalf("requests = %d", requests)
	}
	sent, err = responder.RespondDERControl(context.Background(), models.ResponseRequiredSpecific, "/rsp", "control-1", models.ResponseStatusEventStarted)
	if !sent || err == nil {
		t.Fatalf("failed retry should not dedupe: sent=%v err=%v", sent, err)
	}
	if requests != 2 {
		t.Fatalf("requests after retry = %d", requests)
	}
}

func TestDERControlResponderSkipsBoundedResponseAfterEventEnd(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	sent, err := NewDERControlResponder(client).RespondDERControlUntil(context.Background(), models.ResponseRequiredSpecific, "/rsp", "control-1", models.ResponseStatusEventStarted, time.Now().Add(-time.Millisecond), time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if sent || requests != 0 {
		t.Fatalf("sent=%v requests=%d", sent, requests)
	}
}

func TestDERControlResponderRetryCanBeCancelled(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	sent, err := NewDERControlResponder(client).RespondDERControlUntil(ctx, models.ResponseRequiredSpecific, "/rsp", "control-1", models.ResponseStatusEventStarted, time.Now().Add(time.Second), time.Millisecond)
	if !sent || err == nil || err != context.Canceled {
		t.Fatalf("sent=%v err=%v", sent, err)
	}
	if requests != 0 {
		t.Fatalf("requests = %d", requests)
	}
}

func TestDERControlResponseHistoryIsCapped(t *testing.T) {
	history := NewDERControlResponseHistory()
	first := derControlResponseHistoryKey{mrid: "control-0", status: models.ResponseStatusEventReceived}
	history.add(first)
	for i := 1; i <= derControlResponseHistoryLimit; i++ {
		history.add(derControlResponseHistoryKey{mrid: "control-" + strconv.Itoa(i), status: models.ResponseStatusEventReceived})
	}
	if len(history.order) != derControlResponseHistoryLimit || len(history.sent) != derControlResponseHistoryLimit {
		t.Fatalf("history sizes order=%d sent=%d", len(history.order), len(history.sent))
	}
	if history.has(first) {
		t.Fatal("oldest history key was not evicted")
	}
	if !history.has(derControlResponseHistoryKey{mrid: "control-1000", status: models.ResponseStatusEventReceived}) {
		t.Fatal("newest history key missing")
	}
}
