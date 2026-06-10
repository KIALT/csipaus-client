package csipaus

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

func TestResolveActiveLimitsPriorityNewerCreationAndDefaults(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	oldLowPriority := control("old-low", 900, 300, 1, models.DERControlBase{
		OpModExpLimW: &models.ActivePower{Value: 5000},
		OpModImpLimW: &models.ActivePower{Value: 6000},
	})
	newLowPriority := control("new-low", 900, 300, 2, models.DERControlBase{
		OpModExpLimW: &models.ActivePower{Value: 3000},
	})
	highNumberPrimacy := control("high-number", 900, 300, 3, models.DERControlBase{
		OpModExpLimW: &models.ActivePower{Value: 1000},
	})
	cancelled := control("cancelled", 900, 300, 4, models.DERControlBase{
		OpModLoadLimW: &models.ActivePower{Value: 1},
	})
	cancelled.EventStatus.CurrentStatus = models.CurrentStatusCancelled
	energize := true

	limits := ResolveActiveLimits(now, []ProgramControls{
		{Program: models.DERProgram{MRID: "p1", Primacy: 1}, Controls: []models.DERControl{oldLowPriority, newLowPriority}},
		{Program: models.DERProgram{MRID: "p2", Primacy: 2}, Controls: []models.DERControl{highNumberPrimacy, cancelled}},
	}, []ProgramDefaultControl{{
		Program: models.DERProgram{MRID: "default", Primacy: 9},
		DefaultControl: models.DefaultDERControl{
			DERControlBase: models.DERControlBase{
				OpModLoadLimW: &models.ActivePower{Value: 7000},
				OpModEnergize: &energize,
			},
		},
	}})

	if limits.OpModExpLimW == nil || limits.OpModExpLimW.Value != 3000 || limits.OpModExpLimW.Source != LimitSourceActive {
		t.Fatalf("exp limit = %#v", limits.OpModExpLimW)
	}
	if limits.OpModImpLimW == nil || limits.OpModImpLimW.Value != 6000 {
		t.Fatalf("imp limit = %#v", limits.OpModImpLimW)
	}
	if limits.OpModLoadLimW == nil || limits.OpModLoadLimW.Value != 7000 || limits.OpModLoadLimW.Source != LimitSourceDefault {
		t.Fatalf("load default = %#v", limits.OpModLoadLimW)
	}
	if limits.OpModEnergize == nil || !limits.OpModEnergize.Value || limits.OpModEnergize.Source != LimitSourceDefault {
		t.Fatalf("energize default = %#v", limits.OpModEnergize)
	}
}

func TestResolveActiveLimitsDefaultsUseLowestProgramPrimacy(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	connectLowPriority := true
	connectHighPriority := false
	limits := ResolveActiveLimits(now, nil, []ProgramDefaultControl{
		{
			Program: models.DERProgram{MRID: "p100", Primacy: 100},
			DefaultControl: models.DefaultDERControl{DERControlBase: models.DERControlBase{
				OpModExpLimW: &models.ActivePower{Value: 100},
				OpModConnect: &connectLowPriority,
			}},
		},
		{
			Program: models.DERProgram{MRID: "p1", Primacy: 1},
			DefaultControl: models.DefaultDERControl{DERControlBase: models.DERControlBase{
				OpModExpLimW: &models.ActivePower{Value: 1},
				OpModConnect: &connectHighPriority,
			}},
		},
	})
	if limits.OpModExpLimW == nil || limits.OpModExpLimW.Value != 1 {
		t.Fatalf("default exp limit = %#v", limits.OpModExpLimW)
	}
	if limits.OpModConnect == nil || limits.OpModConnect.Value {
		t.Fatalf("default connect = %#v", limits.OpModConnect)
	}
}

func TestActiveScheduledControlsIgnoresSupersededAndInactive(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	active := control("active", 950, 100, 1, models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 1}})
	inactive := control("inactive", 800, 100, 2, models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 2}})
	superseded := control("superseded", 950, 100, 3, models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 3}})
	superseded.EventStatus.CurrentStatus = models.CurrentStatusSuperseded

	got := ActiveScheduledControls(now, []ProgramControls{{
		Program:  models.DERProgram{Primacy: 1},
		Controls: []models.DERControl{inactive, superseded, active},
	}})
	if len(got) != 1 || got[0].Control.MRID != "active" {
		t.Fatalf("active controls = %#v", got)
	}
}

func TestGenerateControlScheduleTable(t *testing.T) {
	base := models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 1}}
	cases := []struct {
		name             string
		programControls  []ProgramControls
		want             []scheduleWant
		wantSuperseded   []string
		preSuperseded    []string
		wantCallbackMRID []string
	}{
		{name: "no controls"},
		{
			name: "single",
			programControls: []ProgramControls{
				{Program: program("p0", 0), Controls: []models.DERControl{control("a", 10, 5, 1, base)}},
			},
			want: []scheduleWant{{mrid: "a", start: 10, end: 15}},
		},
		{
			name: "non-overlap",
			programControls: []ProgramControls{
				{Program: program("p0", 0), Controls: []models.DERControl{control("a", 10, 5, 1, base), control("b", 20, 5, 2, base)}},
			},
			want: []scheduleWant{{mrid: "a", start: 10, end: 15}, {mrid: "b", start: 20, end: 25}},
		},
		{
			name: "overlap primacy",
			programControls: []ProgramControls{
				{Program: program("p1", 1), Controls: []models.DERControl{control("a", 0, 10, 1, base)}},
				{Program: program("p0", 0), Controls: []models.DERControl{control("b", 2, 4, 1, base)}},
			},
			want:             []scheduleWant{{mrid: "a", start: 0, end: 2}, {mrid: "b", start: 2, end: 6}},
			wantSuperseded:   []string{"a"},
			wantCallbackMRID: []string{"a"},
		},
		{
			name: "same primacy creationTime",
			programControls: []ProgramControls{
				{Program: program("p0", 0), Controls: []models.DERControl{control("old", 0, 10, 1, base), control("new", 2, 4, 2, base)}},
			},
			want:             []scheduleWant{{mrid: "old", start: 0, end: 2}, {mrid: "new", start: 2, end: 6}},
			wantSuperseded:   []string{"old"},
			wantCallbackMRID: []string{"old"},
		},
		{
			name: "join same mRID",
			programControls: []ProgramControls{
				{Program: program("p0", 0), Controls: []models.DERControl{control("a", 0, 10, 1, base)}},
				{Program: program("p1", 1), Controls: []models.DERControl{control("b", 2, 2, 1, base)}},
			},
			want:             []scheduleWant{{mrid: "a", start: 0, end: 10}},
			wantSuperseded:   []string{"b"},
			wantCallbackMRID: []string{"b"},
		},
		{
			name: "superseded state memory",
			programControls: []ProgramControls{
				{Program: program("p0", 0), Controls: []models.DERControl{control("remembered", 0, 10, 1, base)}},
			},
			preSuperseded:  []string{"remembered"},
			want:           nil,
			wantSuperseded: []string{"remembered"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := NewControlSchedulerState()
			for _, mrid := range tc.preSuperseded {
				state.SupersededMRIDs.Add(mrid)
			}
			var callbacks []string
			got := GenerateControlSchedule(tc.programControls, state, ControlSchedulerHooks{
				OnSuperseded: func(superseded models.DERControl, superseding models.DERControl) {
					callbacks = append(callbacks, superseded.MRID)
				},
			})
			if gotWant := scheduleWants(got); !reflect.DeepEqual(gotWant, tc.want) {
				t.Fatalf("schedule = %#v, want %#v", gotWant, tc.want)
			}
			if !reflect.DeepEqual(callbacks, tc.wantCallbackMRID) {
				t.Fatalf("callbacks = %#v, want %#v", callbacks, tc.wantCallbackMRID)
			}
			gotSuperseded := emptyAsNil(state.SupersededMRIDs.Values())
			if !reflect.DeepEqual(gotSuperseded, tc.wantSuperseded) {
				t.Fatalf("superseded = %#v, want %#v", gotSuperseded, tc.wantSuperseded)
			}
		})
	}
}

func TestSupersededStateMemoryAcrossRefreshes(t *testing.T) {
	base := models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 1}}
	state := NewControlSchedulerState()
	first := GenerateControlSchedule([]ProgramControls{{
		Program: program("p0", 0),
		Controls: []models.DERControl{
			control("old", 0, 20, 1, base),
			control("new", 5, 5, 2, base),
		},
	}}, state, ControlSchedulerHooks{})
	if got := scheduleWants(first); !reflect.DeepEqual(got, []scheduleWant{{mrid: "old", start: 0, end: 5}, {mrid: "new", start: 5, end: 10}}) {
		t.Fatalf("first schedule = %#v", got)
	}
	if !state.SupersededMRIDs.Contains("old") {
		t.Fatal("old control was not remembered as superseded")
	}
	second := GenerateControlSchedule([]ProgramControls{{
		Program:  program("p0", 0),
		Controls: []models.DERControl{control("old", 0, 20, 1, base)},
	}}, state, ControlSchedulerHooks{})
	if len(second) != 0 {
		t.Fatalf("second schedule = %#v", second)
	}
}

func TestGenerateControlScheduleForTypeIgnoresUnrelatedTypes(t *testing.T) {
	exportBase := models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 1000}}
	importBase := models.DERControlBase{OpModImpLimW: &models.ActivePower{Value: 2000}}
	state := NewControlSchedulerState()
	var superseded []string
	programControls := []ProgramControls{
		{Program: program("export-program", 1), Controls: []models.DERControl{
			control("export", 0, 10, 1, exportBase),
		}},
		{Program: program("import-program", 0), Controls: []models.DERControl{
			control("import", 2, 4, 2, importBase),
		}},
	}
	exportSchedule := GenerateControlScheduleForType(ControlTypeOpModExpLimW, programControls, state, ControlSchedulerHooks{
		OnSuperseded: func(supersededControl models.DERControl, superseding models.DERControl) {
			superseded = append(superseded, supersededControl.MRID)
		},
	})
	if got := scheduleWants(exportSchedule); !reflect.DeepEqual(got, []scheduleWant{{mrid: "export", start: 0, end: 10}}) {
		t.Fatalf("export schedule = %#v", got)
	}
	if len(superseded) != 0 || len(state.SupersededMRIDs.Values()) != 0 {
		t.Fatalf("unrelated import control superseded export: callbacks=%#v state=%#v", superseded, state.SupersededMRIDs.Values())
	}

	importSchedule := GenerateControlScheduleForType(ControlTypeOpModImpLimW, programControls, NewControlSchedulerState(), ControlSchedulerHooks{})
	if got := scheduleWants(importSchedule); !reflect.DeepEqual(got, []scheduleWant{{mrid: "import", start: 2, end: 6}}) {
		t.Fatalf("import schedule = %#v", got)
	}
}

func TestProcessControlUpdatesResponseHooks(t *testing.T) {
	base := models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 1}}
	state := NewControlSchedulerState()
	newControl := control("new", 0, 10, 1, base)
	newControl.ReplyToHref = "/rsp"
	newControl.ResponseRequired = models.ResponseRequiredSpecific
	var responses []responseWant
	hooks := ControlSchedulerHooks{
		OnResponse: func(event ControlResponseEvent) {
			responses = append(responses, responseWant{
				mrid:             event.MRID,
				replyTo:          event.ReplyToHref,
				responseRequired: event.ResponseRequired,
				status:           event.Status,
			})
		},
	}
	ProcessControlUpdates(nil, []ProgramControls{{Program: program("p0", 0), Controls: []models.DERControl{newControl}}}, time.Unix(0, 0).UTC(), state, hooks)
	ProcessControlUpdates(nil, []ProgramControls{{Program: program("p0", 0), Controls: []models.DERControl{newControl}}}, time.Unix(1, 0).UTC(), state, hooks)
	want := []responseWant{{
		mrid:             "new",
		replyTo:          "/rsp",
		responseRequired: models.ResponseRequiredSpecific,
		status:           models.ResponseStatusEventReceived,
	}, {
		mrid:             "new",
		replyTo:          "/rsp",
		responseRequired: models.ResponseRequiredSpecific,
		status:           models.ResponseStatusEventReceived,
	}}
	if !reflect.DeepEqual(responses, want) {
		t.Fatalf("responses = %#v, want %#v", responses, want)
	}
}

func TestGenerateControlScheduleRespondsToLocallySupersededControls(t *testing.T) {
	base := models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 1}}
	lowPriority := control("low", 0, 10, 1, base)
	lowPriority.ResponseRequired = models.ResponseRequiredSpecific
	lowPriority.ReplyToHref = "/rsp"
	highPriority := control("high", 2, 4, 1, base)
	state := NewControlSchedulerState()
	var responses []responseWant
	hooks := ControlSchedulerHooks{
		OnResponse: func(event ControlResponseEvent) {
			responses = append(responses, responseWant{
				mrid:             event.MRID,
				replyTo:          event.ReplyToHref,
				responseRequired: event.ResponseRequired,
				status:           event.Status,
			})
		},
	}
	GenerateControlSchedule([]ProgramControls{
		{Program: program("p1", 1), Controls: []models.DERControl{lowPriority}},
		{Program: program("p0", 0), Controls: []models.DERControl{highPriority}},
	}, state, hooks)
	GenerateControlSchedule([]ProgramControls{
		{Program: program("p1", 1), Controls: []models.DERControl{lowPriority}},
		{Program: program("p0", 0), Controls: []models.DERControl{highPriority}},
	}, state, hooks)
	want := []responseWant{{
		mrid:             "low",
		replyTo:          "/rsp",
		responseRequired: models.ResponseRequiredSpecific,
		status:           models.ResponseStatusEventSuperseded,
	}, {
		mrid:             "low",
		replyTo:          "/rsp",
		responseRequired: models.ResponseRequiredSpecific,
		status:           models.ResponseStatusEventSuperseded,
	}}
	if !reflect.DeepEqual(responses, want) {
		t.Fatalf("responses = %#v, want %#v", responses, want)
	}
}

func TestProcessControlUpdatesExplicitCancelledAndSuperseded(t *testing.T) {
	base := models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 1}}
	cancelled := control("cancelled", 0, 10, 1, base)
	cancelled.EventStatus.CurrentStatus = models.CurrentStatusCancelled
	superseded := control("superseded", 0, 10, 1, base)
	superseded.EventStatus.CurrentStatus = models.CurrentStatusSuperseded
	state := NewControlSchedulerState()
	var responses []responseWant
	merged := ProcessControlUpdates(nil, []ProgramControls{{Program: program("p0", 0), Controls: []models.DERControl{cancelled, superseded}}}, time.Unix(0, 0).UTC(), state, ControlSchedulerHooks{
		OnResponse: func(event ControlResponseEvent) {
			responses = append(responses, responseWant{mrid: event.MRID, status: event.Status})
		},
	})
	wantResponses := []responseWant{
		{mrid: "cancelled", status: models.ResponseStatusEventReceived},
		{mrid: "cancelled", status: models.ResponseStatusEventCancelled},
		{mrid: "superseded", status: models.ResponseStatusEventReceived},
		{mrid: "superseded", status: models.ResponseStatusEventSuperseded},
	}
	if !reflect.DeepEqual(responses, wantResponses) {
		t.Fatalf("responses = %#v, want %#v", responses, wantResponses)
	}
	schedule := GenerateControlScheduleForType(ControlTypeOpModExpLimW, merged, state, ControlSchedulerHooks{})
	if len(schedule) != 0 {
		t.Fatalf("explicit cancelled/superseded controls entered schedule: %#v", schedule)
	}
}

func TestMergeProgramControlsRetainsMissingUntilEnd(t *testing.T) {
	base := models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 1}}
	prev := []ProgramControls{{Program: program("p0", 0), Controls: []models.DERControl{
		control("missing-active", 0, 20, 1, base),
		control("ended", 0, 5, 1, base),
	}}}
	current := []ProgramControls{{Program: program("p0", 0), Controls: []models.DERControl{
		control("new", 10, 10, 1, base),
	}}}
	merged := MergeProgramControls(prev, current, time.Unix(10, 0).UTC())
	if got := controlMRIDs(merged); !reflect.DeepEqual(got, []string{"new", "missing-active"}) {
		t.Fatalf("merged = %#v", got)
	}
	merged = MergeProgramControls(prev, nil, time.Unix(21, 0).UTC())
	if len(merged) != 0 {
		t.Fatalf("expired missing events retained: %#v", merged)
	}
}

func TestUpdateActiveScheduleHooks(t *testing.T) {
	base := models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 1}}
	scheduleA := newControlSchedule(schedulableControl{Program: program("p0", 0), Control: control("a", 0, 10, 1, base)}, time.Unix(0, 0).UTC(), time.Unix(10, 0).UTC())
	scheduleB := newControlSchedule(schedulableControl{Program: program("p0", 0), Control: control("b", 5, 10, 2, base)}, time.Unix(5, 0).UTC(), time.Unix(15, 0).UTC())
	state := NewControlSchedulerState()
	events := []string{}
	hooks := ControlSchedulerHooks{
		OnStarted: func(schedule ControlSchedule) {
			events = append(events, "started:"+schedule.MRID)
		},
		OnCompleted: func(schedule ControlSchedule) {
			events = append(events, "completed:"+schedule.MRID)
		},
		OnResponse: func(event ControlResponseEvent) {
			item := "response:" + event.MRID + ":" + strconv.Itoa(int(event.Status))
			if event.EffectiveEndExclusive != nil {
				item += ":" + strconv.FormatInt(event.EffectiveEndExclusive.Unix(), 10)
			}
			events = append(events, item)
		},
		OnChanged: func(previous ControlSchedule, next *ControlSchedule) {
			nextMRID := "none"
			if next != nil {
				nextMRID = next.MRID
			}
			events = append(events, "changed:"+previous.MRID+":"+nextMRID)
		},
	}
	if _, err := UpdateActiveSchedule(time.Unix(1, 0).UTC(), []ControlSchedule{scheduleA}, state, hooks); err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateActiveSchedule(time.Unix(6, 0).UTC(), []ControlSchedule{scheduleB}, state, hooks); err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateActiveSchedule(time.Unix(16, 0).UTC(), []ControlSchedule{scheduleB}, state, hooks); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"started:a",
		"response:a:2:10",
		"changed:a:b",
		"started:b",
		"response:b:2:15",
		"completed:b",
		"response:b:3",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}

func TestApplyRandomizationToControlSchedule(t *testing.T) {
	base := models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 1}}
	startRand := 2
	durationRand := 5
	schedule := newControlSchedule(schedulableControl{Program: program("p0", 0), Control: control("a", 0, 10, 1, base)}, time.Unix(0, 0).UTC(), time.Unix(10, 0).UTC())
	schedule.RandomizeStart = &startRand
	schedule.RandomizeDuration = &durationRand
	randomized := ApplyRandomizationToControlSchedule([]ControlSchedule{schedule}, RandomizationOptions{
		RandomInt: sequenceRandomInt(2, 5),
	})
	if len(randomized) != 1 {
		t.Fatalf("randomized length = %d", len(randomized))
	}
	if !randomized[0].EffectiveStartInclusive.Equal(time.Unix(2, 0).UTC()) || !randomized[0].EffectiveEndExclusive.Equal(time.Unix(15, 0).UTC()) {
		t.Fatalf("randomized = %#v", randomized[0])
	}
}

func TestSuccessiveRandomizedEventsHaveNoGapOrConflict(t *testing.T) {
	base := models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 1}}
	durationRand := 5
	startRand := -5
	a := newControlSchedule(schedulableControl{Program: program("p0", 0), Control: control("a", 0, 10, 1, base)}, time.Unix(0, 0).UTC(), time.Unix(10, 0).UTC())
	b := newControlSchedule(schedulableControl{Program: program("p0", 0), Control: control("b", 10, 10, 1, base)}, time.Unix(10, 0).UTC(), time.Unix(20, 0).UTC())
	a.RandomizeDuration = &durationRand
	b.RandomizeStart = &startRand
	randomized := ApplyRandomizationToControlSchedule([]ControlSchedule{a, b}, RandomizationOptions{
		RandomInt: sequenceRandomInt(5, -5),
	})
	if !randomized[0].EffectiveEndExclusive.Equal(time.Unix(15, 0).UTC()) || !randomized[1].EffectiveStartInclusive.Equal(randomized[0].EffectiveEndExclusive) {
		t.Fatalf("successive randomized schedules = %#v", randomized)
	}
	if randomized[1].EffectiveStartInclusive.Before(randomized[0].EffectiveEndExclusive) {
		t.Fatalf("successive schedules conflict = %#v", randomized)
	}
}

func TestApplyRandomizationPreservesActiveSchedule(t *testing.T) {
	base := models.DERControlBase{OpModExpLimW: &models.ActivePower{Value: 1}}
	startRand := 10
	durationRand := 10
	schedule := newControlSchedule(schedulableControl{Program: program("p0", 0), Control: control("a", 0, 10, 1, base)}, time.Unix(0, 0).UTC(), time.Unix(10, 0).UTC())
	schedule.RandomizeStart = &startRand
	schedule.RandomizeDuration = &durationRand
	active := schedule
	active.EffectiveStartInclusive = time.Unix(1, 0).UTC()
	active.EffectiveEndExclusive = time.Unix(13, 0).UTC()
	randomized := ApplyRandomizationToControlSchedule([]ControlSchedule{schedule}, RandomizationOptions{
		ActiveSchedule: &active,
		RandomInt:      sequenceRandomInt(10, 10),
	})
	if !randomized[0].EffectiveStartInclusive.Equal(active.EffectiveStartInclusive) || !randomized[0].EffectiveEndExclusive.Equal(active.EffectiveEndExclusive) {
		t.Fatalf("active randomization not preserved = %#v", randomized[0])
	}
}

func TestResolveActiveLimitsWithFixedDefault(t *testing.T) {
	exportLimit := 5000.0
	importLimit := 1200.0
	limits := ResolveActiveLimitsWithFixedDefault(time.Unix(100, 0).UTC(), nil, nil, FixedDefaultLimits{
		ExportLimitWatts: &exportLimit,
		ImportLimitWatts: &importLimit,
	})
	if limits.OpModExpLimW == nil || limits.OpModExpLimW.Source != LimitSourceFixedDefault || limits.OpModExpLimW.Watts != 5000 {
		t.Fatalf("export fixedDefault = %#v", limits.OpModExpLimW)
	}
	if limits.OpModImpLimW == nil || limits.OpModImpLimW.Source != LimitSourceFixedDefault || limits.OpModImpLimW.Watts != 1200 {
		t.Fatalf("import fixedDefault = %#v", limits.OpModImpLimW)
	}
	defaultLimit := ProgramDefaultControl{
		Program: models.DERProgram{MRID: "default", Primacy: 1},
		DefaultControl: models.DefaultDERControl{DERControlBase: models.DERControlBase{
			OpModExpLimW: &models.ActivePower{Value: 1},
		}},
	}
	limits = ResolveActiveLimitsWithFixedDefault(time.Unix(100, 0).UTC(), nil, []ProgramDefaultControl{defaultLimit}, FixedDefaultLimits{ExportLimitWatts: &exportLimit})
	if limits.OpModExpLimW == nil || limits.OpModExpLimW.Source != LimitSourceDefault || limits.OpModExpLimW.Watts != 1 {
		t.Fatalf("default should win over fixedDefault = %#v", limits.OpModExpLimW)
	}
}

func control(mrid string, start int64, duration int64, creation int64, base models.DERControlBase) models.DERControl {
	return models.DERControl{
		MRID:         mrid,
		CreationTime: time.Unix(creation, 0).UTC(),
		EventStatus:  models.EventStatus{CurrentStatus: models.CurrentStatusScheduled},
		Interval: models.Interval{
			Start:    time.Unix(start, 0).UTC(),
			Duration: time.Duration(duration) * time.Second,
		},
		DERControlBase: base,
	}
}

type scheduleWant struct {
	mrid  string
	start int64
	end   int64
}

type responseWant struct {
	mrid             string
	replyTo          string
	responseRequired models.ResponseRequired
	status           models.ResponseStatus
}

func program(mrid string, primacy int) models.DERProgram {
	return models.DERProgram{MRID: mrid, Primacy: primacy}
}

func scheduleWants(schedules []ControlSchedule) []scheduleWant {
	if len(schedules) == 0 {
		return nil
	}
	out := make([]scheduleWant, 0, len(schedules))
	for _, schedule := range schedules {
		out = append(out, scheduleWant{
			mrid:  schedule.MRID,
			start: schedule.StartInclusive.Unix(),
			end:   schedule.EndExclusive.Unix(),
		})
	}
	return out
}

func controlMRIDs(groups []ProgramControls) []string {
	out := make([]string, 0)
	for _, group := range groups {
		for _, control := range group.Controls {
			out = append(out, control.MRID)
		}
	}
	return out
}

func sequenceRandomInt(values ...int) RandomIntFunc {
	index := 0
	return func(minInclusive int, maxInclusive int) int {
		if index >= len(values) {
			return minInclusive
		}
		value := values[index]
		index++
		if value < minInclusive || value > maxInclusive {
			panic("test random value outside requested range")
		}
		return value
	}
}

func emptyAsNil(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	return values
}
