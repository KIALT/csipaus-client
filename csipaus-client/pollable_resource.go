package csipaus

import (
	"context"
	"sync"
	"time"
)

const defaultPollRateSeconds = 300

type PollableResource[T any] struct {
	get                    func(context.Context) (T, error)
	pollRateSeconds        func(T) int
	defaultPollRateSeconds int
	onData                 func(T)
	onError                func(error)
	pollUnit               time.Duration

	mu        sync.Mutex
	timer     *time.Timer
	polling   bool
	pollAgain bool
	ctx       context.Context
	cancel    context.CancelFunc
}

type PollableResourceOptions[T any] struct {
	Get                    func(context.Context) (T, error)
	PollRateSeconds        func(T) int
	DefaultPollRateSeconds int
	OnData                 func(T)
	OnError                func(error)
	PollUnit               time.Duration
	Start                  bool
}

func NewPollableResource[T any](opts PollableResourceOptions[T]) *PollableResource[T] {
	defaultRate := opts.DefaultPollRateSeconds
	if defaultRate <= 0 {
		defaultRate = defaultPollRateSeconds
	}
	pollUnit := opts.PollUnit
	if pollUnit <= 0 {
		pollUnit = time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	resource := &PollableResource[T]{
		get:                    opts.Get,
		pollRateSeconds:        opts.PollRateSeconds,
		defaultPollRateSeconds: defaultRate,
		onData:                 opts.OnData,
		onError:                opts.OnError,
		pollUnit:               pollUnit,
		ctx:                    ctx,
		cancel:                 cancel,
	}
	if opts.Start {
		go resource.PollNow()
	}
	return resource
}

func (p *PollableResource[T]) PollNow() {
	if p == nil || p.get == nil {
		return
	}
	if !p.beginPoll() {
		return
	}
	response, err := p.get(p.ctx)
	if p.ctx.Err() != nil {
		p.finishPoll(0, false)
		return
	}
	nextPollRateSeconds := p.defaultPollRateSeconds
	if err != nil {
		if p.onError != nil {
			p.onError(err)
		}
	} else {
		if p.onData != nil {
			p.onData(response)
		}
		if p.pollRateSeconds != nil {
			if rate := p.pollRateSeconds(response); rate > 0 {
				nextPollRateSeconds = rate
			}
		}
	}
	p.finishPoll(time.Duration(nextPollRateSeconds)*p.pollUnit, true)
}

func (p *PollableResource[T]) Destroy() {
	if p == nil {
		return
	}
	p.cancel()
	p.stopTimer()
}

func (p *PollableResource[T]) beginPoll() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ctx.Err() != nil {
		return false
	}
	if p.polling {
		p.pollAgain = true
		return false
	}
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	p.polling = true
	return true
}

func (p *PollableResource[T]) finishPoll(after time.Duration, schedule bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.polling = false
	if !schedule || p.ctx.Err() != nil {
		p.pollAgain = false
		return
	}
	if p.pollAgain {
		p.pollAgain = false
		after = 0
	}
	p.timer = time.AfterFunc(after, p.PollNow)
}

func (p *PollableResource[T]) stopTimer() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
}
