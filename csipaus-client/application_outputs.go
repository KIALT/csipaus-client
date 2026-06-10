package csipaus

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

type MessagePublisher interface {
	PublishMessage(ctx context.Context, topic string, payload []byte) error
}

type MetricsWriter interface {
	WriteMetricPoint(ctx context.Context, point MetricPoint) error
}

type MetricPoint struct {
	Measurement string
	Time        time.Time
	Tags        map[string]string
	Fields      map[string]any
}

type ApplicationOutputOptions struct {
	Now                  time.Time
	ActiveLimitPublisher MessagePublisher
	ActiveLimitTopic     string
	StatusPublisher      MessagePublisher
	StatusTopic          string
	MetricsWriter        MetricsWriter
}

type ApplicationOutputResult struct {
	ActiveLimitPublished bool
	StatusPublished      bool
	MetricPoints         []MetricPoint
	Errors               []ApplicationOutputError
}

type ApplicationOutputError struct {
	Stage string
	Err   error
}

func EmitApplicationStepOutputs(ctx context.Context, result ApplicationStepResult, state *State, opts ApplicationOutputOptions) (ApplicationOutputResult, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	out := ApplicationOutputResult{}
	addError := func(stage string, err error) {
		if err != nil {
			out.Errors = append(out.Errors, ApplicationOutputError{Stage: stage, Err: err})
		}
	}

	active := activeLimitSnapshotForOutput(result, state)
	if opts.ActiveLimitPublisher != nil && opts.ActiveLimitTopic != "" && !active.Empty() {
		err := PublishActiveControlLimitSnapshot(ctx, opts.ActiveLimitPublisher, opts.ActiveLimitTopic, active)
		out.ActiveLimitPublished = err == nil
		addError("publishActiveControlLimit", err)
	}

	status := applicationStatusSnapshotForOutput(now, result, state)
	if opts.StatusPublisher != nil && opts.StatusTopic != "" {
		err := PublishApplicationStatusSnapshot(ctx, opts.StatusPublisher, opts.StatusTopic, status)
		out.StatusPublished = err == nil
		addError("publishApplicationStatus", err)
	}

	if opts.MetricsWriter != nil {
		points := BuildApplicationMetricPoints(now, active, result.InverterConfiguration)
		for _, point := range points {
			out.MetricPoints = append(out.MetricPoints, point)
			addError("writeMetricPoint", opts.MetricsWriter.WriteMetricPoint(ctx, point))
		}
	}

	if len(out.Errors) == 0 {
		return out, nil
	}
	errs := make([]error, 0, len(out.Errors))
	for _, item := range out.Errors {
		errs = append(errs, item.Err)
	}
	return out, errors.Join(errs...)
}

func PublishActiveControlLimitSnapshot(ctx context.Context, publisher MessagePublisher, topic string, snapshot ActiveControlLimitSnapshot) error {
	payload, err := snapshot.JSON()
	if err != nil {
		return err
	}
	return publisher.PublishMessage(ctx, topic, payload)
}

func PublishApplicationStatusSnapshot(ctx context.Context, publisher MessagePublisher, topic string, snapshot ApplicationStatusSnapshot) error {
	payload, err := snapshot.JSON()
	if err != nil {
		return err
	}
	return publisher.PublishMessage(ctx, topic, payload)
}

func BuildApplicationMetricPoints(at time.Time, active ActiveControlLimitSnapshot, inverter *InverterConfiguration) []MetricPoint {
	points := BuildActiveControlLimitMetricPoints(at, active)
	if inverter != nil {
		points = append(points, BuildInverterConfigurationMetricPoint(at, *inverter))
	}
	return points
}

func BuildActiveControlLimitMetricPoints(at time.Time, snapshot ActiveControlLimitSnapshot) []MetricPoint {
	points := []MetricPoint{}
	addNumeric := func(name string, limit *NumericControlLimitSnapshot) {
		if limit == nil {
			return
		}
		points = append(points, MetricPoint{
			Measurement: "activeControlLimit",
			Time:        at,
			Tags:        map[string]string{"name": string(limit.Source)},
			Fields:      map[string]any{name: limit.Value},
		})
	}
	addBool := func(name string, limit *BoolControlLimitSnapshot) {
		if limit == nil {
			return
		}
		points = append(points, MetricPoint{
			Measurement: "activeControlLimit",
			Time:        at,
			Tags:        map[string]string{"name": string(limit.Source)},
			Fields:      map[string]any{name: limit.Value},
		})
	}
	addBool("opModConnect", snapshot.OpModConnect)
	addBool("opModEnergize", snapshot.OpModEnergize)
	addNumeric("opModExpLimW", snapshot.OpModExpLimW)
	addNumeric("opModGenLimW", snapshot.OpModGenLimW)
	addNumeric("opModImpLimW", snapshot.OpModImpLimW)
	addNumeric("opModLoadLimW", snapshot.OpModLoadLimW)
	return points
}

func BuildInverterConfigurationMetricPoint(at time.Time, configuration InverterConfiguration) MetricPoint {
	fields := map[string]any{
		"type": configuration.Type,
	}
	switch configuration.Type {
	case InverterConfigurationDisconnect:
		fields["disconnect"] = true
	case InverterConfigurationDeenergize:
		fields["deenergize"] = true
	case InverterConfigurationLimit:
		fields["invertersCount"] = configuration.InvertersCount
		fields["targetSolarWatts"] = configuration.TargetSolarWatts
		fields["targetSolarPowerRatio"] = configuration.TargetSolarPowerRatio
	}
	return MetricPoint{
		Measurement: "inverterControl",
		Time:        at,
		Fields:      fields,
	}
}

func activeLimitSnapshotForOutput(result ApplicationStepResult, state *State) ActiveControlLimitSnapshot {
	if result.Control != nil {
		return result.Control.ActiveLimitSnapshot
	}
	if state != nil && state.ApplicationStatus != nil {
		return state.ApplicationStatus.ActiveControlLimit
	}
	return ActiveControlLimitSnapshot{}
}

func applicationStatusSnapshotForOutput(at time.Time, result ApplicationStepResult, state *State) ApplicationStatusSnapshot {
	if state != nil && state.ApplicationStatus != nil {
		return *state.ApplicationStatus
	}
	return NewApplicationStatusSnapshot(at, result, state)
}

func (p MetricPoint) JSON() ([]byte, error) {
	return json.Marshal(p)
}
