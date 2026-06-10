package csipaus

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestDiscoverPipeline(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	responses := map[string]string{
		"/dcap": `<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="2"/></DeviceCapability>`,
		"/edev": `<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="2" results="2">
			<EndDevice href="/edev/1"><LFDI>ignored</LFDI><enabled>true</enabled><FunctionSetAssignmentsListLink href="/wrong"/></EndDevice>
			<EndDevice href="/edev/2"><LFDI>` + lfdi + `</LFDI><enabled>true</enabled><FunctionSetAssignmentsListLink href="/edev/2/fsa"/></EndDevice>
		</EndDeviceList>`,
		"/edev/2/fsa": `<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1">
			<FunctionSetAssignments href="/fsa/1"><mRID>fsa1</mRID><DERProgramListLink href="/fsa/1/derp"/></FunctionSetAssignments>
		</FunctionSetAssignmentsList>`,
		"/fsa/1/derp": `<DERProgramList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1">
			<DERProgram href="/derp/1"><mRID>program1</mRID><primacy>1</primacy><DefaultDERControlLink href="/derp/1/dderc"/><DERControlListLink href="/derp/1/derc"/></DERProgram>
		</DERProgramList>`,
		"/derp/1/dderc": `<DefaultDERControl xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns"><mRID>default1</mRID><setSoftGradW>1</setSoftGradW><DERControlBase><csipaus:opModExpLimW><multiplier>0</multiplier><value>1500</value></csipaus:opModExpLimW></DERControlBase></DefaultDERControl>`,
		"/derp/1/derc":  `<DERControlList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := responses[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", sepXMLMediaType)
		_, _ = w.Write([]byte(body))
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
	result, err := Discover(context.Background(), client, "/dcap")
	if err != nil {
		t.Fatal(err)
	}
	if result.EndDevice.Href != "/edev/2" {
		t.Fatalf("selected EndDevice = %s", result.EndDevice.Href)
	}
	if len(result.Programs) != 1 || result.Programs[0].MRID != "program1" {
		t.Fatalf("programs = %#v", result.Programs)
	}
	if result.DefaultControls["program1"].DefaultControl.DERControlBase.OpModExpLimW.Value != 1500 {
		t.Fatalf("default control not loaded")
	}
	if result.DefaultControls["program1"].DefaultControl.SetSoftGradW == nil || *result.DefaultControls["program1"].DefaultControl.SetSoftGradW != 1 {
		t.Fatalf("setSoftGradW not loaded: %#v", result.DefaultControls["program1"].DefaultControl)
	}
	if got := result.RampRateHelper.GetDERSettingsSetGradW(); got != 1 {
		t.Fatalf("discovered default ramp rate = %d", got)
	}
}

func TestDiscoverFetchesResponseSetsAndResponses(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	startsByPath := map[string][]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		start := r.URL.Query().Get("s")
		if start != "" {
			startsByPath[r.URL.Path] = append(startsByPath[r.URL.Path], start)
		}
		switch r.URL.Path {
		case "/dcap":
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="1"/></DeviceCapability>`))
		case "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/1"><LFDI>` + lfdi + `</LFDI><enabled>true</enabled><FunctionSetAssignmentsListLink href="/edev/1/fsa"/></EndDevice></EndDeviceList>`))
		case "/edev/1/fsa":
			if start == "0" {
				_, _ = w.Write([]byte(`<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><FunctionSetAssignments href="/fsa/1"><mRID>fsa1</mRID><ResponseSetListLink href="/fsa/1/rsps"/></FunctionSetAssignments></FunctionSetAssignmentsList>`))
				return
			}
			http.NotFound(w, r)
		case "/fsa/1/rsps":
			if start == "0" {
				_, _ = w.Write([]byte(`<ResponseSetList xmlns="urn:ieee:std:2030.5:ns" href="/fsa/1/rsps" all="2" results="1"><ResponseSet href="/rsps/1"><mRID>response-set-1</mRID><ResponseListLink href="/rsps/1/rsp" all="2"/></ResponseSet></ResponseSetList>`))
				return
			}
			if start == "1" {
				_, _ = w.Write([]byte(`<ResponseSetList xmlns="urn:ieee:std:2030.5:ns" href="/fsa/1/rsps" all="2" results="1"><ResponseSet href="/rsps/2"><mRID>response-set-2</mRID><ResponseListLink href="/rsps/2/rsp" all="1"/></ResponseSet></ResponseSetList>`))
				return
			}
			http.NotFound(w, r)
		case "/rsps/1/rsp":
			if start == "0" {
				_, _ = w.Write([]byte(`<ResponseList xmlns="urn:ieee:std:2030.5:ns" href="/rsps/1/rsp" all="2" results="1"><Response href="/rsps/1/rsp/1"><createdDateTime>1682475000</createdDateTime><endDeviceLFDI>` + lfdi + `</endDeviceLFDI><status>1</status><subject>generic-subject</subject></Response></ResponseList>`))
				return
			}
			if start == "1" {
				_, _ = w.Write([]byte(`<ResponseList xmlns="urn:ieee:std:2030.5:ns" href="/rsps/1/rsp" all="2" results="1"><DERControlResponse href="/rsps/1/rsp/2"><createdDateTime>1682475060</createdDateTime><endDeviceLFDI>` + lfdi + `</endDeviceLFDI><status>7</status><subject>control-mrid</subject></DERControlResponse></ResponseList>`))
				return
			}
			http.NotFound(w, r)
		case "/rsps/2/rsp":
			if start == "0" {
				_, _ = w.Write([]byte(`<ResponseList xmlns="urn:ieee:std:2030.5:ns" href="/rsps/2/rsp" all="1" results="1"><DERControlResponse href="/rsps/2/rsp/1"><createdDateTime>1682475120</createdDateTime><endDeviceLFDI>` + lfdi + `</endDeviceLFDI><status>3</status><subject>second-control</subject></DERControlResponse></ResponseList>`))
				return
			}
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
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
	result, err := Discover(context.Background(), client, "/dcap")
	if err != nil {
		t.Fatal(err)
	}
	responseSetList, ok := result.ResponseSetLists["fsa1"]
	if !ok || len(responseSetList.ResponseSets) != 2 {
		t.Fatalf("ResponseSetList = %#v ok=%v", responseSetList, ok)
	}
	if len(result.ResponseSets) != 2 || result.ResponseSets[0].MRID != "response-set-1" || result.ResponseSets[1].MRID != "response-set-2" {
		t.Fatalf("ResponseSets = %#v", result.ResponseSets)
	}
	firstResponses, ok := result.ResponseLists["response-set-1"]
	if !ok || len(firstResponses.Responses) != 1 || len(firstResponses.DERControlResponses) != 1 {
		t.Fatalf("first ResponseList = %#v ok=%v", firstResponses, ok)
	}
	if firstResponses.Responses[0].Subject != "generic-subject" || firstResponses.DERControlResponses[0].Status != models.ResponseStatusEventSuperseded {
		t.Fatalf("first responses = %#v", firstResponses)
	}
	secondResponses, ok := result.ResponseLists["response-set-2"]
	if !ok || len(secondResponses.DERControlResponses) != 1 || secondResponses.DERControlResponses[0].Subject != "second-control" {
		t.Fatalf("second ResponseList = %#v ok=%v", secondResponses, ok)
	}
	assertStarts(t, startsByPath, "/edev/1/fsa", []string{"0"})
	assertStarts(t, startsByPath, "/fsa/1/rsps", []string{"0", "1"})
	assertStarts(t, startsByPath, "/rsps/1/rsp", []string{"0", "1"})
	assertStarts(t, startsByPath, "/rsps/2/rsp", []string{"0"})
}

func TestDiscoverAppliesSetGradWBeforeSetSoftGradWAndNoLimit(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	responses := map[string]string{
		"/dcap":          `<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="1"/></DeviceCapability>`,
		"/edev":          `<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><enabled>1</enabled><FunctionSetAssignmentsListLink href="/fsa"/></EndDevice></EndDeviceList>`,
		"/fsa":           `<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><FunctionSetAssignments><DERProgramListLink href="/derp"/></FunctionSetAssignments></FunctionSetAssignmentsList>`,
		"/derp":          `<DERProgramList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><DERProgram><mRID>program1</mRID><primacy>1</primacy><DefaultDERControlLink href="/dderc"/></DERProgram></DERProgramList>`,
		"/dderc":         `<DefaultDERControl xmlns="urn:ieee:std:2030.5:ns"><mRID>default1</mRID><setGradW>0</setGradW><setSoftGradW>99</setSoftGradW><DERControlBase/></DefaultDERControl>`,
		"/dderc-updated": `<DefaultDERControl xmlns="urn:ieee:std:2030.5:ns"><mRID>default1</mRID><setSoftGradW>99</setSoftGradW><DERControlBase/></DefaultDERControl>`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := responses[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", sepXMLMediaType)
		_, _ = w.Write([]byte(body))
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
	state, err := Discover(context.Background(), client, "/dcap")
	if err != nil {
		t.Fatal(err)
	}
	if got := state.RampRateHelper.GetMaxChangeWatts(); got.Type != RampRateNoLimit {
		t.Fatalf("setGradW=0 should win over setSoftGradW, got %#v", got)
	}

	responses["/derp"] = `<DERProgramList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><DERProgram><mRID>program1</mRID><primacy>1</primacy><DefaultDERControlLink href="/dderc-updated"/></DERProgram></DERProgramList>`
	if _, err := DiscoverInto(context.Background(), client, "/dcap", state, DiscoveryOptions{RegisterEndDevice: true}); err != nil {
		t.Fatal(err)
	}
	if got := state.RampRateHelper.GetDERSettingsSetGradW(); got != 99 {
		t.Fatalf("setSoftGradW fallback after refresh = %d", got)
	}
}

func TestDiscoverUsesPaginationAndSkipsEmptyDefaults(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	startsByPath := map[string][]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		start := r.URL.Query().Get("s")
		if start != "" {
			startsByPath[r.URL.Path] = append(startsByPath[r.URL.Path], start)
		}
		switch r.URL.Path {
		case "/dcap":
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="2"/></DeviceCapability>`))
		case "/edev":
			if start == "0" {
				_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="2" results="1"><EndDevice href="/edev/1"><LFDI>ignored</LFDI><enabled>true</enabled></EndDevice></EndDeviceList>`))
				return
			}
			if start == "1" {
				_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="2" results="1"><EndDevice href="/edev/2"><LFDI>` + lfdi + `</LFDI><enabled>true</enabled><FunctionSetAssignmentsListLink href="/fsa"/></EndDevice></EndDeviceList>`))
				return
			}
			http.NotFound(w, r)
		case "/fsa":
			if start == "0" {
				_, _ = w.Write([]byte(`<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="2" results="1"><FunctionSetAssignments href="/fsa/1"><mRID>fsa1</mRID><DERProgramListLink href="/derp-a"/></FunctionSetAssignments></FunctionSetAssignmentsList>`))
				return
			}
			if start == "1" {
				_, _ = w.Write([]byte(`<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="2" results="1"><FunctionSetAssignments href="/fsa/2"><mRID>fsa2</mRID><DERProgramListLink href="/derp-b"/></FunctionSetAssignments></FunctionSetAssignmentsList>`))
				return
			}
			http.NotFound(w, r)
		case "/derp-a":
			if start == "0" {
				_, _ = w.Write([]byte(`<DERProgramList xmlns="urn:ieee:std:2030.5:ns" all="2" results="1"><DERProgram href="/derp/1"><mRID>program1</mRID><primacy>10</primacy><DefaultDERControlLink href="/derp/1/dderc"/><DERControlListLink href="/derp/1/derc"/></DERProgram></DERProgramList>`))
				return
			}
			if start == "1" {
				_, _ = w.Write([]byte(`<DERProgramList xmlns="urn:ieee:std:2030.5:ns" all="2" results="1"><DERProgram href="/derp/2"><mRID>program2</mRID><primacy>1</primacy><DefaultDERControlLink href="/derp/2/dderc"/><DERControlListLink href="/derp/2/derc"/></DERProgram></DERProgramList>`))
				return
			}
			http.NotFound(w, r)
		case "/derp-b":
			if start == "0" {
				_, _ = w.Write([]byte(`<DERProgramList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><DERProgram href="/derp/3"><mRID>program3</mRID><primacy>20</primacy><DefaultDERControlLink href="/derp/3/dderc"/><DERControlListLink href="/derp/3/derc"/></DERProgram></DERProgramList>`))
				return
			}
			http.NotFound(w, r)
		case "/derp/1/dderc":
			_, _ = w.Write([]byte(`<DefaultDERControl xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns"><mRID>default1</mRID><DERControlBase><csipaus:opModExpLimW><multiplier>0</multiplier><value>1500</value></csipaus:opModExpLimW></DERControlBase></DefaultDERControl>`))
		case "/derp/2/dderc":
			w.WriteHeader(http.StatusNoContent)
		case "/derp/3/dderc":
			_, _ = w.Write([]byte(" \n\t "))
		case "/derp/1/derc":
			if start == "0" {
				_, _ = w.Write([]byte(derControlListXML("2", "1", "control1")))
				return
			}
			if start == "1" {
				_, _ = w.Write([]byte(derControlListXML("2", "1", "control2")))
				return
			}
			http.NotFound(w, r)
		case "/derp/2/derc", "/derp/3/derc":
			if start == "0" {
				_, _ = w.Write([]byte(`<DERControlList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`))
				return
			}
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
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
	result, err := Discover(context.Background(), client, "/dcap")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.FSAs) != 2 {
		t.Fatalf("FSAs length = %d", len(result.FSAs))
	}
	if len(result.Programs) != 3 {
		t.Fatalf("Programs length = %d", len(result.Programs))
	}
	if len(result.Defaults) != 1 {
		t.Fatalf("Defaults length = %d", len(result.Defaults))
	}
	if _, ok := result.DefaultControls["program2"]; ok {
		t.Fatal("204 default should have been skipped")
	}
	if _, ok := result.DefaultControls["program3"]; ok {
		t.Fatal("empty default should have been skipped")
	}
	if len(result.ControlLists["program1"].DERControls) != 2 {
		t.Fatalf("program1 controls length = %d", len(result.ControlLists["program1"].DERControls))
	}
	assertStarts(t, startsByPath, "/edev", []string{"0", "1"})
	assertStarts(t, startsByPath, "/fsa", []string{"0", "1"})
	assertStarts(t, startsByPath, "/derp-a", []string{"0", "1"})
	assertStarts(t, startsByPath, "/derp-b", []string{"0"})
	assertStarts(t, startsByPath, "/derp/1/derc", []string{"0", "1"})
	assertStarts(t, startsByPath, "/derp/2/derc", []string{"0"})
	assertStarts(t, startsByPath, "/derp/3/derc", []string{"0"})
}

func TestDiscoverFetchesTimeRegistrationAndSingleDER(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	responses := map[string]string{
		"/dcap": `<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><TimeLink href="/tm"/><EndDeviceListLink href="/edev" all="1"/></DeviceCapability>`,
		"/tm":   `<Time xmlns="urn:ieee:std:2030.5:ns" href="/tm" pollRate="30"><currentTime>1682475000</currentTime><dstEndTime>1682476000</dstEndTime><dstOffset>3600</dstOffset><dstStartTime>1682474000</dstStartTime><quality>7</quality><tzOffset>36000</tzOffset></Time>`,
		"/edev": `<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1">
			<EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><sFDI>123</sFDI><enabled>1</enabled><RegistrationLink href="/edev/1/reg"/><DERListLink href="/edev/1/der" all="1"/><FunctionSetAssignmentsListLink href="/edev/1/fsa"/></EndDevice>
		</EndDeviceList>`,
		"/edev/1/reg": `<Registration xmlns="urn:ieee:std:2030.5:ns" href="/edev/1/reg" pollRate="60"><dateTimeRegistered>1682470000</dateTimeRegistered><pIN>12345</pIN></Registration>`,
		"/edev/1/der": `<DERList xmlns="urn:ieee:std:2030.5:ns" href="/edev/1/der" all="1" results="1"><DER href="/der/1"><DERStatusLink href="/der/1/ders"/></DER></DERList>`,
		"/edev/1/fsa": `<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := responses[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", sepXMLMediaType)
		_, _ = w.Write([]byte(body))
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
	result, err := Discover(context.Background(), client, "/dcap")
	if err != nil {
		t.Fatal(err)
	}
	if result.Time == nil || result.Time.CurrentTime != time.Unix(1682475000, 0).UTC() {
		t.Fatalf("time = %#v", result.Time)
	}
	if result.Registration == nil || result.Registration.PIN != 12345 {
		t.Fatalf("registration = %#v", result.Registration)
	}
	if result.DERList == nil || result.DER == nil || result.DER.Href != "/der/1" || result.DER.DERStatusLink.Href != "/der/1/ders" {
		t.Fatalf("DER result = list:%#v der:%#v", result.DERList, result.DER)
	}
}

func TestDiscoverIntoUsesStateAsOwner(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch r.URL.Path {
		case "/dcap":
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="1"/></DeviceCapability>`))
		case "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><enabled>1</enabled><FunctionSetAssignmentsListLink href="/edev/1/fsa"/></EndDevice></EndDeviceList>`))
		case "/edev/1/fsa":
			_, _ = w.Write([]byte(`<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`))
		default:
			http.NotFound(w, r)
		}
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
	schedulerState := state.SchedulerByControlType[ControlTypeOpModExpLimW]
	responseHistory := state.DERControlResponseHistory
	mirrorReporters := state.MirrorUsagePointReporters
	state.LatestProgramControls = []ProgramControls{{}}
	got, err := DiscoverInto(context.Background(), client, "/dcap", state, DiscoveryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got != state {
		t.Fatal("DiscoverInto did not return the provided State")
	}
	if state.EndDevice.Href != "/edev/1" {
		t.Fatalf("state EndDevice = %#v", state.EndDevice)
	}
	if state.SchedulerByControlType[ControlTypeOpModExpLimW] != schedulerState {
		t.Fatal("DiscoverInto replaced runtime scheduler state")
	}
	if state.DERControlResponseHistory != responseHistory {
		t.Fatal("DiscoverInto replaced DER control response history")
	}
	if !reflect.DeepEqual(state.MirrorUsagePointReporters, mirrorReporters) {
		t.Fatal("DiscoverInto replaced mirror usage point reporters")
	}
	if len(state.LatestProgramControls) != 1 {
		t.Fatalf("LatestProgramControls = %#v", state.LatestProgramControls)
	}
	if len(state.DiscoveredProgramControls) != 0 {
		t.Fatalf("DiscoveredProgramControls = %#v", state.DiscoveredProgramControls)
	}
}

func TestDiscoverIntoKeepsPreviousStateWhenRefreshFails(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch r.URL.Path {
		case "/dcap":
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="1"/></DeviceCapability>`))
		case "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/new"><lFDI>` + lfdi + `</lFDI><enabled>1</enabled><FunctionSetAssignmentsListLink href="/fsa"/></EndDevice></EndDeviceList>`))
		case "/fsa":
			_, _ = w.Write([]byte(`<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><FunctionSetAssignments><DERProgramListLink href="/derp"/></FunctionSetAssignments></FunctionSetAssignmentsList>`))
		case "/derp":
			_, _ = w.Write([]byte(`<DERProgramList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><DERProgram><mRID>new-program</mRID><DefaultDERControlLink href="/dderc"/></DERProgram></DERProgramList>`))
		case "/dderc":
			http.Error(w, "temporary failure", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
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
	state.EndDevice.Href = "/edev/old"
	state.DefaultControls["old-program"] = ProgramDefaultControl{}
	state.ResponseSetLists["old-fsa"] = models.ResponseSetList{Href: "/old/rsps"}
	state.ResponseSets = []models.ResponseSet{{MRID: "old-response-set"}}
	state.ResponseLists["old-response-set"] = models.ResponseList{Href: "/old/rsp"}
	state.LatestProgramControls = []ProgramControls{{}}
	state.DiscoveredProgramControls = []ProgramControls{{}}

	_, err = DiscoverInto(context.Background(), client, "/dcap", state, DiscoveryOptions{})
	if err == nil || !strings.Contains(err.Error(), "temporary failure") {
		t.Fatalf("err = %v", err)
	}
	if state.EndDevice.Href != "/edev/old" {
		t.Fatalf("EndDevice was overwritten: %#v", state.EndDevice)
	}
	if _, ok := state.DefaultControls["old-program"]; !ok {
		t.Fatal("old default controls were cleared")
	}
	if state.ResponseSetLists["old-fsa"].Href != "/old/rsps" ||
		len(state.ResponseSets) != 1 ||
		state.ResponseSets[0].MRID != "old-response-set" ||
		state.ResponseLists["old-response-set"].Href != "/old/rsp" {
		t.Fatalf("response state changed: lists=%#v sets=%#v responses=%#v", state.ResponseSetLists, state.ResponseSets, state.ResponseLists)
	}
	if len(state.LatestProgramControls) != 1 || len(state.DiscoveredProgramControls) != 1 {
		t.Fatalf("program controls changed: latest=%#v discovered=%#v", state.LatestProgramControls, state.DiscoveredProgramControls)
	}
}

func TestDiscoverIntoReplacesDiscoverySnapshotOnSuccess(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	programID := "program1"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch r.URL.Path {
		case "/dcap":
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="1"/></DeviceCapability>`))
		case "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><enabled>1</enabled><FunctionSetAssignmentsListLink href="/fsa"/></EndDevice></EndDeviceList>`))
		case "/fsa":
			_, _ = w.Write([]byte(`<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><FunctionSetAssignments><DERProgramListLink href="/derp"/></FunctionSetAssignments></FunctionSetAssignmentsList>`))
		case "/derp":
			_, _ = w.Write([]byte(`<DERProgramList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><DERProgram><mRID>` + programID + `</mRID><DefaultDERControlLink href="/dderc"/><DERControlListLink href="/derc"/></DERProgram></DERProgramList>`))
		case "/dderc":
			_, _ = w.Write([]byte(`<DefaultDERControl xmlns="urn:ieee:std:2030.5:ns"><mRID>default-` + programID + `</mRID><DERControlBase/></DefaultDERControl>`))
		case "/derc":
			_, _ = w.Write([]byte(`<DERControlList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`))
		default:
			http.NotFound(w, r)
		}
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
	if _, err := DiscoverInto(context.Background(), client, "/dcap", state, DiscoveryOptions{}); err != nil {
		t.Fatal(err)
	}
	programID = "program2"
	if _, err := DiscoverInto(context.Background(), client, "/dcap", state, DiscoveryOptions{}); err != nil {
		t.Fatal(err)
	}
	if len(state.Programs) != 1 || state.Programs[0].MRID != "program2" {
		t.Fatalf("Programs = %#v", state.Programs)
	}
	if _, ok := state.DefaultControls["program1"]; ok {
		t.Fatal("old default control remained")
	}
	if _, ok := state.ControlLists["program1"]; ok {
		t.Fatal("old control list remained")
	}
	if _, ok := state.DefaultControls["program2"]; !ok {
		t.Fatal("new default control missing")
	}
	if len(state.DiscoveredProgramControls) != 1 || state.DiscoveredProgramControls[0].Program.MRID != "program2" {
		t.Fatalf("DiscoveredProgramControls = %#v", state.DiscoveredProgramControls)
	}
}

func TestDiscoverCachesFunctionSetAssignmentsDataAndFallsBackOnFailure(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	cacheDir := t.TempDir()
	failFSA := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch r.URL.Path {
		case "/dcap":
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="1"/></DeviceCapability>`))
		case "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><enabled>1</enabled><FunctionSetAssignmentsListLink href="/fsa"/></EndDevice></EndDeviceList>`))
		case "/fsa":
			if failFSA {
				http.Error(w, "utility unavailable", http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte(`<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><FunctionSetAssignments><mRID>fsa1</mRID><DERProgramListLink href="/derp"/><ResponseSetListLink href="/rsps"/></FunctionSetAssignments></FunctionSetAssignmentsList>`))
		case "/rsps":
			_, _ = w.Write([]byte(`<ResponseSetList xmlns="urn:ieee:std:2030.5:ns" href="/rsps" all="1" results="1"><ResponseSet href="/rsps/1"><mRID>response-set-1</mRID><ResponseListLink href="/rsps/1/rsp" all="1"/></ResponseSet></ResponseSetList>`))
		case "/rsps/1/rsp":
			_, _ = w.Write([]byte(`<ResponseList xmlns="urn:ieee:std:2030.5:ns" href="/rsps/1/rsp" all="1" results="1"><DERControlResponse href="/rsps/1/rsp/1"><createdDateTime>1682475120</createdDateTime><endDeviceLFDI>` + lfdi + `</endDeviceLFDI><status>3</status><subject>cached-control</subject></DERControlResponse></ResponseList>`))
		case "/derp":
			_, _ = w.Write([]byte(`<DERProgramList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><DERProgram><mRID>program1</mRID><DefaultDERControlLink href="/dderc"/><DERControlListLink href="/derc"/></DERProgram></DERProgramList>`))
		case "/dderc":
			_, _ = w.Write([]byte(`<DefaultDERControl xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns"><mRID>default1</mRID><DERControlBase><csipaus:opModExpLimW><multiplier>0</multiplier><value>1500</value></csipaus:opModExpLimW></DERControlBase></DefaultDERControl>`))
		case "/derc":
			_, _ = w.Write([]byte(derControlListXML("1", "1", "control1")))
		default:
			http.NotFound(w, r)
		}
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
	state, err := DiscoverWithOptions(context.Background(), client, "/dcap", DiscoveryOptions{CacheDir: cacheDir})
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Programs) != 1 || state.Programs[0].MRID != "program1" {
		t.Fatalf("initial programs = %#v", state.Programs)
	}
	if len(state.ResponseSets) != 1 || state.ResponseSets[0].MRID != "response-set-1" {
		t.Fatalf("initial response sets = %#v", state.ResponseSets)
	}
	if responses := state.ResponseLists["response-set-1"]; len(responses.DERControlResponses) != 1 || responses.DERControlResponses[0].Subject != "cached-control" {
		t.Fatalf("initial responses = %#v", responses)
	}
	cacheFile := cacheDir + "/cache_functionSetAssignmentsList.json"
	cacheBody, err := os.ReadFile(cacheFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cacheBody), "program1") || !strings.Contains(string(cacheBody), "cached-control") || !strings.Contains(string(cacheBody), lfdi) {
		t.Fatalf("cache body = %s", cacheBody)
	}

	failFSA = true
	state, err = DiscoverWithOptions(context.Background(), client, "/dcap", DiscoveryOptions{CacheDir: cacheDir})
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Programs) != 1 || state.Programs[0].MRID != "program1" {
		t.Fatalf("cached programs = %#v", state.Programs)
	}
	if state.DefaultControls["program1"].DefaultControl.DERControlBase.OpModExpLimW.Value != 1500 {
		t.Fatal("cached default control missing")
	}
	if len(state.ControlLists["program1"].DERControls) != 1 {
		t.Fatalf("cached controls = %#v", state.ControlLists["program1"].DERControls)
	}
	if len(state.ResponseSets) != 1 || state.ResponseSets[0].MRID != "response-set-1" {
		t.Fatalf("cached response sets = %#v", state.ResponseSets)
	}
	if responses := state.ResponseLists["response-set-1"]; len(responses.DERControlResponses) != 1 || responses.DERControlResponses[0].Subject != "cached-control" {
		t.Fatalf("cached responses = %#v", responses)
	}
}

func TestDiscoverFunctionSetAssignmentsCacheRequiresMatchingLFDI(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	cacheDir := t.TempDir()
	cache := functionSetAssignmentsCache(cacheDir)
	if err := cache.Set(functionSetAssignmentsCacheData{
		LFDI: "different",
		Data: []functionSetAssignmentsProgramData{{
			FunctionSetAssignments: models.FunctionSetAssignments{MRID: "fsa1"},
			Programs:               []cachedDERProgramData{{Program: models.DERProgram{MRID: "cached-program"}}},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch r.URL.Path {
		case "/dcap":
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="1"/></DeviceCapability>`))
		case "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><enabled>1</enabled><FunctionSetAssignmentsListLink href="/fsa"/></EndDevice></EndDeviceList>`))
		case "/fsa":
			http.Error(w, "utility unavailable", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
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
	_, err = DiscoverWithOptions(context.Background(), client, "/dcap", DiscoveryOptions{CacheDir: cacheDir})
	if err == nil || !strings.Contains(err.Error(), "utility unavailable") {
		t.Fatalf("err = %v", err)
	}
}

func TestDiscoverIgnoresInvalidFunctionSetAssignmentsCache(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	cacheDir := t.TempDir()
	if err := os.WriteFile(cacheDir+"/cache_functionSetAssignmentsList.json", []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch r.URL.Path {
		case "/dcap":
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="1"/></DeviceCapability>`))
		case "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><enabled>1</enabled><FunctionSetAssignmentsListLink href="/fsa"/></EndDevice></EndDeviceList>`))
		case "/fsa":
			http.Error(w, "utility unavailable", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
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
	state.Programs = []models.DERProgram{{MRID: "old"}}
	_, err = DiscoverInto(context.Background(), client, "/dcap", state, DiscoveryOptions{CacheDir: cacheDir})
	if err == nil || !strings.Contains(err.Error(), "utility unavailable") {
		t.Fatalf("err = %v", err)
	}
	if len(state.Programs) != 1 || state.Programs[0].MRID != "old" {
		t.Fatalf("state was mutated despite invalid cache: %#v", state.Programs)
	}
}

func TestDiscoverWithOptionsPutsConnectionPointWhenRequested(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	var putPath string
	var putBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/dcap":
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="1"/></DeviceCapability>`))
		case r.Method == http.MethodGet && r.URL.Path == "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns" all="1" results="1"><EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><enabled>1</enabled><csipaus:ConnectionPointLink href="/edev/1/cp"/><FunctionSetAssignmentsListLink href="/edev/1/fsa"/></EndDevice></EndDeviceList>`))
		case r.Method == http.MethodPut && r.URL.Path == "/edev/1/cp":
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			putPath = r.URL.Path
			putBody = string(raw)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/edev/1/fsa":
			_, _ = w.Write([]byte(`<FunctionSetAssignmentsList xmlns="urn:ieee:std:2030.5:ns" all="0" results="0"/>`))
		default:
			http.NotFound(w, r)
		}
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
	result, err := DiscoverWithOptions(context.Background(), client, "/dcap", DiscoveryOptions{
		PutConnectionPoint: true,
		ConnectionPointID:  "NMI123456",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.EndDevice.ConnectionPointLink.Href != "/edev/1/cp" {
		t.Fatalf("connection point link = %#v", result.EndDevice.ConnectionPointLink)
	}
	if putPath != "/edev/1/cp" {
		t.Fatalf("put path = %s", putPath)
	}
	if !strings.HasPrefix(putBody, xmlDeclaration) || !strings.Contains(putBody, `<csipaus:connectionPointId>NMI123456</csipaus:connectionPointId>`) {
		t.Fatalf("put body = %s", putBody)
	}
}

func TestDiscoverWithOptionsRequiresConnectionPointIDWhenPutting(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	putRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", sepXMLMediaType)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/dcap":
			_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="1"/></DeviceCapability>`))
		case r.Method == http.MethodGet && r.URL.Path == "/edev":
			_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns" all="1" results="1"><EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><enabled>1</enabled><csipaus:ConnectionPointLink href="/edev/1/cp"/><FunctionSetAssignmentsListLink href="/edev/1/fsa"/></EndDevice></EndDeviceList>`))
		case r.Method == http.MethodPut:
			putRequests++
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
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
	_, err = DiscoverWithOptions(context.Background(), client, "/dcap", DiscoveryOptions{PutConnectionPoint: true})
	if err == nil || !strings.Contains(err.Error(), "connectionPointID is required") {
		t.Fatalf("err = %v", err)
	}
	if putRequests != 0 {
		t.Fatalf("put requests = %d", putRequests)
	}
}

func TestDiscoverRequiresExactlyOneDERWhenDERListPresent(t *testing.T) {
	const lfdi = "4075DE6031E562ACF4D9EAA765A5B2ED00057269"
	for _, derListXML := range []string{
		`<DERList xmlns="urn:ieee:std:2030.5:ns" href="/edev/1/der" all="0" results="0"/>`,
		`<DERList xmlns="urn:ieee:std:2030.5:ns" href="/edev/1/der" all="2" results="2"><DER href="/der/1"/><DER href="/der/2"/></DERList>`,
	} {
		t.Run(derListXML, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", sepXMLMediaType)
				switch r.URL.Path {
				case "/dcap":
					_, _ = w.Write([]byte(`<DeviceCapability xmlns="urn:ieee:std:2030.5:ns"><EndDeviceListLink href="/edev" all="1"/></DeviceCapability>`))
				case "/edev":
					_, _ = w.Write([]byte(`<EndDeviceList xmlns="urn:ieee:std:2030.5:ns" all="1" results="1"><EndDevice href="/edev/1"><lFDI>` + lfdi + `</lFDI><enabled>1</enabled><DERListLink href="/edev/1/der" all="1"/><FunctionSetAssignmentsListLink href="/edev/1/fsa"/></EndDevice></EndDeviceList>`))
				case "/edev/1/der":
					_, _ = w.Write([]byte(derListXML))
				default:
					http.NotFound(w, r)
				}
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
			_, err = Discover(context.Background(), client, "/dcap")
			if err == nil || !strings.Contains(err.Error(), "want exactly 1") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func assertStarts(t *testing.T, startsByPath map[string][]string, path string, want []string) {
	t.Helper()
	if got := startsByPath[path]; !reflect.DeepEqual(got, want) {
		t.Fatalf("%s starts = %#v, want %#v", path, got, want)
	}
}

func derControlListXML(all, results, mrid string) string {
	return `<DERControlList xmlns="urn:ieee:std:2030.5:ns" xmlns:csipaus="https://csipaus.org/ns" all="` + all + `" results="` + results + `">
		<DERControl href="/derc/` + mrid + `"><mRID>` + mrid + `</mRID><creationTime>100</creationTime>
			<EventStatus><currentStatus>0</currentStatus><dateTime>100</dateTime><potentiallySuperseded>false</potentiallySuperseded></EventStatus>
			<interval><duration>300</duration><start>900</start></interval>
			<DERControlBase><csipaus:opModExpLimW><multiplier>0</multiplier><value>1</value></csipaus:opModExpLimW></DERControlBase>
		</DERControl>
	</DERControlList>`
}
