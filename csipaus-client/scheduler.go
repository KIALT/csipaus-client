package csipaus

import (
	"crypto/rand"
	"math/big"
	"sort"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

type ProgramControls struct {
	Program  models.DERProgram
	Controls []models.DERControl
}

type ProgramDefaultControl struct {
	Program        models.DERProgram
	DefaultControl models.DefaultDERControl
}

type ActiveControl struct {
	Program models.DERProgram
	Control models.DERControl
}

type ControlType string

const (
	ControlTypeOpModExpLimW  ControlType = "opModExpLimW"
	ControlTypeOpModImpLimW  ControlType = "opModImpLimW"
	ControlTypeOpModGenLimW  ControlType = "opModGenLimW"
	ControlTypeOpModLoadLimW ControlType = "opModLoadLimW"
	ControlTypeOpModConnect  ControlType = "opModConnect"
	ControlTypeOpModEnergize ControlType = "opModEnergize"
)

type ControlSchedule struct {
	Program                 models.DERProgram
	Control                 models.DERControl
	MRID                    string
	DERControlBase          models.DERControlBase
	ResponseRequired        models.ResponseRequired
	ReplyToHref             string
	StartInclusive          time.Time
	EndExclusive            time.Time
	RandomizeStart          *int
	RandomizeDuration       *int
	EffectiveStartInclusive time.Time
	EffectiveEndExclusive   time.Time
}

type ControlSchedulerState struct {
	SupersededMRIDs *CappedStringSet
	SeenMRIDs       *CappedStringSet
	ActiveSchedule  *ControlSchedule
}

type ControlResponseEvent struct {
	MRID                  string
	ReplyToHref           string
	ResponseRequired      models.ResponseRequired
	Status                models.ResponseStatus
	Control               models.DERControl
	EffectiveEndExclusive *time.Time
}

type ControlSchedulerHooks struct {
	OnSuperseded func(superseded models.DERControl, superseding models.DERControl)
	OnResponse   func(event ControlResponseEvent)
	OnStarted    func(schedule ControlSchedule)
	OnCompleted  func(schedule ControlSchedule)
	OnChanged    func(previous ControlSchedule, next *ControlSchedule)
}

type RandomIntFunc func(minInclusive int, maxInclusive int) int

type RandomizationOptions struct {
	ActiveSchedule *ControlSchedule
	RandomInt      RandomIntFunc
}

type CappedStringSet struct {
	limit int
	order []string
	items map[string]struct{}
}

func NewControlSchedulerState() *ControlSchedulerState {
	return &ControlSchedulerState{
		SupersededMRIDs: NewCappedStringSet(1000),
		SeenMRIDs:       NewCappedStringSet(1000),
	}
}

func NewCappedStringSet(limit int) *CappedStringSet {
	if limit <= 0 {
		limit = 1
	}
	return &CappedStringSet{limit: limit, items: map[string]struct{}{}}
}

func (s *CappedStringSet) Add(value string) bool {
	if value == "" {
		return false
	}
	if _, ok := s.items[value]; ok {
		return false
	}
	if len(s.order) == s.limit {
		oldest := s.order[0]
		delete(s.items, oldest)
		copy(s.order, s.order[1:])
		s.order[len(s.order)-1] = value
	} else {
		s.order = append(s.order, value)
	}
	s.items[value] = struct{}{}
	return true
}

func (s *CappedStringSet) Contains(value string) bool {
	if s == nil {
		return false
	}
	_, ok := s.items[value]
	return ok
}

func (s *CappedStringSet) Values() []string {
	if s == nil {
		return nil
	}
	out := make([]string, len(s.order))
	copy(out, s.order)
	return out
}

func ActiveScheduledControls(now time.Time, programControls []ProgramControls) []ActiveControl {
	active := make([]ActiveControl, 0)
	for _, group := range programControls {
		for _, control := range group.Controls {
			if control.CancelledOrSuperseded() || !control.ActiveAt(now) {
				continue
			}
			active = append(active, ActiveControl{Program: group.Program, Control: control})
		}
	}
	sortActiveControls(active)
	return active
}

func ResolveActiveLimits(now time.Time, programControls []ProgramControls, defaults []ProgramDefaultControl) ActiveLimits {
	return ResolveActiveLimitsWithFixedDefault(now, programControls, defaults, FixedDefaultLimits{})
}

func ResolveActiveLimitsWithFixedDefault(now time.Time, programControls []ProgramControls, defaults []ProgramDefaultControl, fixedDefault FixedDefaultLimits) ActiveLimits {
	active := ActiveScheduledControls(now, programControls)
	sortDefaultControls(defaults)
	var out ActiveLimits
	if control := firstNumericControl(active, func(base models.DERControlBase) *models.ActivePower { return base.OpModExpLimW }); control != nil {
		out.OpModExpLimW = numericLimit(LimitSourceActive, control)
	} else {
		out.OpModExpLimW = numericLimit(LimitSourceDefault, firstDefaultNumeric(defaults, func(base models.DERControlBase) *models.ActivePower { return base.OpModExpLimW }))
		if out.OpModExpLimW == nil {
			out.OpModExpLimW = fixedDefaultNumericLimit(fixedDefault.ExportLimitWatts)
		}
	}
	if control := firstNumericControl(active, func(base models.DERControlBase) *models.ActivePower { return base.OpModImpLimW }); control != nil {
		out.OpModImpLimW = numericLimit(LimitSourceActive, control)
	} else {
		out.OpModImpLimW = numericLimit(LimitSourceDefault, firstDefaultNumeric(defaults, func(base models.DERControlBase) *models.ActivePower { return base.OpModImpLimW }))
		if out.OpModImpLimW == nil {
			out.OpModImpLimW = fixedDefaultNumericLimit(fixedDefault.ImportLimitWatts)
		}
	}
	if control := firstNumericControl(active, func(base models.DERControlBase) *models.ActivePower { return base.OpModGenLimW }); control != nil {
		out.OpModGenLimW = numericLimit(LimitSourceActive, control)
	} else {
		out.OpModGenLimW = numericLimit(LimitSourceDefault, firstDefaultNumeric(defaults, func(base models.DERControlBase) *models.ActivePower { return base.OpModGenLimW }))
	}
	if control := firstNumericControl(active, func(base models.DERControlBase) *models.ActivePower { return base.OpModLoadLimW }); control != nil {
		out.OpModLoadLimW = numericLimit(LimitSourceActive, control)
	} else {
		out.OpModLoadLimW = numericLimit(LimitSourceDefault, firstDefaultNumeric(defaults, func(base models.DERControlBase) *models.ActivePower { return base.OpModLoadLimW }))
	}
	if control := firstBoolControl(active, func(base models.DERControlBase) *bool { return base.OpModConnect }); control != nil {
		out.OpModConnect = boolLimit(LimitSourceActive, control)
	} else {
		out.OpModConnect = boolLimit(LimitSourceDefault, firstDefaultBool(defaults, func(base models.DERControlBase) *bool { return base.OpModConnect }))
	}
	if control := firstBoolControl(active, func(base models.DERControlBase) *bool { return base.OpModEnergize }); control != nil {
		out.OpModEnergize = boolLimit(LimitSourceActive, control)
	} else {
		out.OpModEnergize = boolLimit(LimitSourceDefault, firstDefaultBool(defaults, func(base models.DERControlBase) *bool { return base.OpModEnergize }))
	}
	return out
}

func GenerateControlSchedule(programControls []ProgramControls, state *ControlSchedulerState, hooks ControlSchedulerHooks) []ControlSchedule {
	return generateControlSchedule(programControls, state, hooks, nil)
}

func GenerateControlScheduleForType(controlType ControlType, programControls []ProgramControls, state *ControlSchedulerState, hooks ControlSchedulerHooks) []ControlSchedule {
	return generateControlSchedule(programControls, state, hooks, func(control models.DERControl) bool {
		return controlHasType(control.DERControlBase, controlType)
	})
}

func ProcessControlUpdates(previous []ProgramControls, current []ProgramControls, now time.Time, state *ControlSchedulerState, hooks ControlSchedulerHooks) []ProgramControls {
	if state == nil {
		state = NewControlSchedulerState()
	}
	if state.SupersededMRIDs == nil {
		state.SupersededMRIDs = NewCappedStringSet(1000)
	}
	if state.SeenMRIDs == nil {
		state.SeenMRIDs = NewCappedStringSet(1000)
	}
	for _, group := range current {
		for _, control := range group.Controls {
			if hooks.OnResponse != nil {
				hooks.OnResponse(controlResponseEvent(control, models.ResponseStatusEventReceived))
			}
			switch control.EventStatus.CurrentStatus {
			case models.CurrentStatusCancelled, models.CurrentStatusCancelledWithRandomization:
				if hooks.OnResponse != nil {
					hooks.OnResponse(controlResponseEvent(control, models.ResponseStatusEventCancelled))
				}
			case models.CurrentStatusSuperseded:
				if hooks.OnResponse != nil {
					hooks.OnResponse(controlResponseEvent(control, models.ResponseStatusEventSuperseded))
				}
			}
		}
	}
	return MergeProgramControls(previous, current, now)
}

func generateControlSchedule(programControls []ProgramControls, state *ControlSchedulerState, hooks ControlSchedulerHooks, include func(models.DERControl) bool) []ControlSchedule {
	if state == nil {
		state = NewControlSchedulerState()
	}
	if state.SupersededMRIDs == nil {
		state.SupersededMRIDs = NewCappedStringSet(1000)
	}
	controls := flattenSchedulableControls(programControls)
	if include != nil {
		controls = filterSchedulableControls(controls, include)
	}
	datetimes := sortedUniqueDatetimes(controls)
	if len(datetimes) < 2 {
		return nil
	}

	chunks := make([]ControlSchedule, 0)
	supersededResponsesSent := map[string]struct{}{}
	for i := 0; i < len(datetimes)-1; i++ {
		start := datetimes[i]
		end := datetimes[i+1]
		if !end.After(start) {
			continue
		}
		emitActiveSupersededResponses(start, controls, state.SupersededMRIDs, hooks, supersededResponsesSent)
		active := controlsActiveAt(start, controls, state.SupersededMRIDs)
		if len(active) == 0 {
			continue
		}
		sortSchedulableControls(active)
		winner := active[0]
		for _, loser := range active[1:] {
			if state.SupersededMRIDs.Add(loser.Control.MRID) {
				if hooks.OnSuperseded != nil {
					hooks.OnSuperseded(loser.Control, winner.Control)
				}
			}
			emitSupersededResponse(loser.Control, hooks, supersededResponsesSent)
		}
		if state.SupersededMRIDs.Contains(winner.Control.MRID) {
			continue
		}
		chunks = append(chunks, newControlSchedule(winner, start, end))
	}
	return joinControlSchedules(chunks)
}

func ApplyRandomizationToControlSchedule(schedules []ControlSchedule, opts RandomizationOptions) []ControlSchedule {
	randomInt := opts.RandomInt
	if randomInt == nil {
		randomInt = secureRandomInt
	}
	out := make([]ControlSchedule, 0, len(schedules))
	activePreserved := false
	for _, schedule := range schedules {
		if opts.ActiveSchedule != nil && !activePreserved && schedule.MRID == opts.ActiveSchedule.MRID {
			activePreserved = true
			preserved := schedule
			preserved.EffectiveStartInclusive = opts.ActiveSchedule.EffectiveStartInclusive
			if !schedule.EndExclusive.Equal(opts.ActiveSchedule.EndExclusive) && schedule.EndExclusive.Before(opts.ActiveSchedule.EffectiveEndExclusive) {
				preserved.EffectiveEndExclusive = schedule.EndExclusive
			} else {
				preserved.EffectiveEndExclusive = opts.ActiveSchedule.EffectiveEndExclusive
			}
			out = append(out, preserved)
			continue
		}

		effectiveStart := ApplyRandomizationToTime(schedule.StartInclusive, schedule.RandomizeStart, randomInt)
		if len(out) > 0 {
			last := &out[len(out)-1]
			successive := last.EndExclusive.Equal(schedule.StartInclusive)
			lastEndRandomized := !last.EndExclusive.Equal(last.EffectiveEndExclusive)
			if successive {
				if lastEndRandomized {
					effectiveStart = last.EffectiveEndExclusive
				} else {
					last.EffectiveEndExclusive = effectiveStart
				}
			}
			if effectiveStart.Before(last.EffectiveEndExclusive) {
				effectiveStart = last.EffectiveEndExclusive
			}
		}
		schedule.EffectiveStartInclusive = effectiveStart
		schedule.EffectiveEndExclusive = ApplyRandomizationToTime(schedule.EndExclusive, schedule.RandomizeDuration, randomInt)
		out = append(out, schedule)
	}
	return out
}

func ApplyRandomizationToTime(value time.Time, randomizationSeconds *int, randomInt RandomIntFunc) time.Time {
	if randomizationSeconds == nil || *randomizationSeconds == 0 {
		return value
	}
	minValue := minInt(*randomizationSeconds, 0)
	maxValue := maxInt(*randomizationSeconds, 0)
	offset := randomInt(minValue, maxValue)
	return value.Add(time.Duration(offset) * time.Second)
}

func UpdateActiveSchedule(now time.Time, schedules []ControlSchedule, state *ControlSchedulerState, hooks ControlSchedulerHooks) (*ControlSchedule, error) {
	if state == nil {
		state = NewControlSchedulerState()
	}
	next, err := FindActiveControlSchedule(now, schedules)
	if err != nil {
		return nil, err
	}
	previous := state.ActiveSchedule
	if sameActiveSchedule(previous, next) {
		return previous, nil
	}
	state.ActiveSchedule = next
	if previous != nil {
		if !previous.EffectiveEndExclusive.After(now) {
			if hooks.OnCompleted != nil {
				hooks.OnCompleted(*previous)
			}
			if hooks.OnResponse != nil {
				hooks.OnResponse(ControlResponseEvent{
					MRID:             previous.MRID,
					ReplyToHref:      previous.ReplyToHref,
					ResponseRequired: previous.ResponseRequired,
					Status:           models.ResponseStatusEventCompleted,
					Control:          previous.Control,
				})
			}
		} else if hooks.OnChanged != nil {
			hooks.OnChanged(*previous, next)
		}
	}
	if next != nil && hooks.OnStarted != nil {
		hooks.OnStarted(*next)
	}
	if next != nil && hooks.OnResponse != nil {
		hooks.OnResponse(ControlResponseEvent{
			MRID:                  next.MRID,
			ReplyToHref:           next.ReplyToHref,
			ResponseRequired:      next.ResponseRequired,
			Status:                models.ResponseStatusEventStarted,
			Control:               next.Control,
			EffectiveEndExclusive: &next.EffectiveEndExclusive,
		})
	}
	return next, nil
}

func FindActiveControlSchedule(now time.Time, schedules []ControlSchedule) (*ControlSchedule, error) {
	var active *ControlSchedule
	for i := range schedules {
		schedule := schedules[i]
		if !now.Before(schedule.EffectiveStartInclusive) && now.Before(schedule.EffectiveEndExclusive) {
			if active != nil {
				return nil, ErrMultipleActiveSchedules
			}
			active = &schedule
		}
	}
	return active, nil
}

func MergeProgramControls(previous []ProgramControls, current []ProgramControls, now time.Time) []ProgramControls {
	mergedByProgram := map[string]*ProgramControls{}
	order := make([]string, 0)
	add := func(program models.DERProgram, control models.DERControl) {
		key := program.MRID
		if key == "" {
			key = program.Href
		}
		group := mergedByProgram[key]
		if group == nil {
			group = &ProgramControls{Program: program}
			mergedByProgram[key] = group
			order = append(order, key)
		}
		group.Controls = append(group.Controls, control)
	}
	currentKeys := map[string]struct{}{}
	for _, group := range current {
		for _, control := range group.Controls {
			currentKeys[programControlKey(group.Program, control)] = struct{}{}
			add(group.Program, control)
		}
	}
	for _, group := range previous {
		for _, control := range group.Controls {
			if _, ok := currentKeys[programControlKey(group.Program, control)]; ok {
				continue
			}
			if control.End().After(now) {
				add(group.Program, control)
			}
		}
	}
	out := make([]ProgramControls, 0, len(order))
	for _, key := range order {
		out = append(out, *mergedByProgram[key])
	}
	return out
}

func sortActiveControls(active []ActiveControl) {
	sort.SliceStable(active, func(i, j int) bool {
		a := active[i]
		b := active[j]
		if a.Program.Primacy != b.Program.Primacy {
			return a.Program.Primacy < b.Program.Primacy
		}
		return a.Control.CreationTime.After(b.Control.CreationTime)
	})
}

func firstNumericControl(active []ActiveControl, pick func(models.DERControlBase) *models.ActivePower) *models.ActivePower {
	for _, item := range active {
		if value := pick(item.Control.DERControlBase); value != nil {
			return value
		}
	}
	return nil
}

func firstBoolControl(active []ActiveControl, pick func(models.DERControlBase) *bool) *bool {
	for _, item := range active {
		if value := pick(item.Control.DERControlBase); value != nil {
			return value
		}
	}
	return nil
}

func sortDefaultControls(defaults []ProgramDefaultControl) {
	sort.SliceStable(defaults, func(i, j int) bool {
		return defaults[i].Program.Primacy < defaults[j].Program.Primacy
	})
}

func firstDefaultNumeric(defaults []ProgramDefaultControl, pick func(models.DERControlBase) *models.ActivePower) *models.ActivePower {
	for _, item := range defaults {
		if value := pick(item.DefaultControl.DERControlBase); value != nil {
			return value
		}
	}
	return nil
}

func firstDefaultBool(defaults []ProgramDefaultControl, pick func(models.DERControlBase) *bool) *bool {
	for _, item := range defaults {
		if value := pick(item.DefaultControl.DERControlBase); value != nil {
			return value
		}
	}
	return nil
}

type schedulableControl struct {
	Program models.DERProgram
	Control models.DERControl
}

func flattenSchedulableControls(programControls []ProgramControls) []schedulableControl {
	controls := make([]schedulableControl, 0)
	for _, group := range programControls {
		for _, control := range group.Controls {
			if control.CancelledOrSuperseded() || !control.End().After(control.Interval.Start) {
				continue
			}
			controls = append(controls, schedulableControl{Program: group.Program, Control: control})
		}
	}
	return controls
}

func filterSchedulableControls(controls []schedulableControl, include func(models.DERControl) bool) []schedulableControl {
	filtered := make([]schedulableControl, 0, len(controls))
	for _, item := range controls {
		if include(item.Control) {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func emitActiveSupersededResponses(now time.Time, controls []schedulableControl, superseded *CappedStringSet, hooks ControlSchedulerHooks, sent map[string]struct{}) {
	if hooks.OnResponse == nil {
		return
	}
	for _, item := range controls {
		if superseded.Contains(item.Control.MRID) && controlActiveAt(now, item.Control) {
			emitSupersededResponse(item.Control, hooks, sent)
		}
	}
}

func emitSupersededResponse(control models.DERControl, hooks ControlSchedulerHooks, sent map[string]struct{}) {
	if hooks.OnResponse == nil {
		return
	}
	if _, ok := sent[control.MRID]; ok {
		return
	}
	sent[control.MRID] = struct{}{}
	hooks.OnResponse(controlResponseEvent(control, models.ResponseStatusEventSuperseded))
}

func controlHasType(base models.DERControlBase, controlType ControlType) bool {
	switch controlType {
	case ControlTypeOpModExpLimW:
		return base.OpModExpLimW != nil
	case ControlTypeOpModImpLimW:
		return base.OpModImpLimW != nil
	case ControlTypeOpModGenLimW:
		return base.OpModGenLimW != nil
	case ControlTypeOpModLoadLimW:
		return base.OpModLoadLimW != nil
	case ControlTypeOpModConnect:
		return base.OpModConnect != nil
	case ControlTypeOpModEnergize:
		return base.OpModEnergize != nil
	default:
		return false
	}
}

func controlResponseEvent(control models.DERControl, status models.ResponseStatus) ControlResponseEvent {
	return ControlResponseEvent{
		MRID:             control.MRID,
		ReplyToHref:      control.ReplyToHref,
		ResponseRequired: control.ResponseRequired,
		Status:           status,
		Control:          control,
	}
}

func sortedUniqueDatetimes(controls []schedulableControl) []time.Time {
	seen := map[int64]time.Time{}
	for _, item := range controls {
		seen[item.Control.Interval.Start.UnixNano()] = item.Control.Interval.Start
		seen[item.Control.End().UnixNano()] = item.Control.End()
	}
	out := make([]time.Time, 0, len(seen))
	for _, value := range seen {
		out = append(out, value)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

func controlsActiveAt(now time.Time, controls []schedulableControl, superseded *CappedStringSet) []schedulableControl {
	active := make([]schedulableControl, 0)
	for _, item := range controls {
		if superseded.Contains(item.Control.MRID) {
			continue
		}
		if controlActiveAt(now, item.Control) {
			active = append(active, item)
		}
	}
	return active
}

func controlActiveAt(now time.Time, control models.DERControl) bool {
	return !now.Before(control.Interval.Start) && now.Before(control.End())
}

func sortSchedulableControls(controls []schedulableControl) {
	sort.SliceStable(controls, func(i, j int) bool {
		a := controls[i]
		b := controls[j]
		if a.Program.Primacy != b.Program.Primacy {
			return a.Program.Primacy < b.Program.Primacy
		}
		return a.Control.CreationTime.After(b.Control.CreationTime)
	})
}

func newControlSchedule(item schedulableControl, start time.Time, end time.Time) ControlSchedule {
	return ControlSchedule{
		Program:                 item.Program,
		Control:                 item.Control,
		MRID:                    item.Control.MRID,
		DERControlBase:          item.Control.DERControlBase,
		ResponseRequired:        item.Control.ResponseRequired,
		ReplyToHref:             item.Control.ReplyToHref,
		StartInclusive:          start,
		EndExclusive:            end,
		RandomizeStart:          item.Control.RandomizeStart,
		RandomizeDuration:       item.Control.RandomizeDuration,
		EffectiveStartInclusive: start,
		EffectiveEndExclusive:   end,
	}
}

func joinControlSchedules(chunks []ControlSchedule) []ControlSchedule {
	joined := make([]ControlSchedule, 0, len(chunks))
	for _, schedule := range chunks {
		if len(joined) == 0 {
			joined = append(joined, schedule)
			continue
		}
		last := &joined[len(joined)-1]
		if last.MRID == schedule.MRID && last.EndExclusive.Equal(schedule.StartInclusive) {
			last.EndExclusive = schedule.EndExclusive
			last.EffectiveEndExclusive = schedule.EffectiveEndExclusive
			continue
		}
		joined = append(joined, schedule)
	}
	return joined
}

func cloneControlSchedules(schedules []ControlSchedule) []ControlSchedule {
	if len(schedules) == 0 {
		return nil
	}
	out := make([]ControlSchedule, len(schedules))
	copy(out, schedules)
	return out
}

func sameActiveSchedule(a *ControlSchedule, b *ControlSchedule) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.MRID == b.MRID
}

func programControlKey(program models.DERProgram, control models.DERControl) string {
	programKey := program.MRID
	if programKey == "" {
		programKey = program.Href
	}
	return programKey + "\x00" + control.MRID
}

func secureRandomInt(minInclusive int, maxInclusive int) int {
	if maxInclusive <= minInclusive {
		return minInclusive
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(maxInclusive-minInclusive+1)))
	if err != nil {
		return minInclusive
	}
	return minInclusive + int(n.Int64())
}

func minInt(a int, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a int, b int) int {
	if a > b {
		return a
	}
	return b
}
