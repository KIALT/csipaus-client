package csipaus

import (
	"context"
	"errors"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

var (
	ErrStateMissing                = errors.New("csipaus state missing")
	ErrPollableResourceHrefMissing = errors.New("pollable resource href missing")
)

type SEP2ResourcePollerOptions struct {
	DefaultPollRateSeconds int
	PollUnit               time.Duration
	Start                  bool
}

func ConfigureTimePoller(client *Client, state *State, href string, opts SEP2ResourcePollerOptions) (*PollableResource[models.Time], error) {
	if client == nil {
		return nil, ErrClientMissing
	}
	if state == nil {
		return nil, ErrStateMissing
	}
	state.EnsureRuntimeState()
	if href == "" {
		href = state.DeviceCapability.TimeLink.Href
	}
	if href == "" {
		return nil, ErrPollableResourceHrefMissing
	}
	poller := NewPollableResource(PollableResourceOptions[models.Time]{
		Get: func(ctx context.Context) (models.Time, error) {
			var value models.Time
			if err := client.GetXML(ctx, href, &value); err != nil {
				return models.Time{}, err
			}
			return value, nil
		},
		PollRateSeconds:        func(value models.Time) int { return value.PollRate },
		DefaultPollRateSeconds: opts.DefaultPollRateSeconds,
		PollUnit:               opts.PollUnit,
		OnData: func(value models.Time) {
			state.Time = &value
			state.RecordResourceUpdate("time", "polled Time")
		},
		OnError: func(err error) {
			state.RecordResourceError("time", err)
		},
	})
	state.SetPollableResource("time", poller)
	if opts.Start {
		go poller.PollNow()
	}
	return poller, nil
}

func ConfigureRegistrationPoller(client *Client, state *State, href string, opts SEP2ResourcePollerOptions) (*PollableResource[models.Registration], error) {
	if client == nil {
		return nil, ErrClientMissing
	}
	if state == nil {
		return nil, ErrStateMissing
	}
	state.EnsureRuntimeState()
	if href == "" {
		href = state.EndDevice.RegistrationLink.Href
	}
	if href == "" {
		return nil, ErrPollableResourceHrefMissing
	}
	poller := NewPollableResource(PollableResourceOptions[models.Registration]{
		Get: func(ctx context.Context) (models.Registration, error) {
			var value models.Registration
			if err := client.GetXML(ctx, href, &value); err != nil {
				return models.Registration{}, err
			}
			return value, nil
		},
		PollRateSeconds:        func(value models.Registration) int { return value.PollRate },
		DefaultPollRateSeconds: opts.DefaultPollRateSeconds,
		PollUnit:               opts.PollUnit,
		OnData: func(value models.Registration) {
			state.Registration = &value
			state.RecordResourceUpdate("registration", "polled Registration")
		},
		OnError: func(err error) {
			state.RecordResourceError("registration", err)
		},
	})
	state.SetPollableResource("registration", poller)
	if opts.Start {
		go poller.PollNow()
	}
	return poller, nil
}

func ConfigureMirrorUsagePointListPoller(client *Client, state *State, href string, opts SEP2ResourcePollerOptions) (*PollableResource[models.MirrorUsagePointList], error) {
	if client == nil {
		return nil, ErrClientMissing
	}
	if state == nil {
		return nil, ErrStateMissing
	}
	state.EnsureRuntimeState()
	if href == "" {
		href = state.DeviceCapability.MirrorUsagePointLink.Href
	}
	if href == "" {
		return nil, ErrPollableResourceHrefMissing
	}
	poller := NewPollableResource(PollableResourceOptions[models.MirrorUsagePointList]{
		Get: func(ctx context.Context) (models.MirrorUsagePointList, error) {
			var value models.MirrorUsagePointList
			if err := client.GetXML(ctx, href, &value); err != nil {
				return models.MirrorUsagePointList{}, err
			}
			return value, nil
		},
		PollRateSeconds:        func(value models.MirrorUsagePointList) int { return value.PollRate },
		DefaultPollRateSeconds: opts.DefaultPollRateSeconds,
		PollUnit:               opts.PollUnit,
		OnData: func(value models.MirrorUsagePointList) {
			state.SyncMirrorUsagePointList(value)
			state.RecordResourceUpdate("mirrorUsagePointList", "polled MirrorUsagePointList")
		},
		OnError: func(err error) {
			state.RecordResourceError("mirrorUsagePointList", err)
		},
	})
	state.SetPollableResource("mirrorUsagePointList", poller)
	if opts.Start {
		go poller.PollNow()
	}
	return poller, nil
}

func ConfigureDERCapabilityPoller(client *Client, state *State, href string, opts SEP2ResourcePollerOptions) (*PollableResource[models.DERCapability], error) {
	if client == nil {
		return nil, ErrClientMissing
	}
	if state == nil {
		return nil, ErrStateMissing
	}
	state.EnsureRuntimeState()
	if href == "" && state.DER != nil {
		href = state.DER.DERCapabilityLink.Href
	}
	if href == "" {
		return nil, ErrPollableResourceHrefMissing
	}
	poller := NewPollableResource(PollableResourceOptions[models.DERCapability]{
		Get: func(ctx context.Context) (models.DERCapability, error) {
			var value models.DERCapability
			if err := client.GetXML(ctx, href, &value); err != nil {
				return models.DERCapability{}, err
			}
			return value, nil
		},
		PollRateSeconds:        func(value models.DERCapability) int { return value.PollRate },
		DefaultPollRateSeconds: opts.DefaultPollRateSeconds,
		PollUnit:               opts.PollUnit,
		OnData: func(value models.DERCapability) {
			state.DERCapability = &value
			state.RecordResourceUpdate("derCapability", "polled DERCapability")
		},
		OnError: func(err error) {
			state.RecordResourceError("derCapability", err)
		},
	})
	state.SetPollableResource("derCapability", poller)
	if opts.Start {
		go poller.PollNow()
	}
	return poller, nil
}

func ConfigureDERSettingsPoller(client *Client, state *State, href string, opts SEP2ResourcePollerOptions) (*PollableResource[models.DERSettings], error) {
	if client == nil {
		return nil, ErrClientMissing
	}
	if state == nil {
		return nil, ErrStateMissing
	}
	state.EnsureRuntimeState()
	if href == "" && state.DER != nil {
		href = state.DER.DERSettingsLink.Href
	}
	if href == "" {
		return nil, ErrPollableResourceHrefMissing
	}
	poller := NewPollableResource(PollableResourceOptions[models.DERSettings]{
		Get: func(ctx context.Context) (models.DERSettings, error) {
			var value models.DERSettings
			if err := client.GetXML(ctx, href, &value); err != nil {
				return models.DERSettings{}, err
			}
			return value, nil
		},
		PollRateSeconds:        func(value models.DERSettings) int { return value.PollRate },
		DefaultPollRateSeconds: opts.DefaultPollRateSeconds,
		PollUnit:               opts.PollUnit,
		OnData: func(value models.DERSettings) {
			state.DERSettings = &value
			state.RecordResourceUpdate("derSettings", "polled DERSettings")
		},
		OnError: func(err error) {
			state.RecordResourceError("derSettings", err)
		},
	})
	state.SetPollableResource("derSettings", poller)
	if opts.Start {
		go poller.PollNow()
	}
	return poller, nil
}

func ConfigureDERStatusPoller(client *Client, state *State, href string, opts SEP2ResourcePollerOptions) (*PollableResource[models.DERStatus], error) {
	if client == nil {
		return nil, ErrClientMissing
	}
	if state == nil {
		return nil, ErrStateMissing
	}
	state.EnsureRuntimeState()
	if href == "" && state.DER != nil {
		href = state.DER.DERStatusLink.Href
	}
	if href == "" {
		return nil, ErrPollableResourceHrefMissing
	}
	poller := NewPollableResource(PollableResourceOptions[models.DERStatus]{
		Get: func(ctx context.Context) (models.DERStatus, error) {
			var value models.DERStatus
			if err := client.GetXML(ctx, href, &value); err != nil {
				return models.DERStatus{}, err
			}
			return value, nil
		},
		PollRateSeconds:        func(value models.DERStatus) int { return value.PollRate },
		DefaultPollRateSeconds: opts.DefaultPollRateSeconds,
		PollUnit:               opts.PollUnit,
		OnData: func(value models.DERStatus) {
			state.DERStatus = &value
			state.RecordResourceUpdate("derStatus", "polled DERStatus")
		},
		OnError: func(err error) {
			state.RecordResourceError("derStatus", err)
		},
	})
	state.SetPollableResource("derStatus", poller)
	if opts.Start {
		go poller.PollNow()
	}
	return poller, nil
}

func ConfigureDERAvailabilityPoller(client *Client, state *State, href string, opts SEP2ResourcePollerOptions) (*PollableResource[models.DERAvailability], error) {
	if client == nil {
		return nil, ErrClientMissing
	}
	if state == nil {
		return nil, ErrStateMissing
	}
	state.EnsureRuntimeState()
	if href == "" && state.DER != nil {
		href = state.DER.DERAvailabilityLink.Href
	}
	if href == "" {
		return nil, ErrPollableResourceHrefMissing
	}
	poller := NewPollableResource(PollableResourceOptions[models.DERAvailability]{
		Get: func(ctx context.Context) (models.DERAvailability, error) {
			var value models.DERAvailability
			if err := client.GetXML(ctx, href, &value); err != nil {
				return models.DERAvailability{}, err
			}
			return value, nil
		},
		PollRateSeconds:        func(value models.DERAvailability) int { return value.PollRate },
		DefaultPollRateSeconds: opts.DefaultPollRateSeconds,
		PollUnit:               opts.PollUnit,
		OnData: func(value models.DERAvailability) {
			state.DERAvailability = &value
			state.RecordResourceUpdate("derAvailability", "polled DERAvailability")
		},
		OnError: func(err error) {
			state.RecordResourceError("derAvailability", err)
		},
	})
	state.SetPollableResource("derAvailability", poller)
	if opts.Start {
		go poller.PollNow()
	}
	return poller, nil
}

func ConfigureDERResourcePollers(client *Client, state *State, opts SEP2ResourcePollerOptions) ([]string, error) {
	if client == nil {
		return nil, ErrClientMissing
	}
	if state == nil {
		return nil, ErrStateMissing
	}
	state.EnsureRuntimeState()
	if state.DER == nil {
		return nil, ErrDERResourceMissing
	}
	configured := []string{}
	errs := []error{}
	if state.DER.DERCapabilityLink.Href != "" {
		if _, err := ConfigureDERCapabilityPoller(client, state, "", opts); err != nil {
			errs = append(errs, err)
		} else {
			configured = append(configured, "derCapability")
		}
	}
	if state.DER.DERSettingsLink.Href != "" {
		if _, err := ConfigureDERSettingsPoller(client, state, "", opts); err != nil {
			errs = append(errs, err)
		} else {
			configured = append(configured, "derSettings")
		}
	}
	if state.DER.DERStatusLink.Href != "" {
		if _, err := ConfigureDERStatusPoller(client, state, "", opts); err != nil {
			errs = append(errs, err)
		} else {
			configured = append(configured, "derStatus")
		}
	}
	if state.DER.DERAvailabilityLink.Href != "" {
		if _, err := ConfigureDERAvailabilityPoller(client, state, "", opts); err != nil {
			errs = append(errs, err)
		} else {
			configured = append(configured, "derAvailability")
		}
	}
	return configured, errors.Join(errs...)
}
