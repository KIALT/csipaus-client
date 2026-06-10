package csipaus

import "sync"

type ApplicationInputState struct {
	mu sync.Mutex

	latestSite *SiteSample
	latestDER  *DERSample
	pending    ApplicationSamples
}

func NewApplicationInputState() *ApplicationInputState {
	return &ApplicationInputState{}
}

func (s *State) SetSiteSample(sample SiteSample) {
	if s == nil {
		return
	}
	s.EnsureRuntimeState()
	s.ApplicationInput.SetSiteSample(sample)
}

func (s *State) SetDERSample(sample DERSample) {
	if s == nil {
		return
	}
	s.EnsureRuntimeState()
	s.ApplicationInput.SetDERSample(sample)
}

func (s *State) AddTelemetrySamples(name string, samples []TelemetrySample) {
	if s == nil {
		return
	}
	s.EnsureRuntimeState()
	s.ApplicationInput.AddTelemetrySamples(name, samples)
}

func (i *ApplicationInputState) SetSiteSample(sample SiteSample) {
	if i == nil {
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	copied := cloneSiteSample(sample)
	i.latestSite = &copied
	i.pending.Site = &copied
}

func (i *ApplicationInputState) SetDERSample(sample DERSample) {
	if i == nil {
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	copied := cloneDERSample(sample)
	i.latestDER = &copied
	i.pending.DER = &copied
}

func (i *ApplicationInputState) AddTelemetrySamples(name string, samples []TelemetrySample) {
	if i == nil || name == "" || len(samples) == 0 {
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.pending.ExtraTelemetry == nil {
		i.pending.ExtraTelemetry = map[string][]TelemetrySample{}
	}
	i.pending.ExtraTelemetry[name] = append(i.pending.ExtraTelemetry[name], cloneTelemetrySamples(samples)...)
}

func (i *ApplicationInputState) ApplyToStepOptions(opts ApplicationStepOptions) ApplicationStepOptions {
	if i == nil {
		return opts
	}
	i.mu.Lock()
	defer i.mu.Unlock()

	opts.Samples = mergeApplicationSamples(opts.Samples, i.pending)
	i.pending = ApplicationSamples{}
	if i.latestSite != nil && i.latestSite.RealPowerWatts != nil {
		opts = ensureInverterControlOptions(opts)
		opts.InverterControlOptions.SiteWatts = *i.latestSite.RealPowerWatts
	}
	if i.latestDER != nil && i.latestDER.RealPowerWatts != nil {
		opts = ensureInverterControlOptions(opts)
		opts.InverterControlOptions.SolarWatts = *i.latestDER.RealPowerWatts
	}
	return opts
}

func (i *ApplicationInputState) LatestSamples() ApplicationSamples {
	if i == nil {
		return ApplicationSamples{}
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	out := ApplicationSamples{}
	if i.latestSite != nil {
		site := cloneSiteSample(*i.latestSite)
		out.Site = &site
	}
	if i.latestDER != nil {
		der := cloneDERSample(*i.latestDER)
		out.DER = &der
	}
	return out
}

func mergeApplicationSamples(base ApplicationSamples, extra ApplicationSamples) ApplicationSamples {
	out := cloneApplicationSamples(base)
	if extra.Site != nil {
		site := cloneSiteSample(*extra.Site)
		out.Site = &site
	}
	if extra.DER != nil {
		der := cloneDERSample(*extra.DER)
		out.DER = &der
	}
	if extra.SiteReporter != "" {
		out.SiteReporter = extra.SiteReporter
	}
	if extra.DERReporter != "" {
		out.DERReporter = extra.DERReporter
	}
	if len(extra.ExtraTelemetry) > 0 {
		out.ExtraTelemetry = cloneTelemetrySampleMap(out.ExtraTelemetry)
		for name, samples := range extra.ExtraTelemetry {
			out.ExtraTelemetry[name] = append(out.ExtraTelemetry[name], cloneTelemetrySamples(samples)...)
		}
	}
	return out
}

func cloneApplicationSamples(samples ApplicationSamples) ApplicationSamples {
	out := ApplicationSamples{
		SiteReporter: samples.SiteReporter,
		DERReporter:  samples.DERReporter,
	}
	if samples.Site != nil {
		site := cloneSiteSample(*samples.Site)
		out.Site = &site
	}
	if samples.DER != nil {
		der := cloneDERSample(*samples.DER)
		out.DER = &der
	}
	out.ExtraTelemetry = cloneTelemetrySampleMap(samples.ExtraTelemetry)
	if len(out.ExtraTelemetry) == 0 {
		out.ExtraTelemetry = nil
	}
	return out
}

func cloneSiteSample(sample SiteSample) SiteSample {
	return SiteSample{
		Time:             sample.Time,
		RealPowerWatts:   clonePtr(sample.RealPowerWatts),
		ReactivePowerVar: clonePtr(sample.ReactivePowerVar),
		VoltageVolts:     clonePtr(sample.VoltageVolts),
		FrequencyHz:      clonePtr(sample.FrequencyHz),
	}
}

func cloneDERSample(sample DERSample) DERSample {
	return DERSample{
		Time:                  sample.Time,
		RealPowerWatts:        clonePtr(sample.RealPowerWatts),
		ReactivePowerVar:      clonePtr(sample.ReactivePowerVar),
		ApparentPowerVA:       clonePtr(sample.ApparentPowerVA),
		VoltageVolts:          clonePtr(sample.VoltageVolts),
		FrequencyHz:           clonePtr(sample.FrequencyHz),
		StateOfChargePercent:  clonePtr(sample.StateOfChargePercent),
		Connected:             clonePtr(sample.Connected),
		Available:             clonePtr(sample.Available),
		Operating:             clonePtr(sample.Operating),
		Faulted:               clonePtr(sample.Faulted),
		OperationalModeStatus: clonePtr(sample.OperationalModeStatus),
		StorageModeStatus:     clonePtr(sample.StorageModeStatus),
	}
}

func clonePtr[T any](value *T) *T {
	if value == nil {
		return nil
	}
	out := *value
	return &out
}

func ensureInverterControlOptions(opts ApplicationStepOptions) ApplicationStepOptions {
	if opts.InverterControlOptions == nil {
		opts.InverterControlOptions = &InverterControlOptions{}
	}
	return opts
}

func cloneTelemetrySampleMap(values map[string][]TelemetrySample) map[string][]TelemetrySample {
	out := map[string][]TelemetrySample{}
	for name, samples := range values {
		out[name] = cloneTelemetrySamples(samples)
	}
	return out
}
