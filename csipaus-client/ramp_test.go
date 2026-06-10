package csipaus

import (
	"math"
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestRampRateHelperSetGradWAndMaxChange(t *testing.T) {
	helper := NewRampRateHelper()
	helper.SetDefaultDERControlRampRate(nil)
	if got := helper.GetDERSettingsSetGradW(); got != 28 {
		t.Fatalf("default setGradW = %d", got)
	}
	if got := helper.GetMaxChangeWatts(); got.Type != RampRateNoLimit {
		t.Fatalf("max change without nameplate = %#v", got)
	}
	helper.OnDERNameplate(10000)
	got := helper.GetMaxChangeWatts()
	wantWattsPerSecond := 10000 * (defaultRampRatePercentPerSecond / 100)
	if got.Type != RampRateLimited || !almostEqual(got.WattsPerSecond, wantWattsPerSecond) {
		t.Fatalf("default max change = %#v, want %f", got, wantWattsPerSecond)
	}

	noLimit := 0
	helper.SetDefaultDERControlRampRate(&noLimit)
	if got := helper.GetDERSettingsSetGradW(); got != 0 {
		t.Fatalf("no-limit setGradW = %d", got)
	}
	if got := helper.GetMaxChangeWatts(); got.Type != RampRateNoLimit {
		t.Fatalf("no-limit max change = %#v", got)
	}

	onePercent := 100
	helper.SetDefaultDERControlRampRate(&onePercent)
	if got := helper.GetDERSettingsSetGradW(); got != 100 {
		t.Fatalf("one-percent setGradW = %d", got)
	}
	got = helper.GetMaxChangeWatts()
	if got.Type != RampRateLimited || got.WattsPerSecond != 100 {
		t.Fatalf("one-percent max change = %#v", got)
	}
}

func TestStateAppliesDefaultControlRampRateByPrimacy(t *testing.T) {
	state := NewState()
	softGradW := 1
	setGradW := 27
	state.Defaults = []ProgramDefaultControl{
		{
			Program:        models.DERProgram{MRID: "lower-priority", Primacy: 50},
			DefaultControl: models.DefaultDERControl{SetGradW: &setGradW},
		},
		{
			Program:        models.DERProgram{MRID: "higher-priority", Primacy: 1},
			DefaultControl: models.DefaultDERControl{SetSoftGradW: &softGradW},
		},
	}
	state.ApplyDefaultControlRampRate()
	if got := state.RampRateHelper.GetDERSettingsSetGradW(); got != 1 {
		t.Fatalf("soft ramp fallback setGradW = %d", got)
	}

	state.Defaults[1].DefaultControl.SetGradW = &setGradW
	state.ApplyDefaultControlRampRate()
	if got := state.RampRateHelper.GetDERSettingsSetGradW(); got != 27 {
		t.Fatalf("setGradW priority = %d", got)
	}

	state.Defaults = nil
	state.ApplyDefaultControlRampRate()
	if got := state.RampRateHelper.GetDERSettingsSetGradW(); got != 28 {
		t.Fatalf("default ramp reset = %d", got)
	}
}

func TestCalculateRampedValueTimeRamping(t *testing.T) {
	start := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(10 * time.Second)
	cases := []struct {
		name string
		now  time.Time
		want float64
	}{
		{name: "start", now: start, want: 500},
		{name: "during", now: start.Add(5 * time.Second), want: 750},
		{name: "end", now: end, want: 1000},
		{name: "after", now: start.Add(15 * time.Second), want: 1000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CalculateRampedValue(CalculateRampedValueOptions{
				LastValue:     500,
				LastValueTime: start,
				ToValue:       1000,
				Ramping:       Ramping{Type: RampingTypeTime, EndTime: end},
				Now:           tc.now,
			})
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("value = %f, want %f", got, tc.want)
			}
		})
	}
}

func TestCalculateRampedValueSubSecondTimeRamping(t *testing.T) {
	start := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(500 * time.Millisecond)
	got, err := CalculateRampedValue(CalculateRampedValueOptions{
		LastValue:     500,
		LastValueTime: start,
		ToValue:       1000,
		Ramping:       Ramping{Type: RampingTypeTime, EndTime: end},
		Now:           start.Add(100 * time.Millisecond),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != 600 {
		t.Fatalf("sub-second value = %f", got)
	}
}

func TestCalculateRampedValueLimitRamping(t *testing.T) {
	start := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		lastValue float64
		toValue   float64
		now       time.Time
		want      float64
	}{
		{name: "increasing start", lastValue: 500, toValue: 1000, now: start, want: 500},
		{name: "increasing during", lastValue: 500, toValue: 1000, now: start.Add(2 * time.Second), want: 700},
		{name: "increasing capped at target", lastValue: 500, toValue: 1000, now: start.Add(10 * time.Second), want: 1000},
		{name: "decreasing during", lastValue: 1000, toValue: 500, now: start.Add(2 * time.Second), want: 800},
		{name: "decreasing capped at target", lastValue: 1000, toValue: 500, now: start.Add(10 * time.Second), want: 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CalculateRampedValue(CalculateRampedValueOptions{
				LastValue:     tc.lastValue,
				LastValueTime: start,
				ToValue:       tc.toValue,
				Ramping:       Ramping{Type: RampingTypeLimit, MaxChangePerSecond: 100},
				Now:           tc.now,
			})
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("value = %f, want %f", got, tc.want)
			}
		})
	}
}

func TestCalculateRampedValueRejectsFutureLastValue(t *testing.T) {
	_, err := CalculateRampedValue(CalculateRampedValueOptions{
		LastValue:     500,
		LastValueTime: time.Unix(10, 0).UTC(),
		ToValue:       1000,
		Ramping:       Ramping{Type: RampingTypeLimit, MaxChangePerSecond: 100},
		Now:           time.Unix(5, 0).UTC(),
	})
	if err == nil || err.Error() != "lastValueTime is in the future" {
		t.Fatalf("err = %v", err)
	}
}

func TestControlLimitRampHelperRampsBetweenDefaultAndActive(t *testing.T) {
	clock := fakeClock{now: time.Unix(0, 0).UTC()}
	rampRate := NewRampRateHelper()
	rampRate.OnDERNameplate(10000)
	setGradW := 100
	rampRate.SetDefaultDERControlRampRate(&setGradW)
	helper := NewControlLimitRampHelper(rampRate)
	helper.SetNowFunc(clock.Now)

	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetActive, Value: floatPtr(1000)})
	if got := helper.GetRampedValue(); got == nil || *got != 1000 {
		t.Fatalf("initial active value = %v", got)
	}

	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetDefault, Value: floatPtr(500)})
	if got := helper.GetRampedValue(); got == nil || *got != 1000 {
		t.Fatalf("default ramp start = %v", got)
	}
	clock.now = clock.now.Add(2 * time.Second)
	if got := helper.GetRampedValue(); got == nil || *got != 800 {
		t.Fatalf("default ramp during = %v", got)
	}
	clock.now = clock.now.Add(3 * time.Second)
	if got := helper.GetRampedValue(); got == nil || *got != 500 {
		t.Fatalf("default ramp end = %v", got)
	}

	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetActive, Value: floatPtr(1500)})
	if got := helper.GetRampedValue(); got == nil || *got != 500 {
		t.Fatalf("active ramp start = %v", got)
	}
	clock.now = clock.now.Add(5 * time.Second)
	if got := helper.GetRampedValue(); got == nil || *got != 1000 {
		t.Fatalf("active ramp during = %v", got)
	}
}

func TestControlLimitRampHelperUsesTimedRamp(t *testing.T) {
	clock := fakeClock{now: time.Unix(0, 0).UTC()}
	helper := NewControlLimitRampHelper(NewRampRateHelper())
	helper.SetNowFunc(clock.Now)
	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetDefault, Value: floatPtr(1000)})
	if got := helper.GetRampedValue(); got == nil || *got != 1000 {
		t.Fatalf("initial value = %v", got)
	}

	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetActive, Value: floatPtr(500), RampTimeSeconds: floatPtr(10)})
	if got := helper.GetRampedValue(); got == nil || *got != 1000 {
		t.Fatalf("timed ramp start = %v", got)
	}
	clock.now = clock.now.Add(5 * time.Second)
	if got := helper.GetRampedValue(); got == nil || *got != 750 {
		t.Fatalf("timed ramp during = %v", got)
	}
	clock.now = clock.now.Add(5 * time.Second)
	if got := helper.GetRampedValue(); got == nil || *got != 500 {
		t.Fatalf("timed ramp end = %v", got)
	}
}

func TestControlLimitRampHelperSkipsActiveToActiveWhenNotRamping(t *testing.T) {
	clock := fakeClock{now: time.Unix(0, 0).UTC()}
	rampRate := NewRampRateHelper()
	rampRate.OnDERNameplate(10000)
	setGradW := 100
	rampRate.SetDefaultDERControlRampRate(&setGradW)
	helper := NewControlLimitRampHelper(rampRate)
	helper.SetNowFunc(clock.Now)

	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetActive, Value: floatPtr(1000)})
	if got := helper.GetRampedValue(); got == nil || *got != 1000 {
		t.Fatalf("initial active = %v", got)
	}
	clock.now = clock.now.Add(time.Second)
	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetActive, Value: floatPtr(500)})
	if got := helper.GetRampedValue(); got == nil || *got != 500 {
		t.Fatalf("active-to-active should skip ramping, got %v", got)
	}
}

func TestControlLimitRampHelperNoneAndUndefinedTargets(t *testing.T) {
	helper := NewControlLimitRampHelper(NewRampRateHelper())
	if got := helper.GetRampedValue(); got != nil {
		t.Fatalf("initial none = %v", got)
	}
	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetNone, Value: floatPtr(123)})
	if got := helper.GetRampedValue(); got == nil || *got != 123 {
		t.Fatalf("none value = %v", got)
	}
	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetActive})
	if got := helper.GetRampedValue(); got != nil {
		t.Fatalf("undefined active target = %v", got)
	}
}

func TestControlLimitRampHelperNoLimitRampRateReturnsTargetImmediately(t *testing.T) {
	clock := fakeClock{now: time.Unix(0, 0).UTC()}
	rampRate := NewRampRateHelper()
	noLimit := 0
	rampRate.SetDefaultDERControlRampRate(&noLimit)
	helper := NewControlLimitRampHelper(rampRate)
	helper.SetNowFunc(clock.Now)

	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetDefault, Value: floatPtr(1000)})
	if got := helper.GetRampedValue(); got == nil || *got != 1000 {
		t.Fatalf("initial value = %v", got)
	}
	clock.now = clock.now.Add(time.Second)
	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetActive, Value: floatPtr(500)})
	if got := helper.GetRampedValue(); got == nil || *got != 500 {
		t.Fatalf("no-limit value = %v", got)
	}
}

func TestControlLimitRampHelperReversesFromCurrentRampedValue(t *testing.T) {
	clock := fakeClock{now: time.Unix(0, 0).UTC()}
	rampRate := NewRampRateHelper()
	rampRate.OnDERNameplate(10000)
	setGradW := 100
	rampRate.SetDefaultDERControlRampRate(&setGradW)
	helper := NewControlLimitRampHelper(rampRate)
	helper.SetNowFunc(clock.Now)

	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetDefault, Value: floatPtr(1000)})
	if got := helper.GetRampedValue(); got == nil || *got != 1000 {
		t.Fatalf("initial default = %v", got)
	}
	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetActive, Value: floatPtr(500)})
	if got := helper.GetRampedValue(); got == nil || *got != 1000 {
		t.Fatalf("ramp down start = %v", got)
	}
	clock.now = clock.now.Add(2 * time.Second)
	if got := helper.GetRampedValue(); got == nil || *got != 800 {
		t.Fatalf("ramp down during = %v", got)
	}
	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetDefault, Value: floatPtr(1000)})
	if got := helper.GetRampedValue(); got == nil || *got != 800 {
		t.Fatalf("reverse start should use current ramped value = %v", got)
	}
	clock.now = clock.now.Add(time.Second)
	if got := helper.GetRampedValue(); got == nil || *got != 900 {
		t.Fatalf("reverse during = %v", got)
	}
}

func TestControlLimitRampHelperUsesValueSemanticsForPointers(t *testing.T) {
	helper := NewControlLimitRampHelper(NewRampRateHelper())
	targetValue := 1000.0
	helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetDefault, Value: &targetValue})
	targetValue = 1
	got := helper.GetRampedValue()
	if got == nil || *got != 1000 {
		t.Fatalf("target was mutated through caller pointer: %v", got)
	}
	*got = 2
	got = helper.GetRampedValue()
	if got == nil || *got != 1000 {
		t.Fatalf("cached value was mutated through return pointer: %v", got)
	}
}

func TestStateOwnsRampRuntimeHelpers(t *testing.T) {
	state := NewState()
	rampRate := state.RampRateHelper
	exportRamp := state.RampHelper(ControlTypeOpModExpLimW)
	if rampRate == nil || exportRamp == nil {
		t.Fatalf("missing ramp helpers")
	}
	state.ResetDiscoveryData()
	state.EnsureRuntimeState()
	if state.RampRateHelper != rampRate {
		t.Fatal("ResetDiscoveryData replaced ramp rate helper")
	}
	if state.RampHelper(ControlTypeOpModExpLimW) != exportRamp {
		t.Fatal("ResetDiscoveryData replaced control ramp helper")
	}
}

func TestRampTmsToSeconds(t *testing.T) {
	if got := RampTmsToSeconds(125); got != 1.25 {
		t.Fatalf("RampTmsToSeconds = %f", got)
	}
}

type fakeClock struct {
	now time.Time
}

func (f *fakeClock) Now() time.Time {
	return f.now
}

func floatPtr(value float64) *float64 {
	return &value
}

func almostEqual(a float64, b float64) bool {
	return math.Abs(a-b) < 0.0000001
}
