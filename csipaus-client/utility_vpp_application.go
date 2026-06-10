package csipaus

import "time"

type UtilityVPPApplicationOptions struct {
	Client                                  *Client
	State                                   *State
	DeviceCapabilityHref                    string
	ConnectionPointID                       string
	DiscoveryCacheDir                       string
	MirrorTelemetryCacheDir                 string
	FixedDefaultLimits                      FixedDefaultLimits
	ResponseRetryDelay                      time.Duration
	InverterControlOptions                  *InverterControlOptions
	ResourcePollerOptions                   *SEP2ResourcePollerOptions
	OutputOptions                           ApplicationOutputOptions
	Interval                                time.Duration
	Now                                     func() time.Time
	OnStep                                  func(ApplicationRunnerStepResult)
	StopOnStepError                         bool
	DestroyStateOnStop                      bool
	RunImmediately                          bool
	ContinueAfterCancel                     bool
	DisableDefaultMirrorUsagePointReporters bool
}

type UtilityVPPApplicationFileOptions struct {
	ClientOptions      FileClientOptions
	ApplicationOptions UtilityVPPApplicationOptions
}

func NewUtilityVPPApplicationStepOptions(opts UtilityVPPApplicationOptions) ApplicationStepOptions {
	step := ApplicationStepOptions{
		AutoRefreshDiscovery:     true,
		ConfigureResourcePollers: true,
		ResourcePollerOptions:    opts.ResourcePollerOptions,
		DeviceCapabilityHref:     opts.DeviceCapabilityHref,
		DiscoveryOptions: DiscoveryOptions{
			RegisterEndDevice:  true,
			PutConnectionPoint: opts.ConnectionPointID != "",
			ConnectionPointID:  opts.ConnectionPointID,
			CacheDir:           opts.DiscoveryCacheDir,
		},
		ControlOptions: ControlProcessingOptions{
			FixedDefaultLimits:         opts.FixedDefaultLimits,
			ResponseRetryDelay:         opts.ResponseRetryDelay,
			ResponseRetryUntilDeadline: true,
		},
		InverterControlOptions:   cloneInverterControlOptions(opts.InverterControlOptions),
		ReportDERResources:       true,
		FlushMirrorTelemetry:     true,
		LoadMirrorTelemetryCache: opts.MirrorTelemetryCacheDir != "",
		MirrorTelemetryCacheDir:  opts.MirrorTelemetryCacheDir,
	}
	return step
}

func NewUtilityVPPApplicationRunner(opts UtilityVPPApplicationOptions) (*ApplicationRunner, error) {
	if opts.Client == nil {
		return nil, ErrClientMissing
	}
	state := opts.State
	if state == nil {
		state = NewState()
	} else {
		state.EnsureRuntimeState()
	}
	if !opts.DisableDefaultMirrorUsagePointReporters {
		if err := opts.Client.ConfigureDefaultMirrorUsagePointReporters(state); err != nil {
			return nil, err
		}
	}
	return NewApplicationRunner(ApplicationRunnerOptions{
		Client:              opts.Client,
		State:               state,
		StepOptions:         NewUtilityVPPApplicationStepOptions(opts),
		OutputOptions:       opts.OutputOptions,
		Interval:            opts.Interval,
		Now:                 opts.Now,
		OnStep:              opts.OnStep,
		StopOnStepError:     opts.StopOnStepError,
		DestroyStateOnStop:  opts.DestroyStateOnStop,
		RunImmediately:      opts.RunImmediately,
		ContinueAfterCancel: opts.ContinueAfterCancel,
	}), nil
}

func NewUtilityVPPApplicationRunnerFromFiles(opts UtilityVPPApplicationFileOptions) (*ApplicationRunner, error) {
	client, err := NewClientFromFiles(opts.ClientOptions)
	if err != nil {
		return nil, err
	}
	appOptions := opts.ApplicationOptions
	appOptions.Client = client
	return NewUtilityVPPApplicationRunner(appOptions)
}

func cloneInverterControlOptions(value *InverterControlOptions) *InverterControlOptions {
	if value == nil {
		return nil
	}
	out := *value
	return &out
}
