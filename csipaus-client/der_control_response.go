package csipaus

import (
	"context"
	"sync"
	"time"

	"github.com/longzheng/open-dynamic-export/csipaus-client/models"
)

const (
	derControlResponseHistoryLimit      = 1000
	defaultDERControlResponseRetryDelay = 100 * time.Millisecond
)

type DERControlResponder struct {
	client  *Client
	history *DERControlResponseHistory
}

type derControlResponseHistoryKey struct {
	mrid   string
	status models.ResponseStatus
}

type DERControlResponseHistory struct {
	mu    sync.Mutex
	order []derControlResponseHistoryKey
	sent  map[derControlResponseHistoryKey]struct{}
}

func NewDERControlResponseHistory() *DERControlResponseHistory {
	return &DERControlResponseHistory{
		sent: map[derControlResponseHistoryKey]struct{}{},
	}
}

func NewDERControlResponder(client *Client) *DERControlResponder {
	return NewDERControlResponderWithHistory(client, NewDERControlResponseHistory())
}

func NewDERControlResponderWithHistory(client *Client, history *DERControlResponseHistory) *DERControlResponder {
	if history == nil {
		history = NewDERControlResponseHistory()
	}
	return &DERControlResponder{
		client:  client,
		history: history,
	}
}

func (r *DERControlResponder) RespondDERControl(ctx context.Context, responseRequired models.ResponseRequired, replyToHref string, mrid string, status models.ResponseStatus) (bool, error) {
	return r.respondDERControl(ctx, responseRequired, replyToHref, mrid, status)
}

func (r *DERControlResponder) RespondDERControlUntil(ctx context.Context, responseRequired models.ResponseRequired, replyToHref string, mrid string, status models.ResponseStatus, until time.Time, retryDelay time.Duration) (bool, error) {
	if until.IsZero() {
		return r.respondDERControl(ctx, responseRequired, replyToHref, mrid, status)
	}
	if retryDelay <= 0 {
		retryDelay = defaultDERControlResponseRetryDelay
	}
	var lastErr error
	attempted := false
	for {
		if !time.Now().Before(until) {
			if attempted {
				return true, lastErr
			}
			return false, nil
		}
		sent, err := r.respondDERControl(ctx, responseRequired, replyToHref, mrid, status)
		if err == nil || !sent {
			return sent, err
		}
		attempted = true
		lastErr = err
		remaining := time.Until(until)
		if remaining <= 0 {
			return true, lastErr
		}
		wait := retryDelay
		if remaining < wait {
			wait = remaining
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return true, ctx.Err()
		case <-timer.C:
		}
	}
}

func (r *DERControlResponder) respondDERControl(ctx context.Context, responseRequired models.ResponseRequired, replyToHref string, mrid string, status models.ResponseStatus) (bool, error) {
	if responseRequired == 0 {
		return false, nil
	}
	if responseRequired == models.ResponseRequiredMessageReceived && status != models.ResponseStatusEventReceived {
		return false, nil
	}
	if replyToHref == "" {
		return false, nil
	}
	key := derControlResponseHistoryKey{mrid: mrid, status: status}
	if r.history.has(key) {
		return false, nil
	}

	response := models.NewDERControlResponse(time.Now(), r.client.LFDI, status, mrid)
	if _, err := r.client.PostXML(ctx, replyToHref, response, nil); err != nil {
		return true, err
	}
	r.history.add(key)
	return true, nil
}

func (h *DERControlResponseHistory) has(key derControlResponseHistoryKey) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.sent[key]
	return ok
}

func (h *DERControlResponseHistory) add(key derControlResponseHistoryKey) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.sent[key]; ok {
		return
	}
	if len(h.order) == derControlResponseHistoryLimit {
		oldest := h.order[0]
		delete(h.sent, oldest)
		copy(h.order, h.order[1:])
		h.order[len(h.order)-1] = key
	} else {
		h.order = append(h.order, key)
	}
	h.sent[key] = struct{}{}
}
