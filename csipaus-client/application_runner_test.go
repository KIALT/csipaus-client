package csipaus

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestApplicationRunnerRunOnceEmitsOutputsAndRecordsState(t *testing.T) {
	state := NewState()
	exportLimit := 1000.0
	publisher := &recordingPublisher{}
	metrics := &recordingMetricsWriter{}
	runner := NewApplicationRunner(ApplicationRunnerOptions{
		State: state,
		StepOptions: ApplicationStepOptions{
			ControlOptions: ControlProcessingOptions{
				FixedDefaultLimits: FixedDefaultLimits{ExportLimitWatts: &exportLimit},
			},
		},
		OutputOptions: ApplicationOutputOptions{
			ActiveLimitPublisher: publisher,
			ActiveLimitTopic:     "active-limit",
			StatusPublisher:      publisher,
			StatusTopic:          "status",
			MetricsWriter:        metrics,
		},
		Now: func() time.Time { return time.Unix(1000, 0).UTC() },
	})

	result := runner.RunOnce(context.Background())
	if result.Err() != nil {
		t.Fatal(result.Err())
	}
	if state.ApplicationRunner.StepCount != 1 || !state.ApplicationRunner.LastStepAt.Equal(time.Unix(1000, 0).UTC()) {
		t.Fatalf("runner state = %#v", state.ApplicationRunner)
	}
	if state.ApplicationRunner.LastError != "" || state.ApplicationRunner.LastOutputError != "" {
		t.Fatalf("runner errors = %#v", state.ApplicationRunner)
	}
	if len(publisher.messages) != 2 {
		t.Fatalf("published messages = %#v", publisher.messages)
	}
	if len(metrics.points) != 1 {
		t.Fatalf("metric points = %#v", metrics.points)
	}
	assertMetricPoint(t, metrics.points[0], "activeControlLimit", "fixedDefault", "opModExpLimW", 1000.0)
	if state.ApplicationStatus == nil || !statusHasResourceEvent(*state.ApplicationStatus, ResourceEventStep, "applicationStep") {
		t.Fatalf("status events = %#v", state.ApplicationStatus)
	}
}

func TestApplicationRunnerStatusIncludesOutputErrorEvent(t *testing.T) {
	state := NewState()
	exportLimit := 1000.0
	runner := NewApplicationRunner(ApplicationRunnerOptions{
		State: state,
		StepOptions: ApplicationStepOptions{
			ControlOptions: ControlProcessingOptions{
				FixedDefaultLimits: FixedDefaultLimits{ExportLimitWatts: &exportLimit},
			},
		},
		OutputOptions: ApplicationOutputOptions{
			ActiveLimitPublisher: &recordingPublisher{err: errors.New("publish failed")},
			ActiveLimitTopic:     "active-limit",
		},
		Now: func() time.Time { return time.Unix(1000, 0).UTC() },
	})
	result := runner.RunOnce(context.Background())
	if result.OutErr == nil {
		t.Fatalf("expected output error, result=%#v", result)
	}
	if state.ApplicationStatus == nil || !statusHasResourceEvent(*state.ApplicationStatus, ResourceEventError, "applicationOutput") {
		t.Fatalf("status events = %#v", state.ApplicationStatus)
	}
}

func TestApplicationRunnerStartStopLifecycle(t *testing.T) {
	state := NewState()
	var mu sync.Mutex
	steps := 0
	ctx, cancel := context.WithCancel(context.Background())
	twoSteps := make(chan struct{})
	runner := NewApplicationRunner(ApplicationRunnerOptions{
		State:          state,
		Interval:       time.Millisecond,
		RunImmediately: true,
		OnStep: func(result ApplicationRunnerStepResult) {
			mu.Lock()
			steps++
			if steps == 2 {
				cancel()
				close(twoSteps)
			}
			mu.Unlock()
		},
	})
	if err := runner.Start(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-twoSteps:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for two runner steps")
	}
	if err := runner.Stop(); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	gotSteps := steps
	mu.Unlock()
	if gotSteps != 2 {
		t.Fatalf("steps = %d, want 2", gotSteps)
	}
	if state.ApplicationRunner.Running {
		t.Fatalf("runner should be stopped: %#v", state.ApplicationRunner)
	}
	if state.ApplicationRunner.StepCount != 2 || state.ApplicationRunner.StoppedAt.IsZero() {
		t.Fatalf("runner state = %#v", state.ApplicationRunner)
	}
}

func TestApplicationRunnerDestroyDestroysStatePollers(t *testing.T) {
	state := NewState()
	poller := &recordingPoller{}
	state.SetPollableResource("discovery", poller)
	runner := NewApplicationRunner(ApplicationRunnerOptions{
		State:              state,
		DestroyStateOnStop: true,
	})
	if err := runner.Destroy(); err != nil {
		t.Fatal(err)
	}
	if !poller.destroyed {
		t.Fatal("poller was not destroyed")
	}
	if len(state.PollableResources) != 0 {
		t.Fatalf("pollable resources = %#v", state.PollableResources)
	}
}

func TestApplicationRunnerStopOnStepError(t *testing.T) {
	state := NewState()
	ctx := context.Background()
	runner := NewApplicationRunner(ApplicationRunnerOptions{
		State:           state,
		Interval:        time.Millisecond,
		RunImmediately:  true,
		StopOnStepError: true,
		StepOptions: ApplicationStepOptions{
			ReportDERResources: true,
		},
	})
	if err := runner.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := runner.Stop(); err != nil {
		t.Fatal(err)
	}
	if state.ApplicationRunner.StepCount != 1 {
		t.Fatalf("step count = %d", state.ApplicationRunner.StepCount)
	}
	if state.ApplicationRunner.LastError != ErrClientMissing.Error() {
		t.Fatalf("last error = %q", state.ApplicationRunner.LastError)
	}
}

func TestApplicationRunnerCanRestartAfterNaturalStop(t *testing.T) {
	state := NewState()
	steps := make(chan struct{}, 2)
	runner := NewApplicationRunner(ApplicationRunnerOptions{
		State:           state,
		Interval:        time.Hour,
		RunImmediately:  true,
		StopOnStepError: true,
		StepOptions: ApplicationStepOptions{
			ReportDERResources: true,
		},
		OnStep: func(result ApplicationRunnerStepResult) {
			steps <- struct{}{}
		},
	})
	if err := runner.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitForStep(t, steps)
	restartRunner(t, runner)
	waitForStep(t, steps)
	if err := runner.Stop(); err != nil {
		t.Fatal(err)
	}
	if state.ApplicationRunner.StepCount != 2 {
		t.Fatalf("step count = %d", state.ApplicationRunner.StepCount)
	}
}

type recordingPoller struct {
	destroyed bool
}

func (p *recordingPoller) Destroy() {
	p.destroyed = true
}

func waitForStep(t *testing.T, steps <-chan struct{}) {
	t.Helper()
	select {
	case <-steps:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for runner step")
	}
}

func restartRunner(t *testing.T, runner *ApplicationRunner) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		err := runner.Start(context.Background())
		if err == nil {
			return
		}
		if !errors.Is(err, ErrApplicationRunnerAlreadyStarted) {
			t.Fatalf("restart runner: %v", err)
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("timed out waiting for runner restart")
}

func statusHasResourceEvent(status ApplicationStatusSnapshot, eventType ResourceEventType, resource string) bool {
	for _, event := range status.ResourceEvents {
		if event.Type == eventType && event.Resource == resource {
			return true
		}
	}
	return false
}
