package csipaus

import (
	"strings"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

type State struct {
	DeviceCapability     models.DeviceCapability
	EndDevice            models.EndDevice
	Time                 *models.Time
	Registration         *models.Registration
	DERList              *models.DERList
	DER                  *models.DER
	MirrorUsagePointList *models.MirrorUsagePointList
	FSAs                 []models.FunctionSetAssignments
	ResponseSetLists     map[string]models.ResponseSetList
	ResponseSets         []models.ResponseSet
	ResponseLists        map[string]models.ResponseList
	Programs             []models.DERProgram
	DefaultControls      map[string]ProgramDefaultControl
	Defaults             []ProgramDefaultControl
	ControlLists         map[string]models.DERControlList

	ControlUpdateState         *ControlSchedulerState
	SchedulerByControlType     map[ControlType]*ControlSchedulerState
	LastSchedulesByControlType map[ControlType][]ControlSchedule
	ControlResponseOutbox      *ControlResponseOutbox
	ApplicationSchedule        *ApplicationStepSchedule
	ApplicationStatus          *ApplicationStatusSnapshot
	ApplicationRunner          *ApplicationRunnerState
	ApplicationInput           *ApplicationInputState
	ResourceEvents             *ResourceEventLog
	RampRateHelper             *RampRateHelper
	RampByControlType          map[ControlType]*ControlLimitRampHelper
	DiscoveredProgramControls  []ProgramControls
	LatestProgramControls      []ProgramControls
	PollableResources          map[string]Poller
	MirrorUsagePointReporters  map[string]*MirrorUsagePointReporter
	DERControlResponseHistory  *DERControlResponseHistory
	DERCapability              *models.DERCapability
	DERSettings                *models.DERSettings
	DERStatus                  *models.DERStatus
	DERAvailability            *models.DERAvailability
}

type MirrorTelemetryCacheData struct {
	Reporters map[string]MirrorUsagePointReporterSnapshot
}

func NewState() *State {
	state := &State{}
	state.ResetDiscoveryData()
	state.EnsureRuntimeState()
	return state
}

func (s *State) ResetDiscoveryData() {
	s.DeviceCapability = models.DeviceCapability{}
	s.EndDevice = models.EndDevice{}
	s.Time = nil
	s.Registration = nil
	s.DERList = nil
	s.DER = nil
	s.MirrorUsagePointList = nil
	s.FSAs = nil
	s.ResponseSetLists = map[string]models.ResponseSetList{}
	s.ResponseSets = nil
	s.ResponseLists = map[string]models.ResponseList{}
	s.Programs = nil
	s.DefaultControls = map[string]ProgramDefaultControl{}
	s.Defaults = nil
	s.ControlLists = map[string]models.DERControlList{}
	s.DiscoveredProgramControls = nil
}

func (s *State) ApplyDiscoveryData(snapshot *State) {
	if s == nil || snapshot == nil {
		return
	}
	s.DeviceCapability = snapshot.DeviceCapability
	s.EndDevice = snapshot.EndDevice
	s.Time = snapshot.Time
	s.Registration = snapshot.Registration
	s.DERList = snapshot.DERList
	s.DER = snapshot.DER
	s.MirrorUsagePointList = snapshot.MirrorUsagePointList
	s.FSAs = snapshot.FSAs
	s.ResponseSetLists = snapshot.ResponseSetLists
	s.ResponseSets = snapshot.ResponseSets
	s.ResponseLists = snapshot.ResponseLists
	s.Programs = snapshot.Programs
	s.DefaultControls = snapshot.DefaultControls
	s.Defaults = snapshot.Defaults
	s.ControlLists = snapshot.ControlLists
	s.DiscoveredProgramControls = snapshot.ProgramControls()
}

func (s *State) EnsureRuntimeState() {
	if s.ControlUpdateState == nil {
		s.ControlUpdateState = NewControlSchedulerState()
	}
	if s.ControlResponseOutbox == nil {
		s.ControlResponseOutbox = NewControlResponseOutbox()
	}
	if s.ApplicationSchedule == nil {
		s.ApplicationSchedule = &ApplicationStepSchedule{}
	}
	if s.ApplicationRunner == nil {
		s.ApplicationRunner = &ApplicationRunnerState{}
	}
	if s.ApplicationInput == nil {
		s.ApplicationInput = NewApplicationInputState()
	}
	if s.ResourceEvents == nil {
		s.ResourceEvents = NewResourceEventLog(defaultResourceEventLimit)
	}
	if s.SchedulerByControlType == nil {
		s.SchedulerByControlType = map[ControlType]*ControlSchedulerState{
			ControlTypeOpModExpLimW:  NewControlSchedulerState(),
			ControlTypeOpModImpLimW:  NewControlSchedulerState(),
			ControlTypeOpModGenLimW:  NewControlSchedulerState(),
			ControlTypeOpModLoadLimW: NewControlSchedulerState(),
			ControlTypeOpModConnect:  NewControlSchedulerState(),
			ControlTypeOpModEnergize: NewControlSchedulerState(),
		}
	}
	if s.LastSchedulesByControlType == nil {
		s.LastSchedulesByControlType = map[ControlType][]ControlSchedule{}
	}
	if s.MirrorUsagePointReporters == nil {
		s.MirrorUsagePointReporters = map[string]*MirrorUsagePointReporter{}
	}
	if s.RampRateHelper == nil {
		s.RampRateHelper = NewRampRateHelper()
	}
	if s.RampByControlType == nil {
		s.RampByControlType = map[ControlType]*ControlLimitRampHelper{
			ControlTypeOpModExpLimW:  NewControlLimitRampHelper(s.RampRateHelper),
			ControlTypeOpModImpLimW:  NewControlLimitRampHelper(s.RampRateHelper),
			ControlTypeOpModGenLimW:  NewControlLimitRampHelper(s.RampRateHelper),
			ControlTypeOpModLoadLimW: NewControlLimitRampHelper(s.RampRateHelper),
		}
	}
	if s.PollableResources == nil {
		s.PollableResources = map[string]Poller{}
	}
	if s.DERControlResponseHistory == nil {
		s.DERControlResponseHistory = NewDERControlResponseHistory()
	}
}

func (s *State) ControlUpdateSchedulerState() *ControlSchedulerState {
	if s == nil {
		return NewControlSchedulerState()
	}
	s.EnsureRuntimeState()
	return s.ControlUpdateState
}

func (s *State) SchedulerState(controlType ControlType) *ControlSchedulerState {
	if s == nil {
		return NewControlSchedulerState()
	}
	s.EnsureRuntimeState()
	state := s.SchedulerByControlType[controlType]
	if state == nil {
		state = NewControlSchedulerState()
		s.SchedulerByControlType[controlType] = state
	}
	return state
}

func (s *State) SetControlSchedules(controlType ControlType, schedules []ControlSchedule) {
	if s == nil {
		return
	}
	s.EnsureRuntimeState()
	s.LastSchedulesByControlType[controlType] = cloneControlSchedules(schedules)
}

func (s *State) ControlSchedules(controlType ControlType) []ControlSchedule {
	if s == nil {
		return nil
	}
	s.EnsureRuntimeState()
	return cloneControlSchedules(s.LastSchedulesByControlType[controlType])
}

func (s *State) DERControlResponder(client *Client) *DERControlResponder {
	if s == nil {
		return NewDERControlResponder(client)
	}
	s.EnsureRuntimeState()
	return NewDERControlResponderWithHistory(client, s.DERControlResponseHistory)
}

func (s *State) RampHelper(controlType ControlType) *ControlLimitRampHelper {
	if s == nil {
		return NewControlLimitRampHelper(nil)
	}
	s.EnsureRuntimeState()
	helper := s.RampByControlType[controlType]
	if helper == nil {
		helper = NewControlLimitRampHelper(s.RampRateHelper)
		s.RampByControlType[controlType] = helper
	}
	return helper
}

func (s *State) ProgramControls() []ProgramControls {
	return programControlsFromState(s)
}

type Poller interface {
	Destroy()
}

func (s *State) SetPollableResource(name string, poller Poller) {
	if s == nil {
		return
	}
	s.EnsureRuntimeState()
	if existing := s.PollableResources[name]; existing != nil && existing != poller {
		existing.Destroy()
		s.RecordResourceEvent(ResourceEvent{Type: ResourceEventPollerDestroyed, Resource: name, Message: "replaced pollable resource"})
	}
	if poller == nil {
		delete(s.PollableResources, name)
		s.RecordResourceEvent(ResourceEvent{Type: ResourceEventPollerDestroyed, Resource: name, Message: "removed pollable resource"})
		return
	}
	s.PollableResources[name] = poller
	s.RecordResourceEvent(ResourceEvent{Type: ResourceEventPollerSet, Resource: name, Message: "set pollable resource"})
}

func (s *State) Destroy() {
	if s == nil {
		return
	}
	for name, poller := range s.PollableResources {
		if poller != nil {
			poller.Destroy()
			s.RecordResourceEvent(ResourceEvent{Type: ResourceEventPollerDestroyed, Resource: name, Message: "destroyed pollable resource"})
		}
		delete(s.PollableResources, name)
	}
}

func (s *State) SaveMirrorTelemetryCache(cacheDir string) error {
	if s == nil {
		return nil
	}
	s.EnsureRuntimeState()
	data := MirrorTelemetryCacheData{Reporters: map[string]MirrorUsagePointReporterSnapshot{}}
	for name, reporter := range s.MirrorUsagePointReporters {
		if reporter != nil {
			data.Reporters[name] = reporter.Snapshot()
		}
	}
	return mirrorTelemetryCache(cacheDir).Set(data)
}

func (s *State) LoadMirrorTelemetryCache(cacheDir string) (bool, error) {
	if s == nil {
		return false, nil
	}
	s.EnsureRuntimeState()
	data, ok, err := mirrorTelemetryCache(cacheDir).Get()
	if err != nil || !ok {
		return ok, err
	}
	for name, snapshot := range data.Reporters {
		if reporter := s.MirrorUsagePointReporters[name]; reporter != nil {
			reporter.Restore(snapshot)
		}
	}
	return true, nil
}

func programControlsFromState(state *State) []ProgramControls {
	if state == nil {
		return nil
	}
	out := make([]ProgramControls, 0, len(state.Programs))
	for _, program := range state.Programs {
		controls := state.ControlLists[program.MRID]
		out = append(out, ProgramControls{
			Program:  program,
			Controls: controls.DERControls,
		})
	}
	return out
}

func mirrorTelemetryCache(cacheDir string) *JSONFileCache[MirrorTelemetryCacheData] {
	if strings.TrimSpace(cacheDir) == "" {
		return nil
	}
	return NewNamedJSONFileCache[MirrorTelemetryCacheData](cacheDir, "mirrorTelemetry")
}
