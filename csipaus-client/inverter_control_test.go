package csipaus

import "testing"

func TestCalculateTargetSolarWattsMatchesOpenDynamicCases(t *testing.T) {
	cases := []struct {
		name             string
		solarWatts       float64
		siteWatts        float64
		exportLimitWatts float64
		want             float64
	}{
		{name: "site importing at limit", solarWatts: 2000, siteWatts: 5000, exportLimitWatts: 5000, want: 12000},
		{name: "exporting below limit", solarWatts: 5000, siteWatts: -4000, exportLimitWatts: 5000, want: 6000},
		{name: "exporting above limit", solarWatts: 8000, siteWatts: -7000, exportLimitWatts: 5000, want: 6000},
		{name: "floating point", solarWatts: 8.13, siteWatts: -5.75, exportLimitWatts: 0, want: 2.38},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CalculateTargetSolarWatts(tc.solarWatts, tc.siteWatts, tc.exportLimitWatts)
			if got != tc.want {
				t.Fatalf("target solar = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCalculateInverterConfiguration(t *testing.T) {
	snapshot := ActiveControlLimitSnapshot{
		OpModExpLimW: &NumericControlLimitSnapshot{Source: LimitSourceActive, Value: 5000},
		OpModGenLimW: &NumericControlLimitSnapshot{Source: LimitSourceActive, Value: 5500},
	}
	got := CalculateInverterConfiguration(snapshot, InverterControlOptions{
		SiteWatts:         -7000,
		SolarWatts:        8000,
		NameplateMaxW:     10000,
		MaxInvertersCount: 2,
	})
	want := InverterConfiguration{
		Type:                  InverterConfigurationLimit,
		InvertersCount:        2,
		TargetSolarWatts:      5500,
		TargetSolarPowerRatio: 0.55,
	}
	if got != want {
		t.Fatalf("configuration = %#v, want %#v", got, want)
	}

	got = CalculateInverterConfiguration(ActiveControlLimitSnapshot{
		OpModEnergize: &BoolControlLimitSnapshot{Source: LimitSourceActive, Value: false},
	}, InverterControlOptions{})
	if got.Type != InverterConfigurationDeenergize {
		t.Fatalf("deenergize configuration = %#v", got)
	}

	got = CalculateInverterConfiguration(ActiveControlLimitSnapshot{
		OpModConnect: &BoolControlLimitSnapshot{Source: LimitSourceActive, Value: false},
	}, InverterControlOptions{})
	if got.Type != InverterConfigurationDisconnect {
		t.Fatalf("disconnect configuration = %#v", got)
	}
}

func TestAdjustActiveControlLimitForBatteryCharging(t *testing.T) {
	snapshot := ActiveControlLimitSnapshot{
		OpModExpLimW: &NumericControlLimitSnapshot{Source: LimitSourceActive, Value: 1000},
		OpModImpLimW: &NumericControlLimitSnapshot{Source: LimitSourceActive, Value: 2000},
	}
	got := AdjustActiveControlLimitForBatteryCharging(snapshot, 1500)
	if got.OpModExpLimW == nil || got.OpModExpLimW.Value != 1500 || got.OpModExpLimW.Source != LimitSourceBatteryChargeBuffer {
		t.Fatalf("adjusted export limit = %#v", got.OpModExpLimW)
	}
	if got.OpModImpLimW == nil || got.OpModImpLimW.Value != 2000 {
		t.Fatalf("import limit should not change = %#v", got.OpModImpLimW)
	}
}
