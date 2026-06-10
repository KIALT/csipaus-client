package csipaus

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestEmitApplicationStepOutputsPublishesAndBuildsMetrics(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	publisher := &recordingPublisher{}
	metrics := &recordingMetricsWriter{}
	result := ApplicationStepResult{
		Control: &ControlProcessingResult{ActiveLimitSnapshot: ActiveControlLimitSnapshot{
			OpModConnect: &BoolControlLimitSnapshot{Source: LimitSourceDefault, Value: true},
			OpModExpLimW: &NumericControlLimitSnapshot{Source: LimitSourceActive, Value: 1234.5},
		}},
		InverterConfiguration: &InverterConfiguration{
			Type:                  InverterConfigurationLimit,
			InvertersCount:        2,
			TargetSolarWatts:      900,
			TargetSolarPowerRatio: 0.09,
		},
	}

	output, err := EmitApplicationStepOutputs(context.Background(), result, NewState(), ApplicationOutputOptions{
		Now:                  now,
		ActiveLimitPublisher: publisher,
		ActiveLimitTopic:     "active-limit",
		StatusPublisher:      publisher,
		StatusTopic:          "status",
		MetricsWriter:        metrics,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !output.ActiveLimitPublished || !output.StatusPublished {
		t.Fatalf("publish flags = %#v", output)
	}
	if len(publisher.messages) != 2 {
		t.Fatalf("published messages = %#v", publisher.messages)
	}
	if publisher.messages[0].topic != "active-limit" {
		t.Fatalf("active limit topic = %s", publisher.messages[0].topic)
	}
	var activePayload map[string]map[string]any
	if err := json.Unmarshal(publisher.messages[0].payload, &activePayload); err != nil {
		t.Fatal(err)
	}
	if activePayload["opModExpLimW"]["source"] != string(LimitSourceActive) || activePayload["opModExpLimW"]["value"] != 1234.5 {
		t.Fatalf("active payload = %s", publisher.messages[0].payload)
	}
	if publisher.messages[1].topic != "status" {
		t.Fatalf("status topic = %s", publisher.messages[1].topic)
	}
	var statusPayload map[string]any
	if err := json.Unmarshal(publisher.messages[1].payload, &statusPayload); err != nil {
		t.Fatal(err)
	}
	if statusPayload["activeControlLimit"] == nil || statusPayload["inverterConfiguration"] == nil {
		t.Fatalf("status payload = %s", publisher.messages[1].payload)
	}

	if len(metrics.points) != 3 {
		t.Fatalf("metric points = %#v", metrics.points)
	}
	assertMetricPoint(t, metrics.points[0], "activeControlLimit", "default", "opModConnect", true)
	assertMetricPoint(t, metrics.points[1], "activeControlLimit", "active", "opModExpLimW", 1234.5)
	assertMetricPoint(t, metrics.points[2], "inverterControl", "", "targetSolarWatts", 900.0)
	if len(output.MetricPoints) != len(metrics.points) {
		t.Fatalf("output metric points = %#v", output.MetricPoints)
	}
}

func TestEmitApplicationStepOutputsAggregatesOutputErrors(t *testing.T) {
	errPublish := errors.New("publish failed")
	errMetric := errors.New("metric failed")
	result := ApplicationStepResult{
		Control: &ControlProcessingResult{ActiveLimitSnapshot: ActiveControlLimitSnapshot{
			OpModExpLimW: &NumericControlLimitSnapshot{Source: LimitSourceActive, Value: 1000},
		}},
	}
	output, err := EmitApplicationStepOutputs(context.Background(), result, nil, ApplicationOutputOptions{
		ActiveLimitPublisher: &recordingPublisher{err: errPublish},
		ActiveLimitTopic:     "active-limit",
		MetricsWriter:        &recordingMetricsWriter{err: errMetric},
	})
	if !errors.Is(err, errPublish) || !errors.Is(err, errMetric) {
		t.Fatalf("err = %v", err)
	}
	if len(output.Errors) != 2 {
		t.Fatalf("output errors = %#v", output.Errors)
	}
	if output.Errors[0].Stage != "publishActiveControlLimit" || output.Errors[1].Stage != "writeMetricPoint" {
		t.Fatalf("output error stages = %#v", output.Errors)
	}
}

func TestBuildInverterConfigurationMetricPointForDisconnect(t *testing.T) {
	point := BuildInverterConfigurationMetricPoint(time.Unix(1000, 0).UTC(), InverterConfiguration{
		Type: InverterConfigurationDisconnect,
	})
	if point.Measurement != "inverterControl" || point.Fields["disconnect"] != true {
		t.Fatalf("point = %#v", point)
	}
}

type publishedMessage struct {
	topic   string
	payload []byte
}

type recordingPublisher struct {
	messages []publishedMessage
	err      error
}

func (p *recordingPublisher) PublishMessage(ctx context.Context, topic string, payload []byte) error {
	if p.err != nil {
		return p.err
	}
	p.messages = append(p.messages, publishedMessage{
		topic:   topic,
		payload: append([]byte(nil), payload...),
	})
	return nil
}

type recordingMetricsWriter struct {
	points []MetricPoint
	err    error
}

func (w *recordingMetricsWriter) WriteMetricPoint(ctx context.Context, point MetricPoint) error {
	w.points = append(w.points, point)
	return w.err
}

func assertMetricPoint(t *testing.T, point MetricPoint, measurement string, tagName string, field string, value any) {
	t.Helper()
	if point.Measurement != measurement {
		t.Fatalf("measurement = %s, want %s", point.Measurement, measurement)
	}
	if tagName != "" && point.Tags["name"] != tagName {
		t.Fatalf("tags = %#v, want name=%s", point.Tags, tagName)
	}
	if point.Fields[field] != value {
		t.Fatalf("fields = %#v, want %s=%#v", point.Fields, field, value)
	}
}
