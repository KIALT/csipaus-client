package csipaus

import (
	"errors"
	"math"
	"time"
)

const defaultRampRatePercentPerSecond = 16.67 / 60

type RampRateMode string

const (
	RampRateLimited RampRateMode = "limited"
	RampRateNoLimit RampRateMode = "noLimit"
)

type RampRateHelper struct {
	defaultRampRateMode     RampRateMode
	defaultPercentPerSecond float64
	totalNameplateWatts     *float64
}

type MaxChangeWatts struct {
	Type           RampRateMode
	WattsPerSecond float64
}

func NewRampRateHelper() *RampRateHelper {
	return &RampRateHelper{
		defaultRampRateMode:     RampRateLimited,
		defaultPercentPerSecond: defaultRampRatePercentPerSecond,
	}
}

func (r *RampRateHelper) SetDefaultDERControlRampRate(setGradW *int) {
	if r == nil {
		return
	}
	if setGradW == nil {
		r.defaultRampRateMode = RampRateLimited
		r.defaultPercentPerSecond = defaultRampRatePercentPerSecond
		return
	}
	if *setGradW == 0 {
		r.defaultRampRateMode = RampRateNoLimit
		r.defaultPercentPerSecond = 0
		return
	}
	r.defaultRampRateMode = RampRateLimited
	r.defaultPercentPerSecond = float64(*setGradW) / 100
}

func (s *State) ApplyDefaultControlRampRate() {
	applyDefaultControlRampRate(s)
}

func applyDefaultControlRampRate(state *State) {
	if state == nil {
		return
	}
	state.EnsureRuntimeState()
	defaults := append([]ProgramDefaultControl(nil), state.Defaults...)
	sortDefaultControls(defaults)
	var rampRate *int
	if len(defaults) > 0 {
		defaultControl := defaults[0].DefaultControl
		rampRate = defaultControl.SetGradW
		if rampRate == nil {
			rampRate = defaultControl.SetSoftGradW
		}
	}
	state.RampRateHelper.SetDefaultDERControlRampRate(rampRate)
}

func (r *RampRateHelper) GetDERSettingsSetGradW() int {
	if r == nil {
		return int(math.Round(defaultRampRatePercentPerSecond * 100))
	}
	if r.defaultRampRateMode == RampRateNoLimit {
		return 0
	}
	return int(math.Round(r.defaultPercentPerSecond * 100))
}

func (r *RampRateHelper) OnDERNameplate(maxW float64) {
	if r == nil {
		return
	}
	r.totalNameplateWatts = &maxW
}

func (r *RampRateHelper) GetMaxChangeWatts() MaxChangeWatts {
	if r == nil || r.defaultRampRateMode == RampRateNoLimit || r.totalNameplateWatts == nil || *r.totalNameplateWatts == 0 {
		return MaxChangeWatts{Type: RampRateNoLimit}
	}
	return MaxChangeWatts{
		Type:           RampRateLimited,
		WattsPerSecond: *r.totalNameplateWatts * (r.defaultPercentPerSecond / 100),
	}
}

type ControlLimitRampTargetType string

const (
	ControlLimitRampTargetActive  ControlLimitRampTargetType = "active"
	ControlLimitRampTargetDefault ControlLimitRampTargetType = "default"
	ControlLimitRampTargetNone    ControlLimitRampTargetType = "none"
)

type ControlLimitRampTarget struct {
	Type            ControlLimitRampTargetType
	Value           *float64
	RampTimeSeconds *float64
}

type ControlLimitRampHelper struct {
	rampRateHelper *RampRateHelper
	now            func() time.Time
	cached         rampCachedValue
	target         rampTargetValue
}

type rampCachedValue struct {
	Type      ControlLimitRampTargetType
	Value     *float64
	Time      time.Time
	IsRamping bool
}

type rampTargetValue struct {
	Type    ControlLimitRampTargetType
	Value   *float64
	EndTime *time.Time
}

type RampingType string

const (
	RampingTypeTime    RampingType = "time"
	RampingTypeLimit   RampingType = "limit"
	RampingTypeNoLimit RampingType = "noLimit"
)

type Ramping struct {
	Type               RampingType
	EndTime            time.Time
	MaxChangePerSecond float64
}

type CalculateRampedValueOptions struct {
	LastValue     float64
	LastValueTime time.Time
	ToValue       float64
	Ramping       Ramping
	Now           time.Time
}

func NewControlLimitRampHelper(rampRateHelper *RampRateHelper) *ControlLimitRampHelper {
	if rampRateHelper == nil {
		rampRateHelper = NewRampRateHelper()
	}
	return &ControlLimitRampHelper{
		rampRateHelper: rampRateHelper,
		now:            time.Now,
		cached:         rampCachedValue{Type: ControlLimitRampTargetNone},
		target:         rampTargetValue{Type: ControlLimitRampTargetNone},
	}
}

func (h *ControlLimitRampHelper) SetNowFunc(now func() time.Time) {
	if h == nil {
		return
	}
	if now == nil {
		h.now = time.Now
		return
	}
	h.now = now
}

func (h *ControlLimitRampHelper) UpdateTarget(target ControlLimitRampTarget) {
	if h == nil {
		return
	}
	switch target.Type {
	case ControlLimitRampTargetActive, ControlLimitRampTargetDefault:
		if target.Value == nil {
			h.target = rampTargetValue{Type: ControlLimitRampTargetNone}
			return
		}
		if h.target.Type != ControlLimitRampTargetNone && sameFloatPtr(target.Value, h.target.Value) {
			return
		}
		var endTime *time.Time
		if target.RampTimeSeconds != nil && *target.RampTimeSeconds > 0 {
			value := h.now().Add(time.Duration(*target.RampTimeSeconds * float64(time.Second)))
			endTime = &value
		}
		h.target = rampTargetValue{Type: target.Type, Value: cloneFloat64(target.Value), EndTime: endTime}
	default:
		h.target = rampTargetValue{Type: ControlLimitRampTargetNone, Value: cloneFloat64(target.Value)}
	}
}

func (h *ControlLimitRampHelper) GetRampedValue() *float64 {
	if h == nil {
		return nil
	}
	now := h.now()
	value := h.nextValue(now)
	if value == nil || h.target.Type == ControlLimitRampTargetNone {
		h.cached = rampCachedValue{Type: ControlLimitRampTargetNone, Value: cloneFloat64(h.target.Value)}
		return cloneFloat64(value)
	}
	reachedTarget := sameFloatPtr(value, h.target.Value)
	h.cached = rampCachedValue{
		Type:      h.target.Type,
		Value:     cloneFloat64(value),
		Time:      now,
		IsRamping: !reachedTarget,
	}
	return cloneFloat64(value)
}

func (h *ControlLimitRampHelper) nextValue(now time.Time) *float64 {
	switch h.target.Type {
	case ControlLimitRampTargetNone:
		return cloneFloat64(h.target.Value)
	case ControlLimitRampTargetActive, ControlLimitRampTargetDefault:
		if h.target.Value == nil {
			return nil
		}
		if h.cached.Type == ControlLimitRampTargetNone || h.cached.Value == nil {
			return cloneFloat64(h.target.Value)
		}
		if h.cached.Type == ControlLimitRampTargetActive &&
			h.target.Type == ControlLimitRampTargetActive &&
			h.target.EndTime == nil &&
			!h.cached.IsRamping {
			return cloneFloat64(h.target.Value)
		}
		ramping := h.ramping()
		value, err := CalculateRampedValue(CalculateRampedValueOptions{
			LastValue:     *h.cached.Value,
			LastValueTime: h.cached.Time,
			ToValue:       *h.target.Value,
			Ramping:       ramping,
			Now:           now,
		})
		if err != nil {
			return cloneFloat64(h.target.Value)
		}
		return &value
	default:
		return cloneFloat64(h.target.Value)
	}
}

func (h *ControlLimitRampHelper) ramping() Ramping {
	if h.target.EndTime != nil {
		return Ramping{Type: RampingTypeTime, EndTime: *h.target.EndTime}
	}
	maxChange := h.rampRateHelper.GetMaxChangeWatts()
	if maxChange.Type == RampRateLimited {
		return Ramping{Type: RampingTypeLimit, MaxChangePerSecond: maxChange.WattsPerSecond}
	}
	return Ramping{Type: RampingTypeNoLimit}
}

func CalculateRampedValue(opts CalculateRampedValueOptions) (float64, error) {
	if opts.ToValue == opts.LastValue || opts.Ramping.Type == RampingTypeNoLimit {
		return opts.ToValue, nil
	}
	secondsSinceLastValue := opts.Now.Sub(opts.LastValueTime).Seconds()
	if secondsSinceLastValue < 0 {
		return 0, errors.New("lastValueTime is in the future")
	}
	if opts.Ramping.Type == RampingTypeTime {
		if !opts.Now.Before(opts.Ramping.EndTime) {
			return opts.ToValue, nil
		}
		duration := opts.Ramping.EndTime.Sub(opts.LastValueTime).Seconds()
		if duration <= 0 {
			return opts.ToValue, nil
		}
		rateOfChangePerSecond := (opts.ToValue - opts.LastValue) / duration
		return opts.LastValue + rateOfChangePerSecond*secondsSinceLastValue, nil
	}
	if opts.Ramping.Type != RampingTypeLimit {
		return opts.ToValue, nil
	}
	maxChange := opts.Ramping.MaxChangePerSecond * secondsSinceLastValue
	return cappedChange(opts.LastValue, opts.ToValue, maxChange), nil
}

func RampTmsToSeconds(rampTms int) float64 {
	return float64(rampTms) / 100
}

func cappedChange(previousValue float64, targetValue float64, maxChange float64) float64 {
	delta := targetValue - previousValue
	if delta == 0 {
		return targetValue
	}
	direction := 1.0
	if delta < 0 {
		direction = -1
	}
	limitedChange := direction * math.Min(math.Abs(delta), maxChange)
	return previousValue + limitedChange
}

func sameFloatPtr(a *float64, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func cloneFloat64(value *float64) *float64 {
	if value == nil {
		return nil
	}
	out := *value
	return &out
}
