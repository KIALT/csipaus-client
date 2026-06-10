package csipaus

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestApplicationStatusSnapshotIncludesProtocolState(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	state := NewState()
	state.DeviceCapability = models.DeviceCapability{
		Href:                 "/dcap",
		PollRate:             300,
		TimeLink:             models.Link{Href: "/tm"},
		EndDeviceListLink:    models.ListLink{Href: "/edev", All: 1},
		MirrorUsagePointLink: models.ListLink{Href: "/mup", All: 1},
	}
	state.EndDevice = models.EndDevice{
		Href:                           "/edev/1",
		LFDI:                           "lfdi",
		SFDI:                           "sfdi",
		Enabled:                        true,
		RegistrationLink:               models.Link{Href: "/edev/1/reg"},
		DERListLink:                    models.ListLink{Href: "/edev/1/der", All: 1},
		FunctionSetAssignmentsListLink: models.ListLink{Href: "/edev/1/fsa", All: 1},
		ConnectionPointLink:            models.Link{Href: "/edev/1/cp"},
	}
	state.Time = &models.Time{Href: "/tm", PollRate: 120, CurrentTime: now}
	state.Registration = &models.Registration{Href: "/edev/1/reg", PollRate: 60, DateTimeRegistered: now}
	state.DERList = &models.DERList{Href: "/edev/1/der", DERs: []models.DER{{Href: "/der/1"}}}
	state.DER = &models.DER{
		Href:                "/der/1",
		DERCapabilityLink:   models.Link{Href: "/der/1/dercap"},
		DERSettingsLink:     models.Link{Href: "/der/1/derg"},
		DERStatusLink:       models.Link{Href: "/der/1/ders"},
		DERAvailabilityLink: models.Link{Href: "/der/1/dera"},
	}
	state.DERCapability = &models.DERCapability{}
	state.DERSettings = &models.DERSettings{}
	state.DERStatus = &models.DERStatus{}
	state.DERAvailability = &models.DERAvailability{}
	state.MirrorUsagePointList = &models.MirrorUsagePointList{Href: "/mup", All: 1, Results: 1, PollRate: 45}
	reporter := NewMirrorUsagePointReporter(NewSiteMirrorUsagePointConfig("mup-site", "lfdi", []MirrorReadingDefinition{realPowerReadingDefinition()}))
	reporter.SetMirrorUsagePoint(models.MirrorUsagePoint{Href: "/mup/site", PostRate: 60})
	reporter.AddSample(TelemetrySample{Time: now, Values: map[string]float64{"realPower": 100}})
	reporter.bufferReadings(models.MirrorMeterReading{MRID: "buffered"})
	state.MirrorUsagePointReporters["site"] = reporter

	snapshot := NewApplicationStatusSnapshot(now, ApplicationStepResult{}, state)
	if snapshot.Protocol.DeviceCapability.Href != "/dcap" ||
		snapshot.Protocol.DeviceCapability.TimeHref != "/tm" ||
		snapshot.Protocol.EndDevice.RegistrationHref != "/edev/1/reg" ||
		!snapshot.Protocol.EndDevice.Enabled ||
		!snapshot.Protocol.Time.Synced ||
		snapshot.Protocol.Time.PollRate != 120 ||
		!snapshot.Protocol.Registration.Synced ||
		snapshot.Protocol.DER.ListResults != 1 ||
		snapshot.Protocol.DER.CapabilityHref != "/der/1/dercap" ||
		!snapshot.Protocol.DER.CapabilitySynced ||
		!snapshot.Protocol.DER.SettingsSynced ||
		!snapshot.Protocol.DER.StatusSynced ||
		!snapshot.Protocol.DER.AvailabilitySynced ||
		!snapshot.Protocol.MirrorUsagePointList.Synced ||
		snapshot.Protocol.MirrorUsagePointList.PollRate != 45 {
		t.Fatalf("protocol snapshot = %#v", snapshot.Protocol)
	}
	site := snapshot.Protocol.MirrorReporters["site"]
	if site.MRID != "mup-site" ||
		site.DeviceLFDI != "lfdi" ||
		site.Href != "/mup/site" ||
		site.PostRate != 60 ||
		site.SampleCount != 1 ||
		site.BufferCount != 1 ||
		site.NeedsRebuild {
		t.Fatalf("site reporter status = %#v", site)
	}
}

func TestApplicationStatusSnapshotJSON(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	result := ApplicationStepResult{
		DiscoveryRefreshed:         true,
		NextDiscoveryAt:            now.Add(time.Minute),
		ResourcePollersConfigured:  []string{"time", "registration"},
		MirrorTelemetryCacheLoaded: true,
		TelemetrySamplesAdded:      map[string]int{"site": 2},
		Control: &ControlProcessingResult{ActiveLimitSnapshot: ActiveControlLimitSnapshot{
			OpModExpLimW: &NumericControlLimitSnapshot{Source: LimitSourceActive, Value: 1000},
		}},
		InverterConfiguration: &InverterConfiguration{
			Type:                  InverterConfigurationLimit,
			InvertersCount:        2,
			TargetSolarWatts:      2000,
			TargetSolarPowerRatio: 0.2,
		},
		DERResources: DERResourceReportResult{Reported: []DERResourceType{DERResourceStatus}},
		MirrorTelemetry: MirrorTelemetryStepResult{Reporters: map[string]MirrorTelemetryReporterResult{
			"site": {Created: true, Posted: 1},
		}},
		Errors: []ApplicationStepError{{Stage: "controlResponse", Name: "event-1", Err: errors.New("temporary failure")}},
	}
	state := NewState()
	state.ControlResponseOutbox.Enqueue(ControlResponseEvent{MRID: "event-1"})
	state.ApplicationRunner.StepCount = 7
	snapshot := NewApplicationStatusSnapshot(now, result, state)
	body, err := snapshot.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got["discoveryRefreshed"] != true || got["pendingControlResponses"] != float64(1) {
		t.Fatalf("snapshot json = %s", body)
	}
	resourcePollers := got["resourcePollersConfigured"].([]any)
	if len(resourcePollers) != 2 || resourcePollers[0] != "time" || resourcePollers[1] != "registration" {
		t.Fatalf("resourcePollersConfigured = %#v", resourcePollers)
	}
	if got["runner"].(map[string]any)["stepCount"] != float64(7) {
		t.Fatalf("runner = %#v", got["runner"])
	}
	if _, ok := got["protocol"].(map[string]any); !ok {
		t.Fatalf("protocol status missing: %s", body)
	}
	active := got["activeControlLimit"].(map[string]any)
	if active["opModExpLimW"].(map[string]any)["value"] != float64(1000) {
		t.Fatalf("active control limit = %#v", active)
	}
	if got["inverterConfiguration"].(map[string]any)["type"] != string(InverterConfigurationLimit) {
		t.Fatalf("inverter configuration = %#v", got["inverterConfiguration"])
	}
	errorsList := got["errors"].([]any)
	if errorsList[0].(map[string]any)["stage"] != "controlResponse" {
		t.Fatalf("errors = %#v", errorsList)
	}
}

func TestRunCSIPAUSApplicationStepStoresErrorStatus(t *testing.T) {
	state := NewState()
	_, err := RunCSIPAUSApplicationStep(context.Background(), nil, state, ApplicationStepOptions{
		Now:                time.Unix(1000, 0).UTC(),
		ReportDERResources: true,
	})
	if !errors.Is(err, ErrClientMissing) {
		t.Fatalf("err = %v", err)
	}
	if state.ApplicationStatus == nil || len(state.ApplicationStatus.Errors) != 1 {
		t.Fatalf("application status = %#v", state.ApplicationStatus)
	}
	if state.ApplicationStatus.Errors[0].Stage != "derResources" || state.ApplicationStatus.Errors[0].Error != ErrClientMissing.Error() {
		t.Fatalf("application errors = %#v", state.ApplicationStatus.Errors)
	}
}
