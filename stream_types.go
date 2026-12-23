package tickerall

import "encoding/json"

// StreamState is the state of a [Stream].
type StreamState string

// The values of [StreamState].
const (
	// StreamStateConnecting: the first connection is being made. [StreamService.Connect] returns once it is up.
	StreamStateConnecting StreamState = "connecting"
	// StreamStateOpen: live.
	StreamStateOpen StreamState = "open"
	// StreamStateReconnecting: the connection was lost and the SDK is re-establishing it.
	StreamStateReconnecting StreamState = "reconnecting"
	// StreamStateClosed: closed for good, by [Stream.Close] or [Client.Close].
	StreamStateClosed StreamState = "closed"
)

// StreamEvent is what a [Stream] reports. It is always one of these pointers:
//
//   - [*TickEvent]: a live price;
//   - [*PositionEvent]: a position opened, changed or closed, profit moves included;
//   - [*PositionOpenEvent], [*PositionCloseEvent], [*PositionModifyEvent], [*PositionOtherEvent]: the lifecycle of
//     a position, each a [PositionLifecycleEvent] too;
//   - [*OrderEvent]: the pending orders;
//   - [*AccountEvent]: the balance;
//   - [*SystemEvent]: maintenance, news and announcements;
//   - [*StreamCloseEvent], [*StreamReconnectEvent], [*StreamOpenEvent]: the connection was lost, is about to be
//     tried again, and is back;
//   - [*StreamErrorEvent]: something went wrong; the stream goes on.
//
// Later versions may add others: give a type switch a default that ignores them.
type StreamEvent interface{ streamEvent() }

// PositionLifecycleEvent is an event of [Stream.SubscribePositionEvents]: [*PositionOpenEvent], [*PositionCloseEvent],
// [*PositionModifyEvent], or [*PositionOtherEvent] for a kind this version of the SDK does not know.
type PositionLifecycleEvent interface {
	StreamEvent
	positionLifecycleEvent()
}

// StreamOpenEvent: the stream is live again after an outage, with every subscription restored. The first connection
// sends none: [StreamService.Connect] has returned.
type StreamOpenEvent struct{}

// StreamErrorEvent: something went wrong, such as a refused subscription, a frame that could not be read or a failed
// attempt to reconnect. The stream goes on.
//
// Do not ignore it. After "Subscribe rejected: …" nothing arrives for that subscription until it is asked for again:
// after the next reconnect, or when you subscribe again. "STREAM_DROPPED: …" says that an account's subscriptions have
// ended: subscribe to it again.
type StreamErrorEvent struct {
	// What went wrong.
	Message string `json:"message"`
	// The failure behind it, such as a [*StreamError] with the HTTP status of a refused reconnect; nil when there is
	// none.
	Err error `json:"-"`
}

func (*TickEvent) streamEvent()            {}
func (*PositionEvent) streamEvent()        {}
func (*PositionOpenEvent) streamEvent()    {}
func (*PositionCloseEvent) streamEvent()   {}
func (*PositionModifyEvent) streamEvent()  {}
func (*PositionOtherEvent) streamEvent()   {}
func (*OrderEvent) streamEvent()           {}
func (*AccountEvent) streamEvent()         {}
func (*SystemEvent) streamEvent()          {}
func (*StreamOpenEvent) streamEvent()      {}
func (*StreamCloseEvent) streamEvent()     {}
func (*StreamReconnectEvent) streamEvent() {}
func (*StreamErrorEvent) streamEvent()     {}

func (*PositionOpenEvent) positionLifecycleEvent()   {}
func (*PositionCloseEvent) positionLifecycleEvent()  {}
func (*PositionModifyEvent) positionLifecycleEvent() {}
func (*PositionOtherEvent) positionLifecycleEvent()  {}

// WaitForTickParams tells [Stream.WaitForTick] where to get the price.
type WaitForTickParams struct {
	// Subscribes the symbol on this account first, unless it already is. Leave it out when you have subscribed.
	AccountID string
}

// Written as JSON, an event names its type, as the other TickerAll SDKs do, so that whoever reads it can tell them apart.

// MarshalJSON writes the event with "type": "tick".
func (e TickEvent) MarshalJSON() ([]byte, error) {
	type event TickEvent
	return json.Marshal(struct {
		Type string `json:"type"`
		event
	}{"tick", event(e)})
}

// MarshalJSON writes the event with "type": "position".
func (e PositionEvent) MarshalJSON() ([]byte, error) {
	type event PositionEvent
	return json.Marshal(struct {
		Type string `json:"type"`
		event
	}{"position", event(e)})
}

// MarshalJSON writes the event with "type": "positionEvent".
func (e PositionOpenEvent) MarshalJSON() ([]byte, error) {
	type event PositionOpenEvent
	return json.Marshal(struct {
		Type string `json:"type"`
		event
	}{"positionEvent", event(e)})
}

// MarshalJSON writes the event with "type": "positionEvent".
func (e PositionCloseEvent) MarshalJSON() ([]byte, error) {
	type event PositionCloseEvent
	return json.Marshal(struct {
		Type string `json:"type"`
		event
	}{"positionEvent", event(e)})
}

// MarshalJSON writes the event with "type": "positionEvent".
func (e PositionModifyEvent) MarshalJSON() ([]byte, error) {
	type event PositionModifyEvent
	return json.Marshal(struct {
		Type string `json:"type"`
		event
	}{"positionEvent", event(e)})
}

// MarshalJSON writes the event with "type": "positionEvent".
func (e PositionOtherEvent) MarshalJSON() ([]byte, error) {
	type event PositionOtherEvent
	return json.Marshal(struct {
		Type string `json:"type"`
		event
	}{"positionEvent", event(e)})
}

// MarshalJSON writes the event with "type": "orders".
func (e OrderEvent) MarshalJSON() ([]byte, error) {
	type event OrderEvent
	return json.Marshal(struct {
		Type string `json:"type"`
		event
	}{"orders", event(e)})
}

// MarshalJSON writes the event with "type": "account".
func (e AccountEvent) MarshalJSON() ([]byte, error) {
	type event AccountEvent
	return json.Marshal(struct {
		Type string `json:"type"`
		event
	}{"account", event(e)})
}
