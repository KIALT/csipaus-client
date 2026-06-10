package csipaus

import "math"

type InverterConfigurationType string

const (
	InverterConfigurationDisconnect InverterConfigurationType = "disconnect"
	InverterConfigurationDeenergize InverterConfigurationType = "deenergize"
	InverterConfigurationLimit      InverterConfigurationType = "limit"
)

type InverterConfiguration struct {
	Type                  InverterConfigurationType `json:"type"`
	InvertersCount        int                       `json:"invertersCount,omitempty"`
	TargetSolarWatts      float64                   `json:"targetSolarWatts,omitempty"`
	TargetSolarPowerRatio float64                   `json:"targetSolarPowerRatio,omitempty"`
}

type InverterControlOptions struct {
	SiteWatts                float64
	SolarWatts               float64
	NameplateMaxW            float64
	MaxInvertersCount        int
	BatteryChargeBufferWatts *float64
}

func CalculateInverterConfiguration(snapshot ActiveControlLimitSnapshot, opts InverterControlOptions) InverterConfiguration {
	if snapshot.OpModEnergize != nil && !snapshot.OpModEnergize.Value {
		return InverterConfiguration{Type: InverterConfigurationDeenergize}
	}
	if snapshot.OpModConnect != nil && !snapshot.OpModConnect.Value {
		return InverterConfiguration{Type: InverterConfigurationDisconnect}
	}
	if opts.BatteryChargeBufferWatts != nil {
		snapshot = AdjustActiveControlLimitForBatteryCharging(snapshot, *opts.BatteryChargeBufferWatts)
	}
	exportLimitWatts := math.MaxFloat64
	if snapshot.OpModExpLimW != nil {
		exportLimitWatts = snapshot.OpModExpLimW.Value
	}
	generationLimitWatts := math.MaxFloat64
	if snapshot.OpModGenLimW != nil {
		generationLimitWatts = snapshot.OpModGenLimW.Value
	}
	exportLimitTargetSolarWatts := CalculateTargetSolarWatts(opts.SolarWatts, opts.SiteWatts, exportLimitWatts)
	targetSolarWatts := math.Min(exportLimitTargetSolarWatts, generationLimitWatts)
	return InverterConfiguration{
		Type:                  InverterConfigurationLimit,
		InvertersCount:        opts.MaxInvertersCount,
		TargetSolarWatts:      targetSolarWatts,
		TargetSolarPowerRatio: roundToDecimals(CalculateTargetSolarPowerRatio(opts.NameplateMaxW, targetSolarWatts), 4),
	}
}

func AdjustActiveControlLimitForBatteryCharging(snapshot ActiveControlLimitSnapshot, batteryChargeBufferWatts float64) ActiveControlLimitSnapshot {
	if snapshot.OpModExpLimW != nil && snapshot.OpModExpLimW.Value < batteryChargeBufferWatts {
		snapshot.OpModExpLimW = &NumericControlLimitSnapshot{
			Source: LimitSourceBatteryChargeBuffer,
			Value:  batteryChargeBufferWatts,
		}
	}
	return snapshot
}

func CalculateTargetSolarWatts(solarWatts float64, siteWatts float64, exportLimitWatts float64) float64 {
	changeToMeetExportLimit := -siteWatts - exportLimitWatts
	return roundToDecimals(solarWatts-changeToMeetExportLimit, 9)
}

func CalculateTargetSolarPowerRatio(nameplateMaxW float64, targetSolarWatts float64) float64 {
	if nameplateMaxW == 0 {
		return 0
	}
	ratio := targetSolarWatts / nameplateMaxW
	return math.Min(math.Max(ratio, 0), 1)
}

func roundToDecimals(value float64, decimals int) float64 {
	if decimals < 0 {
		return value
	}
	factor := math.Pow10(decimals)
	return math.Round(value*factor) / factor
}
