package csipaus

import (
	"context"
	"errors"
	"io"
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

func TestRunCSIPAUSApplicationStepCoordinatesProtocolWork(t *testing.T) {
	var responseStatuses []models.ResponseStatus
	derStatusCalls := 0
	derAvailabilityCalls := 0
	mupCreateCalls := 0
	meterReadingCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/rsp":
			responseStatuses = append(responseStatuses, responseStatusFromBody(t, r))
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPut && r.URL.Path == "/der/1/ders":
			derStatusCalls++
			body := readRequestBody(t, r)
			if !strings.Contains(body, `<DERStatus xmlns="urn:ieee:std:2030.5:ns">`) {
				t.Fatalf("DERStatus body = %s", body)
			}
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && r.URL.Path == "/der/1/dera":
			derAvailabilityCalls++
			body := readRequestBody(t, r)
			if !strings.Contains(body, `<DERAvailability xmlns="urn:ieee:std:2030.5:ns">`) {
				t.Fatalf("DERAvailability body = %s", body)
			}
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/mup":
			mupCreateCalls++
			body := readRequestBody(t, r)
			if !strings.Contains(body, `<description>Site Measurement</description>`) {
				t.Fatalf("MUP body = %s", body)
			}
			w.Header().Set("Location", "/mup/1")
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodGet && r.URL.Path == "/mup/1":
			_, _ = w.Write([]byte(`<MirrorUsagePoint xmlns="urn:ieee:std:2030.5:ns" href="/mup/1"><mRID>mup-site</mRID><description>Site</description><roleFlags>03</roleFlags><serviceCategoryKind>0</serviceCategoryKind><status>1</status><deviceLFDI>lfdi</deviceLFDI><postRate>60</postRate></MirrorUsagePoint>`))
		case r.Method == http.MethodPost && r.URL.Path == "/mup/1":
			meterReadingCalls++
			body := readRequestBody(t, r)
			if !strings.Contains(body, `<MirrorMeterReading xmlns="urn:ieee:std:2030.5:ns">`) {
				t.Fatalf("MirrorMeterReading body = %s", body)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client(), Identifiers: CertificateIdentifiers{LFDI: "lfdi"}})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	state.DER = &models.DER{
		DERStatusLink:       models.Link{Href: "/der/1/ders"},
		DERAvailabilityLink: models.Link{Href: "/der/1/dera"},
	}
	now := time.Now().UTC()
	reporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	state.MirrorUsagePointReporters["site"] = reporter
	limitControl := control("limit", now.Add(-time.Second).Unix(), 10, now.Add(-2*time.Second).Unix(), models.DERControlBase{
		OpModExpLimW: &models.ActivePower{Value: 1000},
	})
	limitControl.ResponseRequired = models.ResponseRequiredSpecific
	limitControl.ReplyToHref = "/rsp"

	result, err := RunCSIPAUSApplicationStep(context.Background(), client, state, ApplicationStepOptions{
		Now: now,
		ControlOptions: ControlProcessingOptions{ProgramControls: []ProgramControls{{
			Program:  program("p0", 0),
			Controls: []models.DERControl{limitControl},
		}}},
		InverterControlOptions: &InverterControlOptions{
			SiteWatts:         -7000,
			SolarWatts:        8000,
			NameplateMaxW:     10000,
			MaxInvertersCount: 2,
		},
		ReportDERResources:       true,
		FlushMirrorTelemetry:     true,
		Samples:                  ApplicationSamples{DER: &DERSample{}},
		TelemetrySamples:         map[string][]TelemetrySample{"site": []TelemetrySample{{Time: now.Add(-2 * time.Minute), Values: map[string]float64{"realPower": 123}}}},
		MirrorUsagePointListHref: "/mup",
	})
	if err != nil {
		t.Fatal(err)
	}
	wantStatuses := []models.ResponseStatus{models.ResponseStatusEventReceived, models.ResponseStatusEventStarted}
	if !reflect.DeepEqual(responseStatuses, wantStatuses) {
		t.Fatalf("response statuses = %#v, want %#v", responseStatuses, wantStatuses)
	}
	if result.Control == nil || result.Control.Limits.OpModExpLimW == nil || result.Control.Limits.OpModExpLimW.Watts != 1000 {
		t.Fatalf("control result = %#v", result.Control)
	}
	if result.Control.ActiveLimitSnapshot.OpModExpLimW == nil ||
		result.Control.ActiveLimitSnapshot.OpModExpLimW.Source != LimitSourceActive ||
		result.Control.ActiveLimitSnapshot.OpModExpLimW.Value != 1000 {
		t.Fatalf("active limit snapshot = %#v", result.Control.ActiveLimitSnapshot)
	}
	if result.TelemetrySamplesAdded["site"] != 1 {
		t.Fatalf("TelemetrySamplesAdded = %#v", result.TelemetrySamplesAdded)
	}
	if result.SamplesApplied.DERStatus == nil || state.DERStatus == nil {
		t.Fatal("DER sample did not populate DERStatus")
	}
	if result.InverterConfiguration == nil ||
		result.InverterConfiguration.Type != InverterConfigurationLimit ||
		result.InverterConfiguration.TargetSolarWatts != 2000 ||
		result.InverterConfiguration.TargetSolarPowerRatio != 0.2 {
		t.Fatalf("inverter configuration = %#v", result.InverterConfiguration)
	}
	if !reflect.DeepEqual(result.DERResources.Reported, []DERResourceType{DERResourceStatus, DERResourceAvailability}) || derStatusCalls != 1 || derAvailabilityCalls != 1 {
		t.Fatalf("DER result = %#v statusCalls=%d availabilityCalls=%d", result.DERResources, derStatusCalls, derAvailabilityCalls)
	}
	site := result.MirrorTelemetry.Reporters["site"]
	if !site.Created || site.Posted != 1 || mupCreateCalls != 1 || meterReadingCalls != 1 {
		t.Fatalf("mirror result = %#v create=%d readings=%d", site, mupCreateCalls, meterReadingCalls)
	}
	if state.MirrorUsagePointReporters["site"].NeedsRebuild() {
		t.Fatal("site reporter still needs rebuild")
	}
}

func TestRunCSIPAUSApplicationStepAutoRefreshesDiscoveryByPollRate(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch r.URL.Path {
		case "/dcap":
			requests++
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns" pollRate="30"><EndDeviceListLink href="/edev" all="1"/></DeviceCapability>`))
		case "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><enabled>1</enabled><FunctionSetAssignmentsListLink href="/edev/1/fsa"/></EndDevice></EndDeviceList>`))
		case "/edev/1/fsa":
			_, _ = w.Write([]byte(`<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client(), Identifiers: CertificateIdentifiers{LFDI: lfdi}})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	now := time.Unix(1000, 0).UTC()
	first, err := RunCSIPAUSApplicationStep(context.Background(), client, state, ApplicationStepOptions{
		Now:                  now,
		AutoRefreshDiscovery: true,
		DeviceCapabilityHref: "/dcap",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !first.DiscoveryRefreshed || requests != 1 || !first.NextDiscoveryAt.Equal(now.Add(30*time.Second)) {
		t.Fatalf("first refreshed=%v requests=%d next=%s", first.DiscoveryRefreshed, requests, first.NextDiscoveryAt)
	}
	second, err := RunCSIPAUSApplicationStep(context.Background(), client, state, ApplicationStepOptions{
		Now:                  now.Add(29 * time.Second),
		AutoRefreshDiscovery: true,
		DeviceCapabilityHref: "/dcap",
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.DiscoveryRefreshed || requests != 1 {
		t.Fatalf("second refreshed=%v requests=%d", second.DiscoveryRefreshed, requests)
	}
	third, err := RunCSIPAUSApplicationStep(context.Background(), client, state, ApplicationStepOptions{
		Now:                  now.Add(30 * time.Second),
		AutoRefreshDiscovery: true,
		DeviceCapabilityHref: "/dcap",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !third.DiscoveryRefreshed || requests != 2 {
		t.Fatalf("third refreshed=%v requests=%d", third.DiscoveryRefreshed, requests)
	}
	events := state.ResourceEventSnapshot()
	if len(events) == 0 || events[len(events)-1].Resource != "discovery" || events[len(events)-1].Type != ResourceEventUpdated {
		t.Fatalf("discovery events = %#v", events)
	}
}

func TestRunCSIPAUSApplicationStepDoesNotStartResourcePollersDuringMirrorFlush(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	var mupListGETs atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/dcap":
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns" pollRate="30"><EndDeviceListLink href="/edev" all="1"/><MirrorUsagePointListLink href="/mup" all="1"/></DeviceCapability>`))
		case r.Method == http.MethodGet && r.URL.Path == "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><enabled>1</enabled><FunctionSetAssignmentsListLink href="/edev/1/fsa"/></EndDevice></EndDeviceList>`))
		case r.Method == http.MethodGet && r.URL.Path == "/edev/1/fsa":
			_, _ = w.Write([]byte(`<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`))
		case r.Method == http.MethodGet && r.URL.Path == "/mup":
			mupListGETs.Add(1)
			_, _ = w.Write([]byte(`<MirrorUsagePointList xmlns="urn:ieee:std:2030.5:ns" href="/mup" all="0" results="0" pollRate="45"/>`))
		case r.Method == http.MethodPost && r.URL.Path == "/mup":
			w.Header().Set("Location", "/mup/created")
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodGet && r.URL.Path == "/mup/created":
			_, _ = w.Write([]byte(`<MirrorUsagePoint xmlns="urn:ieee:std:2030.5:ns" href="/mup/created"><mRID>mup-site</mRID><description>Site Measurement</description><roleFlags>03</roleFlags><serviceCategoryKind>0</serviceCategoryKind><status>1</status><deviceLFDI>` + lfdi + `</deviceLFDI><postRate>60</postRate></MirrorUsagePoint>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client(), Identifiers: CertificateIdentifiers{LFDI: lfdi}})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	state.MirrorUsagePointReporters["site"] = NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", lfdi, []MirrorReadingDefinition{realPowerReadingDefinition()}))
	result, err := RunCSIPAUSApplicationStep(context.Background(), client, state, ApplicationStepOptions{
		Now:                      time.Unix(1000, 0).UTC(),
		RefreshDiscovery:         true,
		ConfigureResourcePollers: true,
		FlushMirrorTelemetry:     true,
		DeviceCapabilityHref:     "/dcap",
	})
	if err != nil {
		t.Fatal(err)
	}
	poller, ok := state.PollableResources["mirrorUsagePointList"].(*PollableResource[models.MirrorUsagePointList])
	if !ok {
		t.Fatalf("MirrorUsagePointList poller = %#v", state.PollableResources["mirrorUsagePointList"])
	}
	defer poller.Destroy()
	if !reflect.DeepEqual(result.ResourcePollersConfigured, []string{"mirrorUsagePointList"}) {
		t.Fatalf("ResourcePollersConfigured = %#v", result.ResourcePollersConfigured)
	}
	if site := result.MirrorTelemetry.Reporters["site"]; !site.Created {
		t.Fatalf("mirror result = %#v", site)
	}
	time.Sleep(50 * time.Millisecond)
	if got := mupListGETs.Load(); got != 0 {
		t.Fatalf("MirrorUsagePointList poller was started during application step: GET /mup calls = %d", got)
	}
}

func TestRunCSIPAUSApplicationStepConfiguresResourcePollersAfterDiscovery(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	timeRequests := 0
	registrationRequests := 0
	mupRequests := 0
	derStatusRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch r.URL.Path {
		case "/dcap":
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns" pollRate="30"><TimeLink href="/tm"/><EndDeviceListLink href="/edev" all="1"/><MirrorUsagePointListLink href="/mup" all="1"/></DeviceCapability>`))
		case "/tm":
			timeRequests++
			_, _ = w.Write([]byte(`<Time xmlns="urn:ieee:std:2030.5:ns" href="/tm" pollRate="120"><currentTime>` + strconv.Itoa(1682475000+timeRequests) + `</currentTime><quality>7</quality><tzOffset>36000</tzOffset></Time>`))
		case "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><enabled>1</enabled><RegistrationLink href="/edev/1/reg"/><DERListLink href="/edev/1/der" all="1"/><FunctionSetAssignmentsListLink href="/edev/1/fsa"/></EndDevice></EndDeviceList>`))
		case "/edev/1/reg":
			registrationRequests++
			_, _ = w.Write([]byte(`<Registration xmlns="urn:ieee:std:2030.5:ns" href="/edev/1/reg" pollRate="60"><dateTimeRegistered>` + strconv.Itoa(1682470000+registrationRequests) + `</dateTimeRegistered><pIN>` + strconv.Itoa(12340+registrationRequests) + `</pIN></Registration>`))
		case "/mup":
			mupRequests++
			_, _ = w.Write([]byte(`<MirrorUsagePointList xmlns="urn:ieee:std:2030.5:ns" href="/mup" all="1" results="1" pollRate="45"><MirrorUsagePoint href="/mup/site"><mRID>mup-site</mRID><description>Site Measurement</description><roleFlags>03</roleFlags><serviceCategoryKind>0</serviceCategoryKind><status>1</status><deviceLFDI>` + lfdi + `</deviceLFDI><postRate>60</postRate></MirrorUsagePoint></MirrorUsagePointList>`))
		case "/edev/1/der":
			_, _ = w.Write([]byte(`<DERList xmlns="urn:ieee:std:2030.5:ns" href="/edev/1/der" all="1" results="1"><DER href="/der/1"><DERAvailabilityLink href="/der/1/dera"/><DERCapabilityLink href="/der/1/dercap"/><DERSettingsLink href="/der/1/derg"/><DERStatusLink href="/der/1/ders"/></DER></DERList>`))
		case "/der/1/dercap":
			_, _ = w.Write([]byte(`<DERCapability xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns" href="/der/1/dercap" pollRate="30"><modesSupported>0000008C</modesSupported><rtgMaxVA><multiplier>0</multiplier><value>5000</value></rtgMaxVA><rtgMaxVar><multiplier>0</multiplier><value>1200</value></rtgMaxVar><rtgMaxW><multiplier>0</multiplier><value>4900</value></rtgMaxW><type>83</type><csipaus:doeModesSupported>05</csipaus:doeModesSupported></DERCapability>`))
		case "/der/1/derg":
			_, _ = w.Write([]byte(`<DERSettings xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns" href="/der/1/derg" pollRate="31"><modesEnabled>0000008C</modesEnabled><setGradW>1200</setGradW><setMaxW><multiplier>0</multiplier><value>4900</value></setMaxW><updatedTime>1682475000</updatedTime><csipaus:doeModesEnabled>05</csipaus:doeModesEnabled></DERSettings>`))
		case "/der/1/ders":
			derStatusRequests++
			_, _ = w.Write([]byte(`<DERStatus xmlns="urn:ieee:std:2030.5:ns" href="/der/1/ders" pollRate="32"><genConnectStatus><dateTime>1682475000</dateTime><value>07</value></genConnectStatus><operationalModeStatus><dateTime>1682475000</dateTime><value>2</value></operationalModeStatus><readingTime>` + strconv.Itoa(1682475000+derStatusRequests) + `</readingTime></DERStatus>`))
		case "/der/1/dera":
			_, _ = w.Write([]byte(`<DERAvailability xmlns="urn:ieee:std:2030.5:ns" href="/der/1/dera" pollRate="33"><readingTime>1682475000</readingTime></DERAvailability>`))
		case "/edev/1/fsa":
			_, _ = w.Write([]byte(`<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{BaseURL: server.URL + "/dcap", HTTPClient: server.Client(), Identifiers: CertificateIdentifiers{LFDI: lfdi}})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	state.MirrorUsagePointReporters["site"] = NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", lfdi, []MirrorReadingDefinition{realPowerReadingDefinition()}))
	pollerOptions := SEP2ResourcePollerOptions{Start: false, PollUnit: time.Hour}
	result, err := RunCSIPAUSApplicationStep(context.Background(), client, state, ApplicationStepOptions{
		Now:                      time.Unix(1000, 0).UTC(),
		RefreshDiscovery:         true,
		ConfigureResourcePollers: true,
		ResourcePollerOptions:    &pollerOptions,
		DeviceCapabilityHref:     "/dcap",
	})
	if err != nil {
		t.Fatal(err)
	}
	wantConfigured := []string{"time", "registration", "mirrorUsagePointList", "derCapability", "derSettings", "derStatus", "derAvailability"}
	if !reflect.DeepEqual(result.ResourcePollersConfigured, wantConfigured) {
		t.Fatalf("ResourcePollersConfigured = %#v", result.ResourcePollersConfigured)
	}
	timePoller, ok := state.PollableResources["time"].(*PollableResource[models.Time])
	if !ok {
		t.Fatalf("time poller = %#v", state.PollableResources["time"])
	}
	registrationPoller, ok := state.PollableResources["registration"].(*PollableResource[models.Registration])
	if !ok {
		t.Fatalf("registration poller = %#v", state.PollableResources["registration"])
	}
	mupPoller, ok := state.PollableResources["mirrorUsagePointList"].(*PollableResource[models.MirrorUsagePointList])
	if !ok {
		t.Fatalf("MirrorUsagePointList poller = %#v", state.PollableResources["mirrorUsagePointList"])
	}
	derStatusPoller, ok := state.PollableResources["derStatus"].(*PollableResource[models.DERStatus])
	if !ok {
		t.Fatalf("DER status poller = %#v", state.PollableResources["derStatus"])
	}
	derCapabilityPoller, ok := state.PollableResources["derCapability"].(*PollableResource[models.DERCapability])
	if !ok {
		t.Fatalf("DER capability poller = %#v", state.PollableResources["derCapability"])
	}
	defer timePoller.Destroy()
	defer registrationPoller.Destroy()
	defer mupPoller.Destroy()
	defer derStatusPoller.Destroy()
	defer derCapabilityPoller.Destroy()

	timePoller.PollNow()
	registrationPoller.PollNow()
	mupPoller.PollNow()
	derCapabilityPoller.PollNow()
	derStatusPoller.PollNow()
	if state.Time == nil || state.Time.CurrentTime != time.Unix(1682475002, 0).UTC() || state.Time.PollRate != 120 {
		t.Fatalf("Time after poller = %#v", state.Time)
	}
	if state.Registration == nil || state.Registration.PIN != 12342 || state.Registration.DateTimeRegistered != time.Unix(1682470002, 0).UTC() {
		t.Fatalf("Registration after poller = %#v", state.Registration)
	}
	if state.MirrorUsagePointList == nil ||
		state.MirrorUsagePointList.PollRate != 45 ||
		state.MirrorUsagePointReporters["site"].NeedsRebuild() ||
		state.MirrorUsagePointReporters["site"].mup == nil ||
		state.MirrorUsagePointReporters["site"].mup.Href != "/mup/site" ||
		mupRequests != 1 {
		t.Fatalf("MirrorUsagePointList after poller = %#v reporter=%#v requests=%d", state.MirrorUsagePointList, state.MirrorUsagePointReporters["site"], mupRequests)
	}
	if state.DERCapability == nil || state.DERCapability.RtgMaxW.Value != 4900 {
		t.Fatalf("DERCapability after poller = %#v", state.DERCapability)
	}
	if state.DERStatus == nil || state.DERStatus.ReadingTime != time.Unix(1682475001, 0).UTC() {
		t.Fatalf("DERStatus after poller = %#v", state.DERStatus)
	}
	events := state.ResourceEventSnapshot()
	if !hasResourceEvent(events, ResourceEventPollerSet, "time") ||
		!hasResourceEvent(events, ResourceEventPollerSet, "registration") ||
		!hasResourceEvent(events, ResourceEventPollerSet, "mirrorUsagePointList") ||
		!hasResourceEvent(events, ResourceEventPollerSet, "derCapability") ||
		!hasResourceEvent(events, ResourceEventPollerSet, "derStatus") ||
		!hasResourceEvent(events, ResourceEventUpdated, "time") ||
		!hasResourceEvent(events, ResourceEventUpdated, "registration") ||
		!hasResourceEvent(events, ResourceEventUpdated, "mirrorUsagePointList") ||
		!hasResourceEvent(events, ResourceEventUpdated, "derCapability") ||
		!hasResourceEvent(events, ResourceEventUpdated, "derStatus") {
		t.Fatalf("events = %#v", events)
	}
}

func TestRunCSIPAUSApplicationStepRecordsDiscoveryErrorEvent(t *testing.T) {
	state := NewState()
	_, err := RunCSIPAUSApplicationStep(context.Background(), nil, state, ApplicationStepOptions{
		Now:                  time.Unix(1000, 0).UTC(),
		AutoRefreshDiscovery: true,
	})
	if !errors.Is(err, ErrClientMissing) {
		t.Fatalf("err = %v", err)
	}
	events := state.ResourceEventSnapshot()
	if len(events) != 1 || events[0].Resource != "discovery" || events[0].Type != ResourceEventError || events[0].Error != ErrClientMissing.Error() {
		t.Fatalf("events = %#v", events)
	}
}

func TestRunCSIPAUSApplicationStepKeepsOldControlsWhenDiscoveryFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("utility offline"))
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{
		BaseURL:    server.URL + "/dcap",
		HTTPClient: server.Client(),
		Retry:      RetryOptions{Disable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	now := time.Unix(1000, 0).UTC()
	state.ApplicationSchedule.NextDiscoveryAt = now.Add(-time.Second)
	state.Programs = []models.DERProgram{program("program-1", 0)}
	state.ControlLists = map[string]models.DERControlList{
		"program-1": {
			DERControls: []models.DERControl{control("old-limit", now.Add(-time.Second).Unix(), 60, now.Add(-2*time.Second).Unix(), models.DERControlBase{
				OpModExpLimW: &models.ActivePower{Value: 1200},
			})},
		},
	}

	result, err := RunCSIPAUSApplicationStep(context.Background(), client, state, ApplicationStepOptions{
		Now:                  now,
		AutoRefreshDiscovery: true,
		DeviceCapabilityHref: "/dcap",
		InverterControlOptions: &InverterControlOptions{
			SiteWatts:         -4000,
			SolarWatts:        5000,
			NameplateMaxW:     10000,
			MaxInvertersCount: 1,
		},
	})
	if err == nil || !strings.Contains(err.Error(), "utility offline") {
		t.Fatalf("err = %v", err)
	}
	if result.DiscoveryRefreshed {
		t.Fatal("discovery should not be marked refreshed")
	}
	if result.Control == nil ||
		result.Control.ActiveLimitSnapshot.OpModExpLimW == nil ||
		result.Control.ActiveLimitSnapshot.OpModExpLimW.Value != 1200 ||
		result.Control.ActiveLimitSnapshot.OpModExpLimW.Source != LimitSourceActive {
		t.Fatalf("control result = %#v", result.Control)
	}
	if result.InverterConfiguration == nil ||
		result.InverterConfiguration.TargetSolarWatts != 2200 ||
		result.InverterConfiguration.TargetSolarPowerRatio != 0.22 {
		t.Fatalf("inverter configuration = %#v", result.InverterConfiguration)
	}
	if state.ApplicationStatus == nil ||
		state.ApplicationStatus.ActiveControlLimit.OpModExpLimW == nil ||
		state.ApplicationStatus.ActiveControlLimit.OpModExpLimW.Value != 1200 ||
		len(state.ApplicationStatus.Errors) != 1 ||
		state.ApplicationStatus.Errors[0].Stage != "discovery" {
		t.Fatalf("application status = %#v", state.ApplicationStatus)
	}
	events := state.ResourceEventSnapshot()
	if !hasResourceEvent(events, ResourceEventError, "discovery") {
		t.Fatalf("events = %#v", events)
	}
}

func TestRunCSIPAUSApplicationStepPreservesActiveScheduleWhenDiscoveryFails(t *testing.T) {
	var responseStatuses []models.ResponseStatus
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/rsp":
			responseStatuses = append(responseStatuses, responseStatusFromBody(t, r))
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodGet && r.URL.Path == "/dcap":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("utility offline"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := NewClient(ClientOptions{
		BaseURL:    server.URL + "/dcap",
		HTTPClient: server.Client(),
		Retry:      RetryOptions{Disable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	state := NewState()
	now := time.Unix(1000, 0).UTC()
	limitControl := control("old-limit", now.Add(-time.Second).Unix(), 60, now.Add(-2*time.Second).Unix(), models.DERControlBase{
		OpModExpLimW: &models.ActivePower{Value: 1200},
	})
	limitControl.ResponseRequired = models.ResponseRequiredSpecific
	limitControl.ReplyToHref = "/rsp"
	state.Programs = []models.DERProgram{program("program-1", 0)}
	state.ControlLists = map[string]models.DERControlList{
		"program-1": {
			DERControls: []models.DERControl{limitControl},
		},
	}

	first, err := RunCSIPAUSApplicationStep(context.Background(), client, state, ApplicationStepOptions{
		Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.Control == nil || first.Control.ActiveByControlType[ControlTypeOpModExpLimW] == nil {
		t.Fatalf("first control result = %#v", first.Control)
	}
	wantStatuses := []models.ResponseStatus{models.ResponseStatusEventReceived, models.ResponseStatusEventStarted}
	if !reflect.DeepEqual(responseStatuses, wantStatuses) {
		t.Fatalf("response statuses after first step = %#v, want %#v", responseStatuses, wantStatuses)
	}
	activeBefore := state.SchedulerState(ControlTypeOpModExpLimW).ActiveSchedule
	if activeBefore == nil {
		t.Fatal("active schedule was not stored in State")
	}
	effectiveStartBefore := activeBefore.EffectiveStartInclusive
	effectiveEndBefore := activeBefore.EffectiveEndExclusive

	state.ApplicationSchedule.NextDiscoveryAt = now.Add(-time.Second)
	second, err := RunCSIPAUSApplicationStep(context.Background(), client, state, ApplicationStepOptions{
		Now:                  now.Add(time.Second),
		AutoRefreshDiscovery: true,
		DeviceCapabilityHref: "/dcap",
	})
	if err == nil || !strings.Contains(err.Error(), "utility offline") {
		t.Fatalf("err = %v", err)
	}
	if second.DiscoveryRefreshed {
		t.Fatal("discovery should not be marked refreshed")
	}
	if second.Control == nil ||
		second.Control.ActiveLimitSnapshot.OpModExpLimW == nil ||
		second.Control.ActiveLimitSnapshot.OpModExpLimW.Value != 1200 ||
		second.Control.ActiveLimitSnapshot.OpModExpLimW.Source != LimitSourceActive {
		t.Fatalf("second control result = %#v", second.Control)
	}
	activeAfter := state.SchedulerState(ControlTypeOpModExpLimW).ActiveSchedule
	if activeAfter != activeBefore {
		t.Fatalf("active schedule pointer changed: before=%p after=%p", activeBefore, activeAfter)
	}
	if !activeAfter.EffectiveStartInclusive.Equal(effectiveStartBefore) || !activeAfter.EffectiveEndExclusive.Equal(effectiveEndBefore) {
		t.Fatalf("active schedule effective window changed: before=%s/%s after=%s/%s",
			effectiveStartBefore, effectiveEndBefore, activeAfter.EffectiveStartInclusive, activeAfter.EffectiveEndExclusive)
	}
	if !reflect.DeepEqual(responseStatuses, wantStatuses) {
		t.Fatalf("response statuses after failed discovery = %#v, want unchanged %#v", responseStatuses, wantStatuses)
	}
	events := state.ResourceEventSnapshot()
	if !hasResourceEvent(events, ResourceEventError, "discovery") {
		t.Fatalf("events = %#v", events)
	}
}

func TestRunCSIPAUSApplicationStepLoadsMirrorTelemetryCacheOnce(t *testing.T) {
	cacheDir := t.TempDir()
	cached := NewState()
	reporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	reporter.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/1", MRID: "mup-site"})
	reporter.AddSample(TelemetrySample{Time: time.Unix(10, 0).UTC(), Values: map[string]float64{"realPower": 100}})
	cached.MirrorUsagePointReporters["site"] = reporter
	if err := cached.SaveMirrorTelemetryCache(cacheDir); err != nil {
		t.Fatal(err)
	}

	state := NewState()
	state.MirrorUsagePointReporters["site"] = NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	first, err := RunCSIPAUSApplicationStep(context.Background(), nil, state, ApplicationStepOptions{
		LoadMirrorTelemetryCache: true,
		MirrorTelemetryCacheDir:  cacheDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !first.MirrorTelemetryCacheLoaded || state.MirrorUsagePointReporters["site"].mup == nil || state.MirrorUsagePointReporters["site"].mup.Href != "/mup/1" {
		t.Fatalf("first loaded=%v reporter=%#v", first.MirrorTelemetryCacheLoaded, state.MirrorUsagePointReporters["site"])
	}
	second, err := RunCSIPAUSApplicationStep(context.Background(), nil, state, ApplicationStepOptions{
		LoadMirrorTelemetryCache: true,
		MirrorTelemetryCacheDir:  cacheDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.MirrorTelemetryCacheLoaded {
		t.Fatal("cache loaded more than once")
	}
}

func readRequestBody(t *testing.T, r *http.Request) string {
	t.Helper()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func hasResourceEvent(events []ResourceEvent, eventType ResourceEventType, resource string) bool {
	for _, event := range events {
		if event.Type == eventType && event.Resource == resource {
			return true
		}
	}
	return false
}
