package csipaus

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestConfigureTimePollerUpdatesStateAndPollsAtPollRate(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tm" {
			http.NotFound(w, r)
			return
		}
		call := calls.Add(1)
		w.Header().Set("Content-Type", sepXMLMediaType)
		_, _ = w.Write([]byte(`<Time xmlns="urn:ieee:std:2030.5:ns" href="/tm" pollRate="20"><currentTime>` + strconv.FormatInt(1000+int64(call), 10) + `</currentTime><quality>7</quality><tzOffset>36000</tzOffset></Time>`))
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{
		BaseURL:     server.URL + "/dcap",
		HTTPClient:  server.Client(),
		Identifiers: CertificateIdentifiers{LFDI: "lfdi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	poller, err := ConfigureTimePoller(client, state, "/tm", SEP2ResourcePollerOptions{
		DefaultPollRateSeconds: 1000,
		PollUnit:               time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer poller.Destroy()
	if state.PollableResources["time"] != poller {
		t.Fatalf("time poller not registered: %#v", state.PollableResources)
	}

	poller.PollNow()
	if state.Time == nil || state.Time.CurrentTime != time.Unix(1001, 0).UTC() || state.Time.PollRate != 20 {
		t.Fatalf("Time after first poll = %#v", state.Time)
	}
	waitForResourceEvents(t, state, "time", ResourceEventUpdated, 2)
	poller.Destroy()
	if state.Time == nil || state.Time.CurrentTime != time.Unix(1002, 0).UTC() {
		t.Fatalf("Time after scheduled poll = %#v", state.Time)
	}
}

func TestConfigureRegistrationPollerUsesStateLink(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/edev/1/reg" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", sepXMLMediaType)
		_, _ = w.Write([]byte(`<Registration xmlns="urn:ieee:std:2030.5:ns" href="/edev/1/reg" pollRate="60"><dateTimeRegistered>1682470000</dateTimeRegistered><pIN>12345</pIN></Registration>`))
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{
		BaseURL:     server.URL + "/dcap",
		HTTPClient:  server.Client(),
		Identifiers: CertificateIdentifiers{LFDI: "lfdi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	state.EndDevice.RegistrationLink = models.Link{Href: "/edev/1/reg"}
	poller, err := ConfigureRegistrationPoller(client, state, "", SEP2ResourcePollerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer poller.Destroy()

	poller.PollNow()
	if state.Registration == nil ||
		state.Registration.Href != "/edev/1/reg" ||
		state.Registration.PollRate != 60 ||
		state.Registration.PIN != 12345 {
		t.Fatalf("Registration = %#v", state.Registration)
	}
	waitForResourceEvents(t, state, "registration", ResourceEventUpdated, 1)
}

func TestConfigureMirrorUsagePointListPollerUpdatesStateAndReporters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mup" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", sepXMLMediaType)
		_, _ = w.Write([]byte(`<MirrorUsagePointList xmlns="urn:ieee:std:2030.5:ns" href="/mup" all="1" results="1" pollRate="45"><MirrorUsagePoint href="/mup/1"><mRID>mup-site</mRID><description>Site Measurement</description><roleFlags>03</roleFlags><serviceCategoryKind>0</serviceCategoryKind><status>1</status><deviceLFDI>lfdi</deviceLFDI><postRate>60</postRate></MirrorUsagePoint></MirrorUsagePointList>`))
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{
		BaseURL:     server.URL + "/dcap",
		HTTPClient:  server.Client(),
		Identifiers: CertificateIdentifiers{LFDI: "lfdi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	state.DeviceCapability.MirrorUsagePointLink = models.ListLink{Href: "/mup", All: 1}
	reporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	state.MirrorUsagePointReporters["site"] = reporter
	poller, err := ConfigureMirrorUsagePointListPoller(client, state, "", SEP2ResourcePollerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer poller.Destroy()

	poller.PollNow()
	if state.MirrorUsagePointList == nil ||
		state.MirrorUsagePointList.Href != "/mup" ||
		state.MirrorUsagePointList.PollRate != 45 ||
		len(state.MirrorUsagePointList.MirrorUsagePoints) != 1 {
		t.Fatalf("MirrorUsagePointList = %#v", state.MirrorUsagePointList)
	}
	if reporter.NeedsRebuild() || reporter.mup == nil || reporter.mup.Href != "/mup/1" || reporter.mup.PostRate != 60 {
		t.Fatalf("reporter = %#v needsRebuild=%v", reporter.mup, reporter.NeedsRebuild())
	}
	waitForResourceEvents(t, state, "mirrorUsagePointList", ResourceEventUpdated, 1)
}

func TestConfigureDERResourcePollersUpdateState(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch r.URL.Path {
		case "/der/1/dercap":
			_, _ = w.Write([]byte(`<DERCapability xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns" href="/der/1/dercap" pollRate="30"><modesSupported>0000008C</modesSupported><rtgMaxVA><multiplier>0</multiplier><value>5000</value></rtgMaxVA><rtgMaxVar><multiplier>0</multiplier><value>1200</value></rtgMaxVar><rtgMaxW><multiplier>0</multiplier><value>4900</value></rtgMaxW><type>83</type><csipaus:doeModesSupported>05</csipaus:doeModesSupported></DERCapability>`))
		case "/der/1/derg":
			_, _ = w.Write([]byte(`<DERSettings xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns" href="/der/1/derg" pollRate="31"><modesEnabled>0000008C</modesEnabled><setGradW>1200</setGradW><setMaxW><multiplier>0</multiplier><value>4900</value></setMaxW><updatedTime>1682475000</updatedTime><csipaus:doeModesEnabled>05</csipaus:doeModesEnabled></DERSettings>`))
		case "/der/1/ders":
			_, _ = w.Write([]byte(`<DERStatus xmlns="urn:ieee:std:2030.5:ns" href="/der/1/ders" pollRate="32"><genConnectStatus><dateTime>1682475000</dateTime><value>07</value></genConnectStatus><operationalModeStatus><dateTime>1682475000</dateTime><value>2</value></operationalModeStatus><readingTime>1682475000</readingTime></DERStatus>`))
		case "/der/1/dera":
			_, _ = w.Write([]byte(`<DERAvailability xmlns="urn:ieee:std:2030.5:ns" href="/der/1/dera" pollRate="33"><readingTime>1682475000</readingTime></DERAvailability>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{
		BaseURL:     server.URL + "/dcap",
		HTTPClient:  server.Client(),
		Identifiers: CertificateIdentifiers{LFDI: "lfdi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	state.DER = &models.DER{
		DERCapabilityLink:   models.Link{Href: "/der/1/dercap"},
		DERSettingsLink:     models.Link{Href: "/der/1/derg"},
		DERStatusLink:       models.Link{Href: "/der/1/ders"},
		DERAvailabilityLink: models.Link{Href: "/der/1/dera"},
	}
	configured, err := ConfigureDERResourcePollers(client, state, SEP2ResourcePollerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"derCapability", "derSettings", "derStatus", "derAvailability"}
	if !reflect.DeepEqual(configured, want) {
		t.Fatalf("configured = %#v", configured)
	}
	for _, name := range configured {
		pollDERResourceByName(t, state, name)
	}
	if state.DERCapability == nil ||
		state.DERCapability.PollRate != 30 ||
		state.DERCapability.RtgMaxW.Value != 4900 ||
		state.DERSettings == nil ||
		state.DERSettings.SetGradW != 1200 ||
		state.DERStatus == nil ||
		state.DERStatus.GenConnectStatus.Value != models.ConnectStatusConnected|models.ConnectStatusAvailable|models.ConnectStatusOperating ||
		state.DERAvailability == nil ||
		state.DERAvailability.PollRate != 33 {
		t.Fatalf("DER state: cap=%#v settings=%#v status=%#v availability=%#v", state.DERCapability, state.DERSettings, state.DERStatus, state.DERAvailability)
	}
	for _, name := range configured {
		waitForResourceEvents(t, state, name, ResourceEventUpdated, 1)
	}
}

func pollDERResourceByName(t *testing.T, state *State, name string) {
	t.Helper()
	switch name {
	case "derCapability":
		poller, ok := state.PollableResources[name].(*PollableResource[models.DERCapability])
		if !ok {
			t.Fatalf("poller %s = %#v", name, state.PollableResources[name])
		}
		poller.PollNow()
		t.Cleanup(poller.Destroy)
	case "derSettings":
		poller, ok := state.PollableResources[name].(*PollableResource[models.DERSettings])
		if !ok {
			t.Fatalf("poller %s = %#v", name, state.PollableResources[name])
		}
		poller.PollNow()
		t.Cleanup(poller.Destroy)
	case "derStatus":
		poller, ok := state.PollableResources[name].(*PollableResource[models.DERStatus])
		if !ok {
			t.Fatalf("poller %s = %#v", name, state.PollableResources[name])
		}
		poller.PollNow()
		t.Cleanup(poller.Destroy)
	case "derAvailability":
		poller, ok := state.PollableResources[name].(*PollableResource[models.DERAvailability])
		if !ok {
			t.Fatalf("poller %s = %#v", name, state.PollableResources[name])
		}
		poller.PollNow()
		t.Cleanup(poller.Destroy)
	default:
		t.Fatalf("unsupported DER poller %s", name)
	}
}

func TestConfigureDERResourcePollersValidateInputs(t *testing.T) {
	state := NewState()
	client, err := NewClient(ClientOptions{BaseURL: "https://example.invalid/dcap"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ConfigureDERResourcePollers(nil, state, SEP2ResourcePollerOptions{}); !errors.Is(err, ErrClientMissing) {
		t.Fatalf("missing client err = %v", err)
	}
	if _, err := ConfigureDERResourcePollers(client, nil, SEP2ResourcePollerOptions{}); !errors.Is(err, ErrStateMissing) {
		t.Fatalf("missing state err = %v", err)
	}
	if _, err := ConfigureDERResourcePollers(client, state, SEP2ResourcePollerOptions{}); !errors.Is(err, ErrDERResourceMissing) {
		t.Fatalf("missing DER err = %v", err)
	}
	if _, err := ConfigureDERCapabilityPoller(client, state, "", SEP2ResourcePollerOptions{}); !errors.Is(err, ErrPollableResourceHrefMissing) {
		t.Fatalf("missing DER capability href err = %v", err)
	}
}

func TestConfigurePollersValidateInputsAndRecordErrors(t *testing.T) {
	state := NewState()
	if _, err := ConfigureTimePoller(nil, state, "/tm", SEP2ResourcePollerOptions{}); !errors.Is(err, ErrClientMissing) {
		t.Fatalf("missing client err = %v", err)
	}
	client, err := NewClient(ClientOptions{
		BaseURL:     "https://example.invalid/dcap",
		Identifiers: CertificateIdentifiers{LFDI: "lfdi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ConfigureTimePoller(client, nil, "/tm", SEP2ResourcePollerOptions{}); !errors.Is(err, ErrStateMissing) {
		t.Fatalf("missing state err = %v", err)
	}
	if _, err := ConfigureRegistrationPoller(client, state, "", SEP2ResourcePollerOptions{}); !errors.Is(err, ErrPollableResourceHrefMissing) {
		t.Fatalf("missing href err = %v", err)
	}
	if _, err := ConfigureMirrorUsagePointListPoller(client, state, "", SEP2ResourcePollerOptions{}); !errors.Is(err, ErrPollableResourceHrefMissing) {
		t.Fatalf("missing MirrorUsagePointList href err = %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch r.URL.Path {
		case "/ders":
			_, _ = w.Write([]byte(`<DERStatus xmlns="urn:ieee:std:2030.5:ns"><genConnectStatus><dateTime>1682475000</dateTime><value>not-hex</value></genConnectStatus></DERStatus>`))
		default:
			_, _ = w.Write([]byte(`<Time xmlns="urn:ieee:std:2030.5:ns"><currentTime>not-a-time</currentTime></Time>`))
		}
	}))
	defer server.Close()
	client, err = NewClient(ClientOptions{
		BaseURL:     server.URL + "/dcap",
		HTTPClient:  server.Client(),
		Identifiers: CertificateIdentifiers{LFDI: "lfdi"},
		Retry:       RetryOptions{Disable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	poller, err := ConfigureTimePoller(client, state, "/tm", SEP2ResourcePollerOptions{
		DefaultPollRateSeconds: 1000,
		PollUnit:               time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer poller.Destroy()
	poller.PollNow()
	events := state.ResourceEventSnapshot()
	if len(events) == 0 || events[len(events)-1].Resource != "time" || events[len(events)-1].Type != ResourceEventError || !strings.Contains(events[len(events)-1].Error, "invalid syntax") {
		t.Fatalf("events = %#v", events)
	}

	derPoller, err := ConfigureDERStatusPoller(client, state, "/ders", SEP2ResourcePollerOptions{
		DefaultPollRateSeconds: 1000,
		PollUnit:               time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer derPoller.Destroy()
	derPoller.PollNow()
	events = state.ResourceEventSnapshot()
	if len(events) == 0 || events[len(events)-1].Resource != "derStatus" || events[len(events)-1].Type != ResourceEventError {
		t.Fatalf("DER events = %#v", events)
	}
}

func waitForResourceEvents(t *testing.T, state *State, resource string, eventType ResourceEventType, count int) {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		seen := 0
		for _, event := range state.ResourceEventSnapshot() {
			if event.Resource == resource && event.Type == eventType {
				seen++
			}
		}
		if seen >= count {
			return
		}
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for %d %s events for %s, events=%#v", count, eventType, resource, state.ResourceEventSnapshot())
		case <-time.After(time.Millisecond):
		}
	}
}
