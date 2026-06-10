package csipaus

import (
	"encoding/json"
	"time"
)

type ApplicationStatusSnapshot struct {
	Time                       time.Time                      `json:"time"`
	DiscoveryRefreshed         bool                           `json:"discoveryRefreshed"`
	NextDiscoveryAt            *time.Time                     `json:"nextDiscoveryAt,omitempty"`
	ResourcePollersConfigured  []string                       `json:"resourcePollersConfigured,omitempty"`
	MirrorTelemetryCacheLoaded bool                           `json:"mirrorTelemetryCacheLoaded"`
	TelemetrySamplesAdded      map[string]int                 `json:"telemetrySamplesAdded,omitempty"`
	ActiveControlLimit         ActiveControlLimitSnapshot     `json:"activeControlLimit"`
	InverterConfiguration      *InverterConfiguration         `json:"inverterConfiguration,omitempty"`
	DERResources               DERResourceStatusSnapshot      `json:"derResources"`
	MirrorTelemetry            MirrorTelemetryStatusSnapshot  `json:"mirrorTelemetry"`
	Protocol                   ProtocolStatusSnapshot         `json:"protocol"`
	PendingControlResponses    int                            `json:"pendingControlResponses"`
	Runner                     ApplicationRunnerState         `json:"runner"`
	ResourceEvents             []ResourceEvent                `json:"resourceEvents,omitempty"`
	Errors                     []ApplicationStepErrorSnapshot `json:"errors,omitempty"`
}

type DERResourceStatusSnapshot struct {
	Reported []DERResourceType                `json:"reported,omitempty"`
	Errors   []DERResourceReportErrorSnapshot `json:"errors,omitempty"`
}

type DERResourceReportErrorSnapshot struct {
	Resource DERResourceType `json:"resource,omitempty"`
	Error    string          `json:"error"`
}

type MirrorTelemetryStatusSnapshot struct {
	Reporters map[string]MirrorTelemetryReporterResult `json:"reporters,omitempty"`
}

type ProtocolStatusSnapshot struct {
	DeviceCapability     DeviceCapabilityStatusSnapshot          `json:"deviceCapability"`
	EndDevice            EndDeviceStatusSnapshot                 `json:"endDevice"`
	Time                 PollableResourceStatusSnapshot          `json:"time"`
	Registration         PollableResourceStatusSnapshot          `json:"registration"`
	DER                  DERProtocolStatusSnapshot               `json:"der"`
	MirrorUsagePointList MirrorUsagePointListStatusSnapshot      `json:"mirrorUsagePointList"`
	MirrorReporters      map[string]MirrorReporterStatusSnapshot `json:"mirrorReporters,omitempty"`
}

type DeviceCapabilityStatusSnapshot struct {
	Href                     string `json:"href,omitempty"`
	PollRate                 int    `json:"pollRate,omitempty"`
	TimeHref                 string `json:"timeHref,omitempty"`
	EndDeviceListHref        string `json:"endDeviceListHref,omitempty"`
	MirrorUsagePointListHref string `json:"mirrorUsagePointListHref,omitempty"`
}

type EndDeviceStatusSnapshot struct {
	Href                           string `json:"href,omitempty"`
	LFDI                           string `json:"lfdi,omitempty"`
	SFDI                           string `json:"sfdi,omitempty"`
	Enabled                        bool   `json:"enabled"`
	RegistrationHref               string `json:"registrationHref,omitempty"`
	DERListHref                    string `json:"derListHref,omitempty"`
	FunctionSetAssignmentsListHref string `json:"functionSetAssignmentsListHref,omitempty"`
	ConnectionPointHref            string `json:"connectionPointHref,omitempty"`
}

type PollableResourceStatusSnapshot struct {
	Href     string `json:"href,omitempty"`
	PollRate int    `json:"pollRate,omitempty"`
	Synced   bool   `json:"synced"`
}

type DERProtocolStatusSnapshot struct {
	ListHref           string `json:"listHref,omitempty"`
	ListResults        int    `json:"listResults,omitempty"`
	Href               string `json:"href,omitempty"`
	CapabilityHref     string `json:"capabilityHref,omitempty"`
	SettingsHref       string `json:"settingsHref,omitempty"`
	StatusHref         string `json:"statusHref,omitempty"`
	AvailabilityHref   string `json:"availabilityHref,omitempty"`
	CapabilitySynced   bool   `json:"capabilitySynced"`
	SettingsSynced     bool   `json:"settingsSynced"`
	StatusSynced       bool   `json:"statusSynced"`
	AvailabilitySynced bool   `json:"availabilitySynced"`
}

type MirrorUsagePointListStatusSnapshot struct {
	Href     string `json:"href,omitempty"`
	All      int    `json:"all,omitempty"`
	Results  int    `json:"results,omitempty"`
	PollRate int    `json:"pollRate,omitempty"`
	Synced   bool   `json:"synced"`
}

type MirrorReporterStatusSnapshot struct {
	MRID         string `json:"mrid,omitempty"`
	DeviceLFDI   string `json:"deviceLFDI,omitempty"`
	Href         string `json:"href,omitempty"`
	PostRate     int    `json:"postRate,omitempty"`
	SampleCount  int    `json:"sampleCount"`
	BufferCount  int    `json:"bufferCount"`
	NeedsRebuild bool   `json:"needsRebuild"`
}

type ApplicationStepErrorSnapshot struct {
	Stage string `json:"stage"`
	Name  string `json:"name,omitempty"`
	Error string `json:"error"`
}

func NewApplicationStatusSnapshot(at time.Time, result ApplicationStepResult, state *State) ApplicationStatusSnapshot {
	if at.IsZero() {
		at = time.Now()
	}
	snapshot := ApplicationStatusSnapshot{
		Time:                       at,
		DiscoveryRefreshed:         result.DiscoveryRefreshed,
		NextDiscoveryAt:            cloneNonZeroTime(result.NextDiscoveryAt),
		ResourcePollersConfigured:  append([]string(nil), result.ResourcePollersConfigured...),
		MirrorTelemetryCacheLoaded: result.MirrorTelemetryCacheLoaded,
		TelemetrySamplesAdded:      cloneStringIntMap(result.TelemetrySamplesAdded),
		InverterConfiguration:      cloneInverterConfiguration(result.InverterConfiguration),
		DERResources: DERResourceStatusSnapshot{
			Reported: append([]DERResourceType(nil), result.DERResources.Reported...),
			Errors:   derResourceReportErrorSnapshots(result.DERResources.Errors),
		},
		MirrorTelemetry: MirrorTelemetryStatusSnapshot{
			Reporters: cloneMirrorTelemetryReporterResults(result.MirrorTelemetry.Reporters),
		},
		Errors: applicationStepErrorSnapshots(result.Errors),
	}
	if result.Control != nil {
		snapshot.ActiveControlLimit = result.Control.ActiveLimitSnapshot
	}
	if state != nil && state.ControlResponseOutbox != nil {
		snapshot.PendingControlResponses = len(state.ControlResponseOutbox.Pending())
	}
	if state != nil && state.ApplicationRunner != nil {
		snapshot.Runner = *state.ApplicationRunner
	}
	if state != nil {
		snapshot.Protocol = protocolStatusSnapshot(state)
		snapshot.ResourceEvents = state.ResourceEventSnapshot()
	}
	return snapshot
}

func (s ApplicationStatusSnapshot) JSON() ([]byte, error) {
	return json.Marshal(s)
}

func protocolStatusSnapshot(state *State) ProtocolStatusSnapshot {
	if state == nil {
		return ProtocolStatusSnapshot{}
	}
	snapshot := ProtocolStatusSnapshot{
		DeviceCapability: DeviceCapabilityStatusSnapshot{
			Href:                     state.DeviceCapability.Href,
			PollRate:                 state.DeviceCapability.PollRate,
			TimeHref:                 state.DeviceCapability.TimeLink.Href,
			EndDeviceListHref:        state.DeviceCapability.EndDeviceListLink.Href,
			MirrorUsagePointListHref: state.DeviceCapability.MirrorUsagePointLink.Href,
		},
		EndDevice: EndDeviceStatusSnapshot{
			Href:                           state.EndDevice.Href,
			LFDI:                           state.EndDevice.LFDI,
			SFDI:                           state.EndDevice.SFDI,
			Enabled:                        state.EndDevice.Enabled,
			RegistrationHref:               state.EndDevice.RegistrationLink.Href,
			DERListHref:                    state.EndDevice.DERListLink.Href,
			FunctionSetAssignmentsListHref: state.EndDevice.FunctionSetAssignmentsListLink.Href,
			ConnectionPointHref:            state.EndDevice.ConnectionPointLink.Href,
		},
		MirrorReporters: mirrorReporterStatusSnapshots(state.MirrorUsagePointReporters),
	}
	if state.Time != nil {
		snapshot.Time = PollableResourceStatusSnapshot{Href: state.Time.Href, PollRate: state.Time.PollRate, Synced: true}
	}
	if state.Registration != nil {
		snapshot.Registration = PollableResourceStatusSnapshot{Href: state.Registration.Href, PollRate: state.Registration.PollRate, Synced: true}
	}
	if state.DERList != nil {
		snapshot.DER.ListHref = state.DERList.Href
		snapshot.DER.ListResults = len(state.DERList.DERs)
	}
	if state.DER != nil {
		snapshot.DER.Href = state.DER.Href
		snapshot.DER.CapabilityHref = state.DER.DERCapabilityLink.Href
		snapshot.DER.SettingsHref = state.DER.DERSettingsLink.Href
		snapshot.DER.StatusHref = state.DER.DERStatusLink.Href
		snapshot.DER.AvailabilityHref = state.DER.DERAvailabilityLink.Href
	}
	snapshot.DER.CapabilitySynced = state.DERCapability != nil
	snapshot.DER.SettingsSynced = state.DERSettings != nil
	snapshot.DER.StatusSynced = state.DERStatus != nil
	snapshot.DER.AvailabilitySynced = state.DERAvailability != nil
	if state.MirrorUsagePointList != nil {
		snapshot.MirrorUsagePointList = MirrorUsagePointListStatusSnapshot{
			Href:     state.MirrorUsagePointList.Href,
			All:      state.MirrorUsagePointList.All,
			Results:  state.MirrorUsagePointList.Results,
			PollRate: state.MirrorUsagePointList.PollRate,
			Synced:   true,
		}
	}
	return snapshot
}

func derResourceReportErrorSnapshots(errors []DERResourceReportError) []DERResourceReportErrorSnapshot {
	if len(errors) == 0 {
		return nil
	}
	out := make([]DERResourceReportErrorSnapshot, 0, len(errors))
	for _, item := range errors {
		out = append(out, DERResourceReportErrorSnapshot{
			Resource: item.Resource,
			Error:    errorString(item.Err),
		})
	}
	return out
}

func applicationStepErrorSnapshots(errors []ApplicationStepError) []ApplicationStepErrorSnapshot {
	if len(errors) == 0 {
		return nil
	}
	out := make([]ApplicationStepErrorSnapshot, 0, len(errors))
	for _, item := range errors {
		out = append(out, ApplicationStepErrorSnapshot{
			Stage: item.Stage,
			Name:  item.Name,
			Error: errorString(item.Err),
		})
	}
	return out
}

func cloneStringIntMap(values map[string]int) map[string]int {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]int, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}

func cloneMirrorTelemetryReporterResults(values map[string]MirrorTelemetryReporterResult) map[string]MirrorTelemetryReporterResult {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]MirrorTelemetryReporterResult, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}

func mirrorReporterStatusSnapshots(values map[string]*MirrorUsagePointReporter) map[string]MirrorReporterStatusSnapshot {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]MirrorReporterStatusSnapshot, len(values))
	for name, reporter := range values {
		if reporter == nil {
			continue
		}
		identity := reporter.Identity()
		item := MirrorReporterStatusSnapshot{
			MRID:         identity.MRID,
			DeviceLFDI:   identity.DeviceLFDI,
			SampleCount:  len(reporter.samples),
			BufferCount:  len(reporter.buffer),
			NeedsRebuild: reporter.NeedsRebuild(),
		}
		if reporter.mup != nil {
			item.Href = reporter.mup.Href
			item.PostRate = reporter.mup.PostRate
		}
		out[name] = item
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func cloneInverterConfiguration(value *InverterConfiguration) *InverterConfiguration {
	if value == nil {
		return nil
	}
	out := *value
	return &out
}

func cloneNonZeroTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	out := value
	return &out
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
