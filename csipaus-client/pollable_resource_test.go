package csipaus

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type pollableTestResponse struct {
	PollRate int
}

func TestPollableResourcePollsAtResponsePollRate(t *testing.T) {
	calls := make(chan int, 3)
	var count atomic.Int32
	poller := NewPollableResource(PollableResourceOptions[pollableTestResponse]{
		Get: func(ctx context.Context) (pollableTestResponse, error) {
			call := int(count.Add(1))
			calls <- call
			return pollableTestResponse{PollRate: 1}, nil
		},
		PollRateSeconds:        func(response pollableTestResponse) int { return response.PollRate },
		DefaultPollRateSeconds: 10,
		PollUnit:               time.Millisecond,
	})
	defer poller.Destroy()

	poller.PollNow()
	expectPollCall(t, calls, 1)
	expectPollCall(t, calls, 2)
}

func TestPollableResourcePollErrorUsesDefaultRate(t *testing.T) {
	calls := make(chan int, 3)
	errorsSeen := make(chan error, 1)
	var count atomic.Int32
	poller := NewPollableResource(PollableResourceOptions[pollableTestResponse]{
		Get: func(ctx context.Context) (pollableTestResponse, error) {
			call := int(count.Add(1))
			calls <- call
			if call == 1 {
				return pollableTestResponse{}, errors.New("temporary")
			}
			return pollableTestResponse{PollRate: 10}, nil
		},
		PollRateSeconds:        func(response pollableTestResponse) int { return response.PollRate },
		DefaultPollRateSeconds: 1,
		PollUnit:               time.Millisecond,
		OnError:                func(err error) { errorsSeen <- err },
	})
	defer poller.Destroy()

	poller.PollNow()
	expectPollCall(t, calls, 1)
	select {
	case err := <-errorsSeen:
		if err == nil || err.Error() != "temporary" {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for poll error")
	}
	expectPollCall(t, calls, 2)
}

func TestPollableResourceDestroyStopsFuturePollsAndCancelsContext(t *testing.T) {
	firstCtx := make(chan context.Context, 1)
	calls := make(chan int, 2)
	var count atomic.Int32
	poller := NewPollableResource(PollableResourceOptions[pollableTestResponse]{
		Get: func(ctx context.Context) (pollableTestResponse, error) {
			firstCtx <- ctx
			calls <- int(count.Add(1))
			return pollableTestResponse{PollRate: 1}, nil
		},
		PollRateSeconds:        func(response pollableTestResponse) int { return response.PollRate },
		DefaultPollRateSeconds: 1,
		PollUnit:               50 * time.Millisecond,
	})

	poller.PollNow()
	expectPollCall(t, calls, 1)
	ctx := <-firstCtx
	poller.Destroy()
	if ctx.Err() == nil {
		t.Fatal("poll context was not cancelled")
	}
	select {
	case call := <-calls:
		t.Fatalf("unexpected poll after destroy: %d", call)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestPollableResourceCoalescesReentrantPolls(t *testing.T) {
	entered := make(chan int, 3)
	releaseFirst := make(chan struct{})
	var count atomic.Int32
	poller := NewPollableResource(PollableResourceOptions[pollableTestResponse]{
		Get: func(ctx context.Context) (pollableTestResponse, error) {
			call := int(count.Add(1))
			entered <- call
			if call == 1 {
				<-releaseFirst
			}
			return pollableTestResponse{PollRate: 1000}, nil
		},
		PollRateSeconds:        func(response pollableTestResponse) int { return response.PollRate },
		DefaultPollRateSeconds: 1000,
		PollUnit:               time.Millisecond,
	})
	defer poller.Destroy()

	go poller.PollNow()
	expectPollCall(t, entered, 1)
	poller.PollNow()
	poller.PollNow()
	select {
	case call := <-entered:
		t.Fatalf("unexpected concurrent poll call before release: %d", call)
	case <-time.After(20 * time.Millisecond):
	}
	close(releaseFirst)
	expectPollCall(t, entered, 2)
	select {
	case call := <-entered:
		t.Fatalf("unexpected extra coalesced poll call: %d", call)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestStateSetPollableResourceDestroysReplacedPoller(t *testing.T) {
	state := NewState()
	first := &testPoller{}
	second := &testPoller{}
	state.SetPollableResource("time", first)
	state.SetPollableResource("time", second)
	if first.destroyed.Load() != 1 {
		t.Fatalf("first destroyed count = %d", first.destroyed.Load())
	}
	state.Destroy()
	if second.destroyed.Load() != 1 {
		t.Fatalf("second destroyed count = %d", second.destroyed.Load())
	}
	if len(state.PollableResources) != 0 {
		t.Fatalf("pollers remained: %#v", state.PollableResources)
	}
}

type testPoller struct {
	destroyed atomic.Int32
}

func (t *testPoller) Destroy() {
	t.destroyed.Add(1)
}

func expectPollCall(t *testing.T, calls <-chan int, want int) {
	t.Helper()
	select {
	case got := <-calls:
		if got != want {
			t.Fatalf("poll call = %d, want %d", got, want)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for poll call %d", want)
	}
}
