package tickerall

// PositionEventType tells what happened to a position in a [PositionEvent].
type PositionEventType string

// The known values of [PositionEventType].
const (
	// It opened.
	PositionEventTypePositionOpened PositionEventType = "position-opened"
	// It changed, a profit move included.
	PositionEventTypePositionUpdated PositionEventType = "position-updated"
	// It closed.
	PositionEventTypePositionClosed PositionEventType = "position-closed"
)

// PositionLifecycleKind is a position lifecycle event kind of a [Stream.SubscribePositionEvents]
// subscription.
type PositionLifecycleKind string

// The known values of [PositionLifecycleKind].
const (
	// Opened, or volume added.
	PositionLifecycleKindOpen PositionLifecycleKind = "open"
	// Closed, in full or in part.
	PositionLifecycleKindClose PositionLifecycleKind = "close"
	// Stop-loss or take-profit changed.
	PositionLifecycleKindModify PositionLifecycleKind = "modify"
)

// PositionCloseType tells whether a close took the whole position.
type PositionCloseType string

// The known values of [PositionCloseType].
const (
	// The whole position.
	PositionCloseTypeFull PositionCloseType = "full"
	// A part of it.
	PositionCloseTypePartial PositionCloseType = "partial"
)

// PositionCloseReason tells who or what closed a position, from the broker's closing deal. MT5 reports client
// / sl / tp (manager reserved), MT4 sl / tp.
type PositionCloseReason string

// The known values of [PositionCloseReason].
const (
	// The account holder.
	PositionCloseReasonClient PositionCloseReason = "client"
	// The stop-loss.
	PositionCloseReasonSL PositionCloseReason = "sl"
	// The take-profit.
	PositionCloseReasonTP PositionCloseReason = "tp"
	// A stop-out.
	PositionCloseReasonStopOut PositionCloseReason = "stopout"
	// The broker's manager.
	PositionCloseReasonManager PositionCloseReason = "manager"
)

// EventSeverity tells how serious a [SystemEvent] is.
type EventSeverity string

// The known values of [EventSeverity].
const (
	// For information.
	EventSeverityInfo EventSeverity = "info"
	// Worth a look.
	EventSeverityWarning EventSeverity = "warning"
	// Act on it.
	EventSeverityCritical EventSeverity = "critical"
)

// TickEvent is a live price.
type TickEvent struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Bid.
	Bid float64 `json:"bid"`
	// Ask.
	Ask float64 `json:"ask"`
	// ISO-8601 UTC: the broker's tick time when known, otherwise when TickerAll received it.
	Timestamp string `json:"timestamp"`
	// The same tick time on the broker's own clock with its zone, e.g. "2026-10-23T10:42:29.793+03:00"; nil
	// when unknown.
	BrokerTime *string `json:"brokerTime"`
	// true for a last-known quote (not a live tick), e.g. a closed market's last price on connect.
	Stale bool `json:"stale"`
	// This symbol's tick number on the account: starts at 1 and goes up by exactly 1 with every tick of the
	// symbol, the same number for everyone streaming the account. A jump of more than 1 inside one SeqEpoch
	// means ticks were sent that you did not receive. Absent when the server does not number the
	// ticks.
	Seq *int64 `json:"seq"`
	// Identifies one uninterrupted run of the Seq numbering. When it CHANGES, a new run has started (the
	// account's connection to the broker was re-established): Seq is back at 1 and quotes in between may be
	// missing. An identifier: compare for equality only; a larger or smaller value says nothing about which
	// run is newer. Absent together with Seq.
	SeqEpoch *int64 `json:"seqEpoch"`
	// When our server received the tick: milliseconds since the Unix epoch. Absent together with Seq.
	Ts *int64 `json:"ts"`
}

// PositionEvent is a position update ([Stream.SubscribePositions]).
type PositionEvent struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// Opened, updated or closed.
	Event PositionEventType `json:"event"`
	// The position.
	Position Position `json:"position"`
	// The broker's time of this event, UTC ISO: opened = the opening deal, a modify = the modify record,
	// closed = the closing deal. nil = a broker event whose time is not known, a per-tick P/L update (no
	// broker event), or a server that does not send it.
	Ts *string `json:"ts"`
}

// PositionOpenEvent is a new position (or a filled pending order), or volume a netting deal added to one
// (same ticket).
type PositionOpenEvent struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// Always open.
	Event PositionLifecycleKind `json:"event"`
	// The broker's own time of the event, UTC ISO; nil when it is not known.
	Ts *string `json:"ts"`
	// The position after the event.
	Position Position `json:"position"`
	// The volume this event opened; nil when the broker's deal did not come with the event.
	DealVolume *float64 `json:"dealVolume"`
}

// PositionCloseEvent is a full or partial close.
//
// The figures come from the broker's closing deal; nil = not known (0 is a real value). On MT5 an event whose
// deal has not arrived waits up to half a second for it, then goes out with the deal's figures, ticket and
// reason nil.
type PositionCloseEvent struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// Always close.
	Event PositionLifecycleKind `json:"event"`
	// The broker's own time of the event, UTC ISO; nil when it is not known.
	Ts *string `json:"ts"`
	// The position as it closed.
	Position Position `json:"position"`
	// Full or partial.
	CloseType PositionCloseType `json:"closeType"`
	// The volume closed.
	ClosedVolume *float64 `json:"closedVolume"`
	// The volume left; 0 on a full close.
	RemainingVolume *float64 `json:"remainingVolume"`
	// The fill price.
	ClosePrice *float64 `json:"closePrice"`
	// Realised P/L of the closed part, account currency.
	Profit *float64 `json:"profit"`
	// Swap of the closed part.
	Swap *float64 `json:"swap"`
	// Commission of the closed part.
	Commission *float64 `json:"commission"`
	// The closing deal's ticket; nil on MT4 (one ticket per trade).
	DealTicket *string `json:"dealTicket"`
	// Who or what closed it; nil = not known / not reported.
	Reason *PositionCloseReason `json:"reason"`
	// MT4 partial close: the ticket the rest re-opened under (no separate open is sent for it); nil when it
	// cannot be linked for certain (the rest then arrives as its own open).
	RemainderTicket *Ticket `json:"remainderTicket"`
}

// PositionModifyEvent is a stop-loss / take-profit change (never a price or profit move).
type PositionModifyEvent struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// Always modify.
	Event PositionLifecycleKind `json:"event"`
	// The broker's own time of the event, UTC ISO; nil when it is not known.
	Ts *string `json:"ts"`
	// The position after the event.
	Position Position `json:"position"`
}

// PositionOtherEvent is a position lifecycle event of a kind this version of the SDK does not know: whatever
// known fields it carries.
type PositionOtherEvent struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// The kind, as sent.
	Event PositionLifecycleKind `json:"event"`
	// The broker's own time of the event, UTC ISO; nil when it is not known.
	Ts *string `json:"ts"`
	// The position after the event.
	Position Position `json:"position"`
	// See PositionOpenEvent.DealVolume.
	DealVolume *float64 `json:"dealVolume"`
	// See PositionCloseEvent.CloseType.
	CloseType *PositionCloseType `json:"closeType"`
	// See PositionCloseEvent.ClosedVolume.
	ClosedVolume *float64 `json:"closedVolume"`
	// See PositionCloseEvent.RemainingVolume.
	RemainingVolume *float64 `json:"remainingVolume"`
	// See PositionCloseEvent.ClosePrice.
	ClosePrice *float64 `json:"closePrice"`
	// See PositionCloseEvent.Profit.
	Profit *float64 `json:"profit"`
	// See PositionCloseEvent.Swap.
	Swap *float64 `json:"swap"`
	// See PositionCloseEvent.Commission.
	Commission *float64 `json:"commission"`
	// See PositionCloseEvent.DealTicket.
	DealTicket *string `json:"dealTicket"`
	// See PositionCloseEvent.Reason.
	Reason *PositionCloseReason `json:"reason"`
	// See PositionCloseEvent.RemainderTicket.
	RemainderTicket *Ticket `json:"remainderTicket"`
}

// AccountSnapshot is an account's group and balance.
type AccountSnapshot struct {
	// The broker's own account group.
	Group string `json:"group"`
	// Balance.
	Balance float64 `json:"balance"`
}

// AccountEvent is an account update ([Stream.SubscribeAccount]).
type AccountEvent struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// The figures now.
	Snapshot AccountSnapshot `json:"snapshot"`
}

// OrderEvent is a pending-order update ([Stream.SubscribeOrders]).
//
// Carries the account's FULL current pending book (limit / stop), re-sent whole on subscribe and on every
// change: the broker treats the book as authoritative, so replace your list each time rather than applying
// deltas. An empty list means nothing is resting.
type OrderEvent struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// The whole pending book.
	Orders []PendingOrder `json:"orders"`
}

// StreamCloseEvent tells that the connection closed. A stream you did not close reconnects by itself.
type StreamCloseEvent struct {
	// The WebSocket close code; 1006 = the connection was lost. 1000 without a Reason also comes when the stream moves to
	// another address on its own, at once: the one it was connected to does not serve an account you subscribed to.
	Code int `json:"code"`
	// The reason the server gave, if any.
	Reason string `json:"reason"`
}

// StreamReconnectEvent tells that the stream is about to try to reconnect, after an outage or, with Attempt 1, to move to
// another address (see [StreamCloseEvent]). A [StreamOpenEvent] follows once it is back.
type StreamReconnectEvent struct {
	// The attempt, from 1. It starts again at 1 once something was received on a connection.
	Attempt int `json:"attempt"`
}

// SystemEvent is a system/operational event pushed on the stream: maintenance windows, all-clears, news,
// changelog entries, announcements, or any custom Kind. Every optional field may be absent; when present, 0
// and an empty text are valid values.
type SystemEvent struct {
	// Stable event id, e.g. "evt_...".
	ID string `json:"id"`
	// maintenance | maintenance_clear | news | changelog | announcement, or any custom string.
	Kind string `json:"kind"`
	// How serious it is.
	Severity EventSeverity `json:"severity"`
	// The title.
	Title string `json:"title"`
	// Longer body text.
	Body *string `json:"body"`
	// A link to more detail.
	URL *string `json:"url"`
	// ISO-8601: when the thing happens (e.g. a maintenance start).
	ScheduledAt *string `json:"scheduledAt"`
	// Expected duration, in seconds.
	EstimatedDurationSec *int64 `json:"estimatedDurationSec"`
	// ISO-8601: when service is expected back.
	EstimatedBackAt *string `json:"estimatedBackAt"`
	// Why the event was raised.
	Reason *string `json:"reason"`
	// The event this one closes/updates (an all-clear references its maintenance event).
	RelatesTo *string `json:"relatesTo"`
	// ISO-8601: when the event was created.
	CreatedAt string `json:"createdAt"`
	// ISO-8601: when the event stops being relevant.
	ExpiresAt *string `json:"expiresAt"`
	// Arbitrary extra key/values, as encoding/json reads them. A number too large for a float64 is a json.Number.
	Data map[string]any `json:"data,omitzero"`
}
