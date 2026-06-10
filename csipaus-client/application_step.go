package csipaus

import (
	"context"
	"errors"
	"time"
)

var ErrClientMissing = errors.New("csipaus client missing")

type ApplicationStepOptions struct {
	Now                      time.Time
	RefreshDiscovery         bool
	AutoRefreshDiscovery     bool
	ConfigureResourcePollers bool
	ResourcePollerOptions    *SEP2ResourcePollerOptions
	DiscoveryPollRateSeconds int
	DeviceCapabilityHref     string
	DiscoveryOptions         DiscoveryOptions
	ControlOptions           ControlProcessingOptions
	InverterControlOptions   *InverterControlOptions
	ReportDERResources       bool
	DERResourceOptions       DERResourceReportOptions
	FlushMirrorTelemetry     bool
	Samples                  ApplicationSamples
	TelemetrySamples         map[string][]TelemetrySample
	LoadMirrorTelemetryCache bool
	MirrorUsagePointListHref string
	MirrorTelemetryCacheDir  string
}

type ApplicationStepResult struct {
	DiscoveryRefreshed         bool
	NextDiscoveryAt            time.Time
	ResourcePollersConfigured  []string
	MirrorTelemetryCacheLoaded bool
	SamplesApplied             ApplicationSampleResult
	TelemetrySamplesAdded      map[string]int
	Control                    *ControlProcessingResult
	InverterConfiguration      *InverterConfiguration
	DERResources               DERResourceReportResult
	MirrorTelemetry            MirrorTelemetryStepResult
	Errors                     []ApplicationStepError
}

type ApplicationStepError struct {
	Stage string
	Name  string
	Err   error
}

type MirrorTelemetryStepResult struct {
	Reporters map[string]MirrorTelemetryReporterResult
}

type MirrorTelemetryReporterResult struct {
	Created bool
	Posted  int
}

type ApplicationStepSchedule struct {
	NextDiscoveryAt            time.Time
	MirrorTelemetryCacheLoaded bool
}

func RunCSIPAUSApplicationStep(ctx context.Context, client *Client, state *State, opts ApplicationStepOptions) (ApplicationStepResult, error) {
	if state == nil {
		state = NewState()
	} else {
		state.EnsureRuntimeState()
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	result := ApplicationStepResult{
		MirrorTelemetry:       MirrorTelemetryStepResult{Reporters: map[string]MirrorTelemetryReporterResult{}},
		TelemetrySamplesAdded: map[string]int{},
	}
	addError := func(stage string, name string, err error) {
		if err != nil {
			result.Errors = append(result.Errors, ApplicationStepError{Stage: stage, Name: name, Err: err})
		}
	}

	if opts.LoadMirrorTelemetryCache && opts.MirrorTelemetryCacheDir != "" && !state.ApplicationSchedule.MirrorTelemetryCacheLoaded {
		loaded, err := state.LoadMirrorTelemetryCache(opts.MirrorTelemetryCacheDir)
		if err == nil {
			state.ApplicationSchedule.MirrorTelemetryCacheLoaded = true
			result.MirrorTelemetryCacheLoaded = loaded
		}
		addError("mirrorTelemetryCache", "", err)
	}

	refreshDiscovery := opts.RefreshDiscovery || shouldAutoRefreshDiscovery(state.ApplicationSchedule, now, opts.AutoRefreshDiscovery)
	if refreshDiscovery {
		var err error
		if client == nil {
			err = ErrClientMissing
		} else {
			_, err = DiscoverInto(ctx, client, opts.DeviceCapabilityHref, state, opts.DiscoveryOptions)
		}
		addError("discovery", "", err)
		if err == nil {
			result.DiscoveryRefreshed = true
			state.ApplicationSchedule.NextDiscoveryAt = now.Add(time.Duration(applicationDiscoveryPollRateSeconds(state, opts.DiscoveryPollRateSeconds)) * time.Second)
			if opts.ConfigureResourcePollers {
				pollerOptions := applicationResourcePollerOptions(opts.ResourcePollerOptions)
				if state.DeviceCapability.TimeLink.Href != "" {
					_, pollErr := ConfigureTimePoller(client, state, "", pollerOptions)
					addError("resourcePoller", "time", pollErr)
					if pollErr == nil {
						result.ResourcePollersConfigured = append(result.ResourcePollersConfigured, "time")
					}
				}
				if state.EndDevice.RegistrationLink.Href != "" {
					_, pollErr := ConfigureRegistrationPoller(client, state, "", pollerOptions)
					addError("resourcePoller", "registration", pollErr)
					if pollErr == nil {
						result.ResourcePollersConfigured = append(result.ResourcePollersConfigured, "registration")
					}
				}
				if state.DeviceCapability.MirrorUsagePointLink.Href != "" {
					_, pollErr := ConfigureMirrorUsagePointListPoller(client, state, "", pollerOptions)
					addError("resourcePoller", "mirrorUsagePointList", pollErr)
					if pollErr == nil {
						result.ResourcePollersConfigured = append(result.ResourcePollersConfigured, "mirrorUsagePointList")
					}
				}
				if state.DER != nil {
					configured, pollErr := ConfigureDERResourcePollers(client, state, pollerOptions)
					addError("resourcePoller", "derResources", pollErr)
					if pollErr == nil {
						result.ResourcePollersConfigured = append(result.ResourcePollersConfigured, configured...)
					}
				}
			}
		} else {
			state.RecordResourceError("discovery", err)
		}
	}
	result.NextDiscoveryAt = state.ApplicationSchedule.NextDiscoveryAt

	appliedSamples := ApplyApplicationSamples(state, opts.Samples, now)
	result.SamplesApplied = appliedSamples
	telemetrySamples := mergeTelemetrySamples(appliedSamples.TelemetrySamples, opts.TelemetrySamples)
	for name, samples := range telemetrySamples {
		reporter := state.MirrorUsagePointReporters[name]
		if reporter == nil {
			continue
		}
		for _, sample := range samples {
			reporter.AddSample(sample)
		}
		result.TelemetrySamplesAdded[name] = len(samples)
	}

	controlOptions := opts.ControlOptions
	if controlOptions.Now.IsZero() {
		controlOptions.Now = now
	}
	control, err := ProcessStateControls(ctx, client, state, controlOptions)
	result.Control = control
	addError("control", "", err)
	if control != nil && opts.InverterControlOptions != nil {
		configuration := CalculateInverterConfiguration(control.ActiveLimitSnapshot, *opts.InverterControlOptions)
		result.InverterConfiguration = &configuration
	}
	if control != nil {
		for _, responseErr := range control.ResponseErrors {
			addError("controlResponse", responseErr.Event.MRID, responseErr.Err)
		}
	}

	if opts.ReportDERResources {
		if client == nil {
			addError("derResources", "", ErrClientMissing)
		} else {
			derResult, err := ReportStateDERResources(ctx, client, state, opts.DERResourceOptions)
			result.DERResources = derResult
			addError("derResources", "", err)
		}
	}

	if opts.FlushMirrorTelemetry {
		if client == nil {
			addError("mirrorTelemetry", "", ErrClientMissing)
		} else {
			mirrorResult := flushStateMirrorTelemetry(ctx, client, state, now, opts.MirrorUsagePointListHref, addError)
			result.MirrorTelemetry = mirrorResult
		}
	}

	if opts.MirrorTelemetryCacheDir != "" {
		addError("mirrorTelemetryCache", "", state.SaveMirrorTelemetryCache(opts.MirrorTelemetryCacheDir))
	}

	status := NewApplicationStatusSnapshot(now, result, state)
	state.ApplicationStatus = &status

	if len(result.Errors) == 0 {
		return result, nil
	}
	errs := make([]error, 0, len(result.Errors))
	for _, item := range result.Errors {
		errs = append(errs, item.Err)
	}
	return result, errors.Join(errs...)
}

func shouldAutoRefreshDiscovery(schedule *ApplicationStepSchedule, now time.Time, enabled bool) bool {
	if !enabled {
		return false
	}
	return schedule == nil || schedule.NextDiscoveryAt.IsZero() || !now.Before(schedule.NextDiscoveryAt)
}

func applicationDiscoveryPollRateSeconds(state *State, override int) int {
	if override > 0 {
		return override
	}
	if state != nil && state.DeviceCapability.PollRate > 0 {
		return state.DeviceCapability.PollRate
	}
	return defaultPollRateSeconds
}

func applicationResourcePollerOptions(opts *SEP2ResourcePollerOptions) SEP2ResourcePollerOptions {
	if opts == nil {
		return SEP2ResourcePollerOptions{Start: false}
	}
	return *opts
}

func mergeTelemetrySamples(groups ...map[string][]TelemetrySample) map[string][]TelemetrySample {
	out := map[string][]TelemetrySample{}
	for _, group := range groups {
		for name, samples := range group {
			out[name] = append(out[name], samples...)
		}
	}
	return out
}

func flushStateMirrorTelemetry(ctx context.Context, client *Client, state *State, now time.Time, mirrorUsagePointListHref string, addError func(string, string, error)) MirrorTelemetryStepResult {
	result := MirrorTelemetryStepResult{Reporters: map[string]MirrorTelemetryReporterResult{}}
	if mirrorUsagePointListHref == "" {
		mirrorUsagePointListHref = state.DeviceCapability.MirrorUsagePointLink.Href
	}
	for name, reporter := range state.MirrorUsagePointReporters {
		if reporter == nil {
			continue
		}
		item := MirrorTelemetryReporterResult{}
		if reporter.NeedsRebuild() {
			created, err := CreateMirrorUsagePoint(ctx, client, mirrorUsagePointListHref, reporter.MirrorUsagePointDefinition())
			if err != nil {
				addError("mirrorUsagePoint", name, err)
				result.Reporters[name] = item
				continue
			}
			reporter.SetMirrorUsagePoint(created)
			item.Created = true
		}
		count, err := reporter.FlushCompleted(ctx, client, now)
		item.Posted = count
		result.Reporters[name] = item
		addError("mirrorTelemetry", name, err)
	}
	return result
}
