package csipaus

import (
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

const (
	DefaultSiteReporterName = "site"
	DefaultDERReporterName  = "der"
)

type SiteSample struct {
	Time             time.Time `json:"time,omitempty"`
	RealPowerWatts   *float64  `json:"realPowerWatts,omitempty"`
	ReactivePowerVar *float64  `json:"reactivePowerVar,omitempty"`
	VoltageVolts     *float64  `json:"voltageVolts,omitempty"`
	FrequencyHz      *float64  `json:"frequencyHz,omitempty"`
}

type DERSample struct {
	Time                  time.Time                          `json:"time,omitempty"`
	RealPowerWatts        *float64                           `json:"realPowerWatts,omitempty"`
	ReactivePowerVar      *float64                           `json:"reactivePowerVar,omitempty"`
	ApparentPowerVA       *float64                           `json:"apparentPowerVA,omitempty"`
	VoltageVolts          *float64                           `json:"voltageVolts,omitempty"`
	FrequencyHz           *float64                           `json:"frequencyHz,omitempty"`
	StateOfChargePercent  *int                               `json:"stateOfChargePercent,omitempty"`
	Connected             *bool                              `json:"connected,omitempty"`
	Available             *bool                              `json:"available,omitempty"`
	Operating             *bool                              `json:"operating,omitempty"`
	Faulted               *bool                              `json:"faulted,omitempty"`
	OperationalModeStatus *models.OperationalModeStatusValue `json:"operationalModeStatus,omitempty"`
	StorageModeStatus     *int                               `json:"storageModeStatus,omitempty"`
}

type ApplicationSamples struct {
	Site           *SiteSample
	DER            *DERSample
	SiteReporter   string
	DERReporter    string
	ExtraTelemetry map[string][]TelemetrySample
}

type ApplicationSampleResult struct {
	TelemetrySamples map[string][]TelemetrySample
	DERStatus        *models.DERStatus
	DERAvailability  *models.DERAvailability
}

func ApplyApplicationSamples(state *State, samples ApplicationSamples, now time.Time) ApplicationSampleResult {
	if state == nil {
		state = NewState()
	} else {
		state.EnsureRuntimeState()
	}
	if now.IsZero() {
		now = time.Now()
	}
	result := ApplicationSampleResult{TelemetrySamples: map[string][]TelemetrySample{}}
	for name, values := range samples.ExtraTelemetry {
		result.TelemetrySamples[name] = append(result.TelemetrySamples[name], values...)
	}
	if samples.Site != nil {
		name := samples.SiteReporter
		if name == "" {
			name = DefaultSiteReporterName
		}
		sample := siteTelemetrySample(*samples.Site, now)
		if len(sample.Values) > 0 {
			result.TelemetrySamples[name] = append(result.TelemetrySamples[name], sample)
		}
	}
	if samples.DER != nil {
		name := samples.DERReporter
		if name == "" {
			name = DefaultDERReporterName
		}
		sample := derTelemetrySample(*samples.DER, now)
		if len(sample.Values) > 0 {
			result.TelemetrySamples[name] = append(result.TelemetrySamples[name], sample)
		}
		status := derStatusFromSample(*samples.DER, now)
		availability := models.DERAvailability{ReadingTime: sample.Time}
		state.DERStatus = &status
		state.DERAvailability = &availability
		result.DERStatus = &status
		result.DERAvailability = &availability
	}
	return result
}

func siteTelemetrySample(sample SiteSample, fallback time.Time) TelemetrySample {
	values := map[string]float64{}
	addSampleValue(values, "realPower", sample.RealPowerWatts)
	addSampleValue(values, "reactivePower", sample.ReactivePowerVar)
	addSampleValue(values, "voltage", sample.VoltageVolts)
	addSampleValue(values, "frequency", sample.FrequencyHz)
	return TelemetrySample{Time: sampleTime(sample.Time, fallback), Values: values}
}

func derTelemetrySample(sample DERSample, fallback time.Time) TelemetrySample {
	values := map[string]float64{}
	addSampleValue(values, "realPower", sample.RealPowerWatts)
	addSampleValue(values, "reactivePower", sample.ReactivePowerVar)
	addSampleValue(values, "apparentPower", sample.ApparentPowerVA)
	addSampleValue(values, "voltage", sample.VoltageVolts)
	addSampleValue(values, "frequency", sample.FrequencyHz)
	return TelemetrySample{Time: sampleTime(sample.Time, fallback), Values: values}
}

func derStatusFromSample(sample DERSample, fallback time.Time) models.DERStatus {
	at := sampleTime(sample.Time, fallback)
	mode := models.OperationalModeStatusOperationalMode
	if sample.OperationalModeStatus != nil {
		mode = *sample.OperationalModeStatus
	}
	status := models.DERStatus{
		ReadingTime: at,
		OperationalModeStatus: models.OperationalModeStatus{
			DateTime: at,
			Value:    mode,
		},
		GenConnectStatus: models.ConnectStatus{
			DateTime: at,
			Value:    connectStatusValue(sample.Connected, sample.Available, sample.Operating, sample.Faulted),
		},
	}
	if sample.StateOfChargePercent != nil {
		status.StateOfChargeStatus = &models.StateOfChargeStatus{DateTime: at, Value: *sample.StateOfChargePercent}
	}
	if sample.StorageModeStatus != nil {
		status.StorageModeStatus = &models.StorageModeStatus{DateTime: at, Value: *sample.StorageModeStatus}
	}
	return status
}

func connectStatusValue(connected *bool, available *bool, operating *bool, faulted *bool) models.ConnectStatusValue {
	var value models.ConnectStatusValue
	if boolOrDefault(connected, true) {
		value |= models.ConnectStatusConnected
	}
	if boolOrDefault(available, true) {
		value |= models.ConnectStatusAvailable
	}
	if boolOrDefault(operating, true) {
		value |= models.ConnectStatusOperating
	}
	if boolOrDefault(faulted, false) {
		value |= models.ConnectStatusFault
	}
	return value
}

func sampleTime(value time.Time, fallback time.Time) time.Time {
	if value.IsZero() {
		return fallback
	}
	return value
}

func addSampleValue(values map[string]float64, key string, value *float64) {
	if value != nil {
		values[key] = *value
	}
}

func boolOrDefault(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}
