package csipaus

import (
	"context"
	"math"
	"time"
)

var controlProcessingTypes = []ControlType{
	ControlTypeOpModExpLimW,
	ControlTypeOpModImpLimW,
	ControlTypeOpModGenLimW,
	ControlTypeOpModLoadLimW,
	ControlTypeOpModConnect,
	ControlTypeOpModEnergize,
}

type ControlProcessingOptions struct {
	Now                        time.Time
	ProgramControls            []ProgramControls
	FixedDefaultLimits         FixedDefaultLimits
	RandomInt                  RandomIntFunc
	ResponseRetryDelay         time.Duration
	ResponseRetryUntilDeadline bool
	Hooks                      ControlSchedulerHooks
}

type ControlProcessingResult struct {
	ProgramControls        []ProgramControls
	SchedulesByControlType map[ControlType][]ControlSchedule
	ActiveByControlType    map[ControlType]*ControlSchedule
	Limits                 ActiveLimits
	RampedLimits           ActiveLimits
	ActiveLimitSnapshot    ActiveControlLimitSnapshot
	ResponseErrors         []ControlResponseError
}

type ControlResponseError struct {
	Event ControlResponseEvent
	Err   error
}

func ProcessStateControls(ctx context.Context, client *Client, state *State, opts ControlProcessingOptions) (*ControlProcessingResult, error) {
	if state == nil {
		state = NewState()
	} else {
		state.EnsureRuntimeState()
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	current := opts.ProgramControls
	if current == nil {
		current = state.ProgramControls()
	}

	result := &ControlProcessingResult{
		SchedulesByControlType: map[ControlType][]ControlSchedule{},
		ActiveByControlType:    map[ControlType]*ControlSchedule{},
	}
	hooks := composeControlProcessingHooks(state.ControlResponseOutbox, opts.Hooks)

	state.LatestProgramControls = ProcessControlUpdates(state.LatestProgramControls, current, now, state.ControlUpdateSchedulerState(), hooks)
	result.ProgramControls = state.LatestProgramControls

	for _, controlType := range controlProcessingTypes {
		schedulerState := state.SchedulerState(controlType)
		schedules := GenerateControlScheduleForType(controlType, result.ProgramControls, schedulerState, hooks)
		schedules = ApplyRandomizationToControlSchedule(schedules, RandomizationOptions{
			ActiveSchedule: schedulerState.ActiveSchedule,
			RandomInt:      opts.RandomInt,
		})
		active, err := UpdateActiveSchedule(now, schedules, schedulerState, hooks)
		if err != nil {
			return result, err
		}
		result.SchedulesByControlType[controlType] = schedules
		state.SetControlSchedules(controlType, schedules)
		result.ActiveByControlType[controlType] = active
	}

	result.Limits = ResolveActiveLimitsFromSchedules(result.ActiveByControlType, state.Defaults, opts.FixedDefaultLimits)
	result.RampedLimits = state.ApplyRampTargetsAt(result.Limits, result.ActiveByControlType, now)
	result.ActiveLimitSnapshot = NewActiveControlLimitSnapshot(result.RampedLimits)
	if client != nil {
		result.ResponseErrors = append(result.ResponseErrors, state.ControlResponseOutbox.DrainDue(ctx, state.DERControlResponder(client), now, opts.ResponseRetryDelay, opts.ResponseRetryUntilDeadline)...)
	}
	return result, nil
}

func composeControlProcessingHooks(outbox *ControlResponseOutbox, hooks ControlSchedulerHooks) ControlSchedulerHooks {
	userOnResponse := hooks.OnResponse
	hooks.OnResponse = func(event ControlResponseEvent) {
		if outbox != nil {
			outbox.Enqueue(event)
		}
		if userOnResponse != nil {
			userOnResponse(event)
		}
	}
	return hooks
}

func ResolveActiveLimitsFromSchedules(active map[ControlType]*ControlSchedule, defaults []ProgramDefaultControl, fixedDefault FixedDefaultLimits) ActiveLimits {
	limits := ResolveActiveLimitsWithFixedDefault(time.Time{}, nil, defaults, fixedDefault)
	if schedule := active[ControlTypeOpModExpLimW]; schedule != nil && schedule.DERControlBase.OpModExpLimW != nil {
		limits.OpModExpLimW = numericLimit(LimitSourceActive, schedule.DERControlBase.OpModExpLimW)
	}
	if schedule := active[ControlTypeOpModImpLimW]; schedule != nil && schedule.DERControlBase.OpModImpLimW != nil {
		limits.OpModImpLimW = numericLimit(LimitSourceActive, schedule.DERControlBase.OpModImpLimW)
	}
	if schedule := active[ControlTypeOpModGenLimW]; schedule != nil && schedule.DERControlBase.OpModGenLimW != nil {
		limits.OpModGenLimW = numericLimit(LimitSourceActive, schedule.DERControlBase.OpModGenLimW)
	}
	if schedule := active[ControlTypeOpModLoadLimW]; schedule != nil && schedule.DERControlBase.OpModLoadLimW != nil {
		limits.OpModLoadLimW = numericLimit(LimitSourceActive, schedule.DERControlBase.OpModLoadLimW)
	}
	if schedule := active[ControlTypeOpModConnect]; schedule != nil && schedule.DERControlBase.OpModConnect != nil {
		limits.OpModConnect = boolLimit(LimitSourceActive, schedule.DERControlBase.OpModConnect)
	}
	if schedule := active[ControlTypeOpModEnergize]; schedule != nil && schedule.DERControlBase.OpModEnergize != nil {
		limits.OpModEnergize = boolLimit(LimitSourceActive, schedule.DERControlBase.OpModEnergize)
	}
	return limits
}

func (s *State) ApplyRampTargets(limits ActiveLimits, active map[ControlType]*ControlSchedule) ActiveLimits {
	return s.ApplyRampTargetsAt(limits, active, time.Now())
}

func (s *State) ApplyRampTargetsAt(limits ActiveLimits, active map[ControlType]*ControlSchedule, now time.Time) ActiveLimits {
	if s == nil {
		return limits
	}
	s.EnsureRuntimeState()
	s.setRampNowFunc(now)
	out := cloneActiveLimits(limits)
	out.OpModExpLimW = s.applyNumericRamp(ControlTypeOpModExpLimW, limits.OpModExpLimW, active)
	out.OpModImpLimW = s.applyNumericRamp(ControlTypeOpModImpLimW, limits.OpModImpLimW, active)
	out.OpModGenLimW = s.applyNumericRamp(ControlTypeOpModGenLimW, limits.OpModGenLimW, active)
	out.OpModLoadLimW = s.applyNumericRamp(ControlTypeOpModLoadLimW, limits.OpModLoadLimW, active)
	return out
}

func (s *State) setRampNowFunc(now time.Time) {
	for _, helper := range s.RampByControlType {
		if helper != nil {
			helper.SetNowFunc(func() time.Time { return now })
		}
	}
}

func (s *State) applyNumericRamp(controlType ControlType, limit *NumericLimit, active map[ControlType]*ControlSchedule) *NumericLimit {
	helper := s.RampHelper(controlType)
	if limit == nil {
		helper.UpdateTarget(ControlLimitRampTarget{Type: ControlLimitRampTargetNone})
		return nil
	}
	targetType := ControlLimitRampTargetDefault
	var rampTimeSeconds *float64
	if limit.Source == LimitSourceActive {
		targetType = ControlLimitRampTargetActive
		if schedule := active[controlType]; schedule != nil && schedule.DERControlBase.RampTms != nil {
			value := RampTmsToSeconds(*schedule.DERControlBase.RampTms)
			rampTimeSeconds = &value
		}
	}
	value := limit.Watts
	helper.UpdateTarget(ControlLimitRampTarget{
		Type:            targetType,
		Value:           &value,
		RampTimeSeconds: rampTimeSeconds,
	})
	ramped := helper.GetRampedValue()
	if ramped == nil {
		return nil
	}
	out := *limit
	out.Multiplier = 0
	out.Value = int64(math.Round(*ramped))
	out.Watts = *ramped
	return &out
}

func cloneActiveLimits(limits ActiveLimits) ActiveLimits {
	return ActiveLimits{
		OpModExpLimW:  cloneNumericLimit(limits.OpModExpLimW),
		OpModImpLimW:  cloneNumericLimit(limits.OpModImpLimW),
		OpModGenLimW:  cloneNumericLimit(limits.OpModGenLimW),
		OpModLoadLimW: cloneNumericLimit(limits.OpModLoadLimW),
		OpModConnect:  cloneBoolLimit(limits.OpModConnect),
		OpModEnergize: cloneBoolLimit(limits.OpModEnergize),
	}
}

func cloneNumericLimit(limit *NumericLimit) *NumericLimit {
	if limit == nil {
		return nil
	}
	out := *limit
	return &out
}

func cloneBoolLimit(limit *BoolLimit) *BoolLimit {
	if limit == nil {
		return nil
	}
	out := *limit
	return &out
}
