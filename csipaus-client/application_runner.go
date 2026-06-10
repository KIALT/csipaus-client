package csipaus

import (
	"context"
	"errors"
	"sync"
	"time"
)

var (
	ErrApplicationRunnerAlreadyStarted = errors.New("csipaus application runner already started")
	ErrApplicationRunnerNotStarted     = errors.New("csipaus application runner not started")
)

type ApplicationRunnerState struct {
	Running         bool      `json:"running"`
	StartedAt       time.Time `json:"startedAt,omitempty"`
	StoppedAt       time.Time `json:"stoppedAt,omitempty"`
	LastStepAt      time.Time `json:"lastStepAt,omitempty"`
	StepCount       int64     `json:"stepCount"`
	LastError       string    `json:"lastError,omitempty"`
	LastOutputError string    `json:"lastOutputError,omitempty"`
}

type ApplicationRunnerOptions struct {
	Client              *Client
	State               *State
	StepOptions         ApplicationStepOptions
	OutputOptions       ApplicationOutputOptions
	Interval            time.Duration
	Now                 func() time.Time
	OnStep              func(ApplicationRunnerStepResult)
	StopOnStepError     bool
	DestroyStateOnStop  bool
	RunImmediately      bool
	ContinueAfterCancel bool
}

type ApplicationRunnerFileOptions struct {
	ClientOptions FileClientOptions
	RunnerOptions ApplicationRunnerOptions
}

type ApplicationRunnerStepResult struct {
	Time    time.Time
	Step    ApplicationStepResult
	Output  ApplicationOutputResult
	StepErr error
	OutErr  error
}

func (r ApplicationRunnerStepResult) Err() error {
	return errors.Join(r.StepErr, r.OutErr)
}

type ApplicationRunner struct {
	client *Client
	state  *State
	opts   ApplicationRunnerOptions

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

func NewApplicationRunner(opts ApplicationRunnerOptions) *ApplicationRunner {
	state := opts.State
	if state == nil {
		state = NewState()
	} else {
		state.EnsureRuntimeState()
	}
	if opts.Interval <= 0 {
		opts.Interval = time.Second
	}
	return &ApplicationRunner{
		client: opts.Client,
		state:  state,
		opts:   opts,
	}
}

func NewApplicationRunnerFromFiles(opts ApplicationRunnerFileOptions) (*ApplicationRunner, error) {
	client, err := NewClientFromFiles(opts.ClientOptions)
	if err != nil {
		return nil, err
	}
	runnerOptions := opts.RunnerOptions
	runnerOptions.Client = client
	return NewApplicationRunner(runnerOptions), nil
}

func (r *ApplicationRunner) State() *State {
	if r == nil {
		return nil
	}
	return r.state
}

func (r *ApplicationRunner) RunOnce(ctx context.Context) ApplicationRunnerStepResult {
	if r == nil {
		return ApplicationRunnerStepResult{}
	}
	now := r.now()
	stepOpts := cloneApplicationStepOptions(r.opts.StepOptions)
	stepOpts.Now = now
	if r.state != nil && r.state.ApplicationInput != nil {
		stepOpts = r.state.ApplicationInput.ApplyToStepOptions(stepOpts)
	}
	outputOpts := r.opts.OutputOptions
	outputOpts.Now = now

	step, stepErr := RunCSIPAUSApplicationStep(ctx, r.client, r.state, stepOpts)
	output, outErr := EmitApplicationStepOutputs(ctx, step, r.state, outputOpts)
	result := ApplicationRunnerStepResult{
		Time:    now,
		Step:    step,
		Output:  output,
		StepErr: stepErr,
		OutErr:  outErr,
	}
	r.recordStepResult(result)
	if r.opts.OnStep != nil {
		r.opts.OnStep(result)
	}
	return result
}

func (r *ApplicationRunner) Start(ctx context.Context) error {
	if r == nil {
		return ErrApplicationRunnerNotStarted
	}
	r.mu.Lock()
	if r.cancel != nil {
		r.mu.Unlock()
		return ErrApplicationRunnerAlreadyStarted
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	r.cancel = cancel
	r.done = done
	r.setRunning(true, r.now())
	r.mu.Unlock()

	go r.loop(runCtx, done)
	return nil
}

func (r *ApplicationRunner) Stop() error {
	if r == nil {
		return ErrApplicationRunnerNotStarted
	}
	r.mu.Lock()
	cancel := r.cancel
	done := r.done
	if cancel == nil || done == nil {
		r.mu.Unlock()
		return nil
	}
	r.cancel = nil
	r.done = nil
	r.mu.Unlock()

	cancel()
	<-done
	return nil
}

func (r *ApplicationRunner) Destroy() error {
	err := r.Stop()
	if errors.Is(err, ErrApplicationRunnerNotStarted) {
		err = nil
	}
	if r != nil && r.opts.DestroyStateOnStop && r.state != nil {
		r.state.Destroy()
	}
	return err
}

func (r *ApplicationRunner) loop(ctx context.Context, done chan struct{}) {
	defer func() {
		r.mu.Lock()
		if r.done == done {
			r.cancel = nil
			r.done = nil
		}
		r.mu.Unlock()
	}()
	defer close(done)
	defer r.setRunning(false, r.now())
	defer func() {
		if r.opts.DestroyStateOnStop && r.state != nil {
			r.state.Destroy()
		}
	}()

	if r.opts.RunImmediately {
		result := r.RunOnce(ctx)
		if r.shouldStopAfter(result, ctx) {
			return
		}
	}

	timer := time.NewTimer(r.opts.Interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			result := r.RunOnce(ctx)
			if r.shouldStopAfter(result, ctx) {
				return
			}
			timer.Reset(r.opts.Interval)
		}
	}
}

func (r *ApplicationRunner) shouldStopAfter(result ApplicationRunnerStepResult, ctx context.Context) bool {
	if ctx.Err() != nil && !r.opts.ContinueAfterCancel {
		return true
	}
	return r.opts.StopOnStepError && result.Err() != nil
}

func (r *ApplicationRunner) now() time.Time {
	if r != nil && r.opts.Now != nil {
		return r.opts.Now()
	}
	return time.Now()
}

func (r *ApplicationRunner) setRunning(running bool, at time.Time) {
	if r == nil || r.state == nil {
		return
	}
	r.state.EnsureRuntimeState()
	if at.IsZero() {
		at = time.Now()
	}
	r.state.ApplicationRunner.Running = running
	if running {
		r.state.ApplicationRunner.StartedAt = at
		r.state.ApplicationRunner.StoppedAt = time.Time{}
	} else {
		r.state.ApplicationRunner.StoppedAt = at
	}
	r.updateStatusRunner()
}

func (r *ApplicationRunner) recordStepResult(result ApplicationRunnerStepResult) {
	if r == nil || r.state == nil {
		return
	}
	r.state.EnsureRuntimeState()
	r.state.ApplicationRunner.LastStepAt = result.Time
	r.state.ApplicationRunner.StepCount++
	r.state.ApplicationRunner.LastError = errorString(result.StepErr)
	r.state.ApplicationRunner.LastOutputError = errorString(result.OutErr)
	if result.StepErr != nil {
		r.state.RecordResourceError("applicationStep", result.StepErr)
	} else {
		r.state.RecordResourceEvent(ResourceEvent{Time: result.Time, Type: ResourceEventStep, Resource: "applicationStep", Message: "completed application step"})
	}
	if result.OutErr != nil {
		r.state.RecordResourceError("applicationOutput", result.OutErr)
	}
	r.updateStatusRunner()
}

func (r *ApplicationRunner) updateStatusRunner() {
	if r == nil || r.state == nil || r.state.ApplicationStatus == nil || r.state.ApplicationRunner == nil {
		return
	}
	r.state.ApplicationStatus.Runner = *r.state.ApplicationRunner
	r.state.ApplicationStatus.ResourceEvents = r.state.ResourceEventSnapshot()
}

func cloneApplicationStepOptions(opts ApplicationStepOptions) ApplicationStepOptions {
	out := opts
	if opts.InverterControlOptions != nil {
		inverterOptions := *opts.InverterControlOptions
		out.InverterControlOptions = &inverterOptions
	}
	if opts.ResourcePollerOptions != nil {
		resourcePollerOptions := *opts.ResourcePollerOptions
		out.ResourcePollerOptions = &resourcePollerOptions
	}
	out.Samples = mergeApplicationSamples(ApplicationSamples{}, opts.Samples)
	out.TelemetrySamples = cloneTelemetrySampleMap(opts.TelemetrySamples)
	return out
}
