package csipaus

import (
	"context"
	"time"
)

type ControlResponseOutbox struct {
	order []derControlResponseHistoryKey
	items map[derControlResponseHistoryKey]*PendingControlResponse
}

type PendingControlResponse struct {
	Event         ControlResponseEvent
	Deadline      *time.Time
	NextAttemptAt time.Time
	LastError     string
}

func NewControlResponseOutbox() *ControlResponseOutbox {
	return &ControlResponseOutbox{
		items: map[derControlResponseHistoryKey]*PendingControlResponse{},
	}
}

func (o *ControlResponseOutbox) Enqueue(event ControlResponseEvent) {
	if o == nil {
		return
	}
	if o.items == nil {
		o.items = map[derControlResponseHistoryKey]*PendingControlResponse{}
	}
	key := controlResponseEventKey(event)
	if item := o.items[key]; item != nil {
		item.Event = event
		item.Deadline = cloneTimePtr(event.EffectiveEndExclusive)
		return
	}
	o.order = append(o.order, key)
	o.items[key] = &PendingControlResponse{
		Event:    event,
		Deadline: cloneTimePtr(event.EffectiveEndExclusive),
	}
}

func (o *ControlResponseOutbox) DrainDue(ctx context.Context, responder *DERControlResponder, now time.Time, retryDelay time.Duration, retryUntilDeadline bool) []ControlResponseError {
	if o == nil || responder == nil {
		return nil
	}
	var responseErrors []ControlResponseError
	for _, key := range append([]derControlResponseHistoryKey(nil), o.order...) {
		item := o.items[key]
		if item == nil {
			continue
		}
		if !item.NextAttemptAt.IsZero() && now.Before(item.NextAttemptAt) {
			continue
		}
		if item.Deadline != nil && !now.Before(*item.Deadline) {
			o.remove(key)
			continue
		}
		sent, err := respondPendingControlResponse(ctx, responder, item, retryDelay, retryUntilDeadline)
		if err == nil {
			o.remove(key)
			continue
		}
		if sent {
			item.LastError = err.Error()
			if retryUntilDeadline && item.Deadline != nil && !time.Now().Before(*item.Deadline) {
				responseErrors = append(responseErrors, ControlResponseError{Event: item.Event, Err: err})
				o.remove(key)
				continue
			}
			if retryDelay > 0 {
				item.NextAttemptAt = now.Add(retryDelay)
			} else {
				item.NextAttemptAt = time.Time{}
			}
			responseErrors = append(responseErrors, ControlResponseError{Event: item.Event, Err: err})
		} else {
			o.remove(key)
		}
	}
	return responseErrors
}

func respondPendingControlResponse(ctx context.Context, responder *DERControlResponder, item *PendingControlResponse, retryDelay time.Duration, retryUntilDeadline bool) (bool, error) {
	if retryUntilDeadline && item.Deadline != nil {
		return responder.RespondDERControlUntil(ctx, item.Event.ResponseRequired, item.Event.ReplyToHref, item.Event.MRID, item.Event.Status, *item.Deadline, retryDelay)
	}
	return responder.RespondDERControl(ctx, item.Event.ResponseRequired, item.Event.ReplyToHref, item.Event.MRID, item.Event.Status)
}

func (o *ControlResponseOutbox) Pending() []PendingControlResponse {
	if o == nil {
		return nil
	}
	out := make([]PendingControlResponse, 0, len(o.order))
	for _, key := range o.order {
		if item := o.items[key]; item != nil {
			out = append(out, *item)
		}
	}
	return out
}

func (o *ControlResponseOutbox) remove(key derControlResponseHistoryKey) {
	delete(o.items, key)
	for i, value := range o.order {
		if value == key {
			copy(o.order[i:], o.order[i+1:])
			o.order = o.order[:len(o.order)-1]
			return
		}
	}
}

func controlResponseEventKey(event ControlResponseEvent) derControlResponseHistoryKey {
	return derControlResponseHistoryKey{mrid: event.MRID, status: event.Status}
}

func cloneTimePtr(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	out := *value
	return &out
}
