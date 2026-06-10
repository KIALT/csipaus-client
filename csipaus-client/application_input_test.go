package csipaus

import (
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestApplicationInputDeepCopiesSamplePointers(t *testing.T) {
	state := NewState()
	sitePower := -7000.0
	siteVoltage := 240.0
	derPower := 8000.0
	derVoltage := 239.0
	derFrequency := 50.0
	soc := 70
	connected := true
	mode := models.OperationalModeStatusOperationalMode
	state.SetSiteSample(SiteSample{
		Time:           time.Unix(1000, 0).UTC(),
		RealPowerWatts: &sitePower,
		VoltageVolts:   &siteVoltage,
	})
	state.SetDERSample(DERSample{
		Time:                  time.Unix(1000, 0).UTC(),
		RealPowerWatts:        &derPower,
		VoltageVolts:          &derVoltage,
		FrequencyHz:           &derFrequency,
		StateOfChargePercent:  &soc,
		Connected:             &connected,
		OperationalModeStatus: &mode,
	})

	sitePower = -1
	siteVoltage = 1
	derPower = 1
	derVoltage = 1
	derFrequency = 1
	soc = 1
	connected = false
	mode = models.OperationalModeStatusTestMode

	opts := state.ApplicationInput.ApplyToStepOptions(ApplicationStepOptions{})
	if opts.Samples.Site == nil || *opts.Samples.Site.RealPowerWatts != -7000 || *opts.Samples.Site.VoltageVolts != 240 {
		t.Fatalf("site sample = %#v", opts.Samples.Site)
	}
	if opts.Samples.DER == nil ||
		*opts.Samples.DER.RealPowerWatts != 8000 ||
		*opts.Samples.DER.VoltageVolts != 239 ||
		*opts.Samples.DER.FrequencyHz != 50 ||
		*opts.Samples.DER.StateOfChargePercent != 70 ||
		!*opts.Samples.DER.Connected ||
		*opts.Samples.DER.OperationalModeStatus != models.OperationalModeStatusOperationalMode {
		t.Fatalf("DER sample = %#v", opts.Samples.DER)
	}

	*opts.Samples.Site.RealPowerWatts = -2
	*opts.Samples.DER.RealPowerWatts = 2
	latest := state.ApplicationInput.LatestSamples()
	if latest.Site == nil || *latest.Site.RealPowerWatts != -7000 {
		t.Fatalf("latest site was polluted = %#v", latest.Site)
	}
	if latest.DER == nil || *latest.DER.RealPowerWatts != 8000 {
		t.Fatalf("latest DER was polluted = %#v", latest.DER)
	}

	*latest.Site.RealPowerWatts = -3
	*latest.DER.RealPowerWatts = 3
	second := state.ApplicationInput.ApplyToStepOptions(ApplicationStepOptions{})
	if second.InverterControlOptions == nil ||
		second.InverterControlOptions.SiteWatts != -7000 ||
		second.InverterControlOptions.SolarWatts != 8000 {
		t.Fatalf("latest inverter inputs were polluted = %#v", second.InverterControlOptions)
	}
	if second.Samples.Site != nil || second.Samples.DER != nil {
		t.Fatalf("pending samples should be consumed once = %#v", second.Samples)
	}
}

func TestMergeApplicationSamplesDeepCopiesBaseAndExtra(t *testing.T) {
	basePower := 100.0
	extraPower := 200.0
	merged := mergeApplicationSamples(
		ApplicationSamples{Site: &SiteSample{RealPowerWatts: &basePower}},
		ApplicationSamples{DER: &DERSample{RealPowerWatts: &extraPower}},
	)
	basePower = 1
	extraPower = 2
	if merged.Site == nil || *merged.Site.RealPowerWatts != 100 {
		t.Fatalf("merged site = %#v", merged.Site)
	}
	if merged.DER == nil || *merged.DER.RealPowerWatts != 200 {
		t.Fatalf("merged DER = %#v", merged.DER)
	}
}
