package csipaus

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestPutDERResources(t *testing.T) {
	now := time.Unix(1682475000, 0).UTC()
	calls := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Fatalf("method = %s", r.Method)
		}
		if r.Header.Get("Accept") != sepXMLMediaType {
			t.Fatalf("Accept = %s", r.Header.Get("Accept"))
		}
		if r.Header.Get("Content-Type") != sepXMLMediaType {
			t.Fatalf("Content-Type = %s", r.Header.Get("Content-Type"))
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		calls[r.URL.Path] = string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	der := models.DER{
		DERCapabilityLink:   models.Link{Href: "/der/1/dercap"},
		DERSettingsLink:     models.Link{Href: "/der/1/derg"},
		DERStatusLink:       models.Link{Href: "/der/1/ders"},
		DERAvailabilityLink: models.Link{Href: "/der/1/dera"},
	}
	if err := PutDERCapability(context.Background(), client, der, models.DERCapability{
		ModesSupported:    models.DERControlTypeOpModConnect,
		DOEModesSupported: models.DOEControlTypeOpModExpLimW,
		Type:              models.DERType(83),
		RtgMaxVA:          models.ActivePower{Value: 5000},
		RtgMaxW:           models.ActivePower{Value: 4900},
		RtgMaxVar:         models.ActivePower{Value: 1200},
	}); err != nil {
		t.Fatal(err)
	}
	if err := PutDERSettings(context.Background(), client, der, models.DERSettings{
		UpdatedTime:     now,
		ModesEnabled:    models.DERControlTypeOpModConnect,
		DOEModesEnabled: models.DOEControlTypeOpModExpLimW,
		SetMaxW:         models.ActivePower{Value: 4900},
	}); err != nil {
		t.Fatal(err)
	}
	if err := PutDERStatus(context.Background(), client, der, models.DERStatus{
		ReadingTime: now,
		OperationalModeStatus: models.OperationalModeStatus{
			DateTime: now,
			Value:    models.OperationalModeStatusOperationalMode,
		},
		GenConnectStatus: models.ConnectStatus{
			DateTime: now,
			Value:    models.ConnectStatusConnected,
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := PutDERAvailability(context.Background(), client, der, models.DERAvailability{ReadingTime: now}); err != nil {
		t.Fatal(err)
	}

	wantPaths := []string{"/der/1/dercap", "/der/1/derg", "/der/1/ders", "/der/1/dera"}
	gotPaths := make([]string, 0, len(calls))
	for _, path := range wantPaths {
		body, ok := calls[path]
		if !ok {
			t.Fatalf("missing PUT path %s; calls=%#v", path, calls)
		}
		gotPaths = append(gotPaths, path)
		if !strings.HasPrefix(body, xmlDeclaration) {
			t.Fatalf("%s body missing declaration: %s", path, body)
		}
	}
	if !reflect.DeepEqual(gotPaths, wantPaths) {
		t.Fatalf("paths = %#v", gotPaths)
	}
	if !strings.Contains(calls["/der/1/dercap"], `<DERCapability xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns">`) ||
		!strings.Contains(calls["/der/1/dercap"], `<csipaus:doeModesSupported>01</csipaus:doeModesSupported>`) {
		t.Fatalf("DERCapability body = %s", calls["/der/1/dercap"])
	}
	if !strings.Contains(calls["/der/1/derg"], `<DERSettings xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns">`) ||
		!strings.Contains(calls["/der/1/derg"], `<csipaus:doeModesEnabled>01</csipaus:doeModesEnabled>`) {
		t.Fatalf("DERSettings body = %s", calls["/der/1/derg"])
	}
	if !strings.Contains(calls["/der/1/ders"], `<DERStatus xmlns="urn:ieee:std:2030.5:ns">`) ||
		!strings.Contains(calls["/der/1/ders"], `<value>01</value>`) {
		t.Fatalf("DERStatus body = %s", calls["/der/1/ders"])
	}
	if !strings.Contains(calls["/der/1/dera"], `<DERAvailability xmlns="urn:ieee:std:2030.5:ns">`) {
		t.Fatalf("DERAvailability body = %s", calls["/der/1/dera"])
	}
}

func TestPutDERResourceMissingLink(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	err = PutDERCapability(context.Background(), client, models.DER{}, models.DERCapability{})
	if !errors.Is(err, ErrDERLinkMissing) {
		t.Fatalf("err = %v", err)
	}
	if requests != 0 {
		t.Fatalf("requests = %d", requests)
	}
}

func TestPutDERResourcePropagatesHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("bad der resource"))
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	err = PutDERAvailability(context.Background(), client, models.DER{DERAvailabilityLink: models.Link{Href: "/der/1/dera"}}, models.DERAvailability{ReadingTime: time.Unix(1, 0)})
	if err == nil || !strings.Contains(err.Error(), "status 400: bad der resource") {
		t.Fatalf("err = %v", err)
	}
}

func TestReportStateDERResourcesUsesStateAndOptions(t *testing.T) {
	now := time.Unix(1682475000, 0).UTC()
	calls := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Fatalf("method = %s", r.Method)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		calls[r.URL.Path] = string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	der := models.DER{
		DERCapabilityLink:   models.Link{Href: "/der/1/dercap"},
		DERSettingsLink:     models.Link{Href: "/der/1/derg"},
		DERStatusLink:       models.Link{Href: "/der/1/ders"},
		DERAvailabilityLink: models.Link{Href: "/der/1/dera"},
	}
	capability := models.DERCapability{
		ModesSupported:    models.DERControlTypeOpModConnect,
		DOEModesSupported: models.DOEControlTypeOpModExpLimW,
		Type:              models.DERType(83),
		RtgMaxVA:          models.ActivePower{Value: 5000},
		RtgMaxW:           models.ActivePower{Value: 4900},
		RtgMaxVar:         models.ActivePower{Value: 1200},
	}
	settings := models.DERSettings{
		UpdatedTime:     now,
		ModesEnabled:    models.DERControlTypeOpModConnect,
		DOEModesEnabled: models.DOEControlTypeOpModExpLimW,
		SetMaxW:         models.ActivePower{Value: 4900},
	}
	status := models.DERStatus{
		ReadingTime: now,
		OperationalModeStatus: models.OperationalModeStatus{
			DateTime: now,
			Value:    models.OperationalModeStatusOperationalMode,
		},
		GenConnectStatus: models.ConnectStatus{
			DateTime: now,
			Value:    models.ConnectStatusConnected,
		},
	}
	availability := models.DERAvailability{ReadingTime: now}
	result, err := ReportStateDERResources(context.Background(), client, state, DERResourceReportOptions{
		DER:          &der,
		Capability:   &capability,
		Settings:     &settings,
		Status:       &status,
		Availability: &availability,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantReported := []DERResourceType{DERResourceCapability, DERResourceSettings, DERResourceStatus, DERResourceAvailability}
	if !reflect.DeepEqual(result.Reported, wantReported) {
		t.Fatalf("reported = %#v, want %#v", result.Reported, wantReported)
	}
	for _, path := range []string{"/der/1/dercap", "/der/1/derg", "/der/1/ders", "/der/1/dera"} {
		if calls[path] == "" {
			t.Fatalf("missing call %s; calls=%#v", path, calls)
		}
	}
	if state.DER == nil || state.DERCapability == nil || state.DERSettings == nil || state.DERStatus == nil || state.DERAvailability == nil {
		t.Fatalf("state DER resources not populated: %#v", state)
	}
}

func TestReportStateDERResourcesMissingDER(t *testing.T) {
	client, err := NewClient(ClientOptions{BaseURL: "http://example.invalid/dcap"})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	capability := models.DERCapability{RtgMaxVA: models.ActivePower{Value: 1}, RtgMaxW: models.ActivePower{Value: 1}, RtgMaxVar: models.ActivePower{Value: 1}}
	result, err := ReportStateDERResources(context.Background(), client, state, DERResourceReportOptions{Capability: &capability})
	if !errors.Is(err, ErrDERResourceMissing) {
		t.Fatalf("err = %v", err)
	}
	if len(result.Errors) != 1 {
		t.Fatalf("errors = %#v", result.Errors)
	}
}

func TestReportStateDERResourcesCollectsPartialErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/der/1/ders" {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("status failed"))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	state.DER = &models.DER{
		DERAvailabilityLink: models.Link{Href: "/der/1/dera"},
		DERStatusLink:       models.Link{Href: "/der/1/ders"},
	}
	now := time.Unix(1, 0).UTC()
	state.DERStatus = &models.DERStatus{
		ReadingTime: now,
		OperationalModeStatus: models.OperationalModeStatus{
			DateTime: now,
			Value:    models.OperationalModeStatusOperationalMode,
		},
		GenConnectStatus: models.ConnectStatus{
			DateTime: now,
			Value:    models.ConnectStatusConnected,
		},
	}
	state.DERAvailability = &models.DERAvailability{ReadingTime: now}
	result, err := ReportStateDERResources(context.Background(), client, state, DERResourceReportOptions{})
	if err == nil || !strings.Contains(err.Error(), "status failed") {
		t.Fatalf("err = %v", err)
	}
	if !reflect.DeepEqual(result.Reported, []DERResourceType{DERResourceAvailability}) {
		t.Fatalf("reported = %#v", result.Reported)
	}
	if len(result.Errors) != 1 || result.Errors[0].Resource != DERResourceStatus {
		t.Fatalf("errors = %#v", result.Errors)
	}
}
