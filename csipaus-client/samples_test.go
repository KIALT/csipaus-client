package csipaus

import (
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestApplyApplicationSamplesBuildsTelemetryAndDERStatus(t *testing.T) {
	state := NewState()
	now := time.Unix(1000, 0).UTC()
	sitePower := 123.0
	derPower := 456.0
	derVoltage := 240.0
	derFrequency := 50.0
	soc := 72
	connected := true
	available := false
	operating := true
	faulted := true
	mode := models.OperationalModeStatusTestMode
	storageMode := 3
	result := ApplyApplicationSamples(state, ApplicationSamples{
		Site: &SiteSample{
			RealPowerWatts: &sitePower,
		},
		DER: &DERSample{
			RealPowerWatts:        &derPower,
			VoltageVolts:          &derVoltage,
			FrequencyHz:           &derFrequency,
			StateOfChargePercent:  &soc,
			Connected:             &connected,
			Available:             &available,
			Operating:             &operating,
			Faulted:               &faulted,
			OperationalModeStatus: &mode,
			StorageModeStatus:     &storageMode,
		},
	}, now)

	site := result.TelemetrySamples[DefaultSiteReporterName]
	if len(site) != 1 || site[0].Time != now || site[0].Values["realPower"] != 123 {
		t.Fatalf("site telemetry = %#v", site)
	}
	if _, ok := site[0].Values["voltage"]; ok {
		t.Fatalf("nil voltage should not be emitted: %#v", site[0].Values)
	}
	der := result.TelemetrySamples[DefaultDERReporterName]
	if len(der) != 1 || der[0].Values["realPower"] != 456 {
		t.Fatalf("DER telemetry = %#v", der)
	}
	if der[0].Values["voltage"] != 240 || der[0].Values["frequency"] != 50 {
		t.Fatalf("DER voltage/frequency telemetry = %#v", der[0].Values)
	}
	if state.DERStatus == nil || result.DERStatus == nil || state.DERStatus.ReadingTime != now {
		t.Fatalf("DERStatus missing: state=%#v result=%#v", state.DERStatus, result.DERStatus)
	}
	if state.DERStatus.OperationalModeStatus.Value != models.OperationalModeStatusTestMode {
		t.Fatalf("operational mode = %#v", state.DERStatus.OperationalModeStatus)
	}
	wantConnect := models.ConnectStatusConnected | models.ConnectStatusOperating | models.ConnectStatusFault
	if state.DERStatus.GenConnectStatus.Value != wantConnect {
		t.Fatalf("connect status = %#v, want %#v", state.DERStatus.GenConnectStatus.Value, wantConnect)
	}
	if state.DERStatus.StateOfChargeStatus == nil || state.DERStatus.StateOfChargeStatus.Value != 72 {
		t.Fatalf("state of charge = %#v", state.DERStatus.StateOfChargeStatus)
	}
	if state.DERStatus.StorageModeStatus == nil || state.DERStatus.StorageModeStatus.Value != 3 {
		t.Fatalf("storage mode = %#v", state.DERStatus.StorageModeStatus)
	}
	if state.DERAvailability == nil || result.DERAvailability == nil || state.DERAvailability.ReadingTime != now {
		t.Fatalf("DERAvailability missing: state=%#v result=%#v", state.DERAvailability, result.DERAvailability)
	}
}

func TestApplyApplicationSamplesSkipsEmptyTelemetryValues(t *testing.T) {
	state := NewState()
	now := time.Unix(1000, 0).UTC()
	result := ApplyApplicationSamples(state, ApplicationSamples{
		Site: &SiteSample{},
		DER:  &DERSample{},
	}, now)
	if len(result.TelemetrySamples) != 0 {
		t.Fatalf("telemetry samples = %#v", result.TelemetrySamples)
	}
	if result.DERStatus == nil || result.DERAvailability == nil {
		t.Fatalf("DER resources missing: status=%#v availability=%#v", result.DERStatus, result.DERAvailability)
	}
}
