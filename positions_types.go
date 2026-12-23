package tickerall

// CloseWarningCode is a warning on a successful close.
type CloseWarningCode string

// The known values of [CloseWarningCode].
const (
	// The requested volume exceeded the open volume: the whole position was closed.
	CloseWarningCodeVolumeClamped CloseWarningCode = "VOLUME_CLAMPED"
)

// ExpirationStatus is the lifecycle of a scheduled position auto-close (expiration).
type ExpirationStatus string

// The known values of [ExpirationStatus].
const (
	// Waiting for its time.
	ExpirationStatusScheduled ExpirationStatus = "scheduled"
	// Fired: the position was closed.
	ExpirationStatusClosed ExpirationStatus = "closed"
	// Cancelled before it fired.
	ExpirationStatusCancelled ExpirationStatus = "cancelled"
	// The position was already gone.
	ExpirationStatusDetached ExpirationStatus = "detached"
	// It could not close the position.
	ExpirationStatusFailed ExpirationStatus = "failed"
)

// ClosePositionParams holds the options of [PositionsService.Close].
type ClosePositionParams struct {
	// The volume to close; the whole position when left out.
	Volume *float64 `json:"volume,omitzero"`
}

// CloseAllPositionsParams holds the filters of [PositionsService.CloseAll]. All optional: a field left out is
// no filter on that axis (leave both out to flatten the whole account).
type CloseAllPositionsParams struct {
	// Only close positions on this broker-native symbol (case-insensitive).
	Symbol *string `json:"symbol,omitzero"`
	// Only close buy or sell positions.
	Side *OrderSide `json:"side,omitzero"`
}

// ModifyPositionParams holds the changes to a position ([PositionsService.Modify]).
type ModifyPositionParams struct {
	// New stop-loss price.
	StopLoss *float64 `json:"stopLoss,omitzero"`
	// New take-profit price.
	TakeProfit *float64 `json:"takeProfit,omitzero"`
}

// Position is an open position.
type Position struct {
	// The position ticket.
	Ticket Ticket `json:"ticket"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// Volume in lots.
	Volume float64 `json:"volume"`
	// ISO-8601 UTC. nil only on an MT4 account while its server time offset is not known yet: the time is
	// then in BrokerOpenTime.
	OpenTime *string `json:"openTime"`
	// OpenTime in the broker's server-local zone (RFC 3339 with numeric offset); nil when the offset is not
	// known yet, except on an MT4 account, where it is then the broker's wall-clock time with no offset
	// suffix (e.g. "2026-11-12T11:31:16") and OpenTime is nil.
	BrokerOpenTime *string `json:"brokerOpenTime"`
	// Open price.
	EntryPrice *float64 `json:"entryPrice"`
	// Stop-loss price; 0 = not set.
	StopLoss float64 `json:"stopLoss"`
	// Take-profit price; 0 = not set.
	TakeProfit float64 `json:"takeProfit"`
	// nil on an MT4 account while no price has arrived yet for the symbol (a moment after connect or after
	// the position opens).
	CurrentPrice *float64 `json:"currentPrice"`
	// Floating profit in the account currency. nil on an MT4 account while the position cannot be valued: no
	// price yet for its symbol, or its profit currency (or the rate to the account currency) is not known.
	// Never a misleading 0.
	Profit *float64 `json:"profit"`
	// EA magic number; 0 = manual / non-EA.
	Magic int64 `json:"magic"`
	// The position's comment.
	Comment string `json:"comment"`
	// The swap the broker booked on the position (account currency); 0 is a real value. Absent only in the
	// rare case the broker has not reported it.
	Swap *float64 `json:"swap"`
	// Commission (account currency).
	Commission float64 `json:"commission"`
	// When the position last changed.
	LastUpdate *string `json:"lastUpdate"`
}

// ClosePositionResult is the result of a close.
//
// ClosePrice, DealTicket, Profit, Swap and Commission are the booked closing deal, as its OUT row in deals
// history carries it. Each is nil when the broker had not booked the deal by the time the response returned
// (rare): read deals history then.
type ClosePositionResult struct {
	// The position ticket.
	Ticket Ticket `json:"ticket"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// What was actually closed.
	Volume float64 `json:"volume"`
	// Always true.
	Closed bool `json:"closed"`
	// When it was closed (ISO-8601 UTC).
	Timestamp string `json:"timestamp"`
	// Fill price of the closing deal.
	ClosePrice *float64 `json:"closePrice"`
	// Ticket of the closing deal. Always nil on MT4 (a trade has one ticket, the one you closed).
	DealTicket *string `json:"dealTicket"`
	// Booked profit. On MT4: before swap and commission.
	Profit *float64 `json:"profit"`
	// Booked swap.
	Swap *float64 `json:"swap"`
	// Booked commission. On MT4 a number once the broker's record of the closed trade has arrived; nil with
	// ClosePrice / Profit / Swap if it has not (about 2.5 s).
	Commission *float64 `json:"commission"`
	// Present only when the requested volume exceeded the open volume: the whole position was closed
	// (unchanged contract) and the server says so.
	RequestedVolume *float64 `json:"requestedVolume"`
	// Goes with RequestedVolume.
	WarningCode *CloseWarningCode `json:"warningCode"`
	// Goes with RequestedVolume: the warning in words.
	Warning *string `json:"warning"`
	// Only on an MT4 PARTIAL close: MT4 ends the ticket you closed and the part still open continues under
	// this NEW ticket. nil on a partial close = not known yet (read the account's positions; the broker
	// comments it "from #<old ticket>"). Always nil on a full close and on MT5, where a position keeps its
	// ticket.
	RemainderTicket *Ticket `json:"remainderTicket"`
}

// CloseAllPositionsResult is one position's outcome in a [PositionsService.CloseAll] fan-out. An ok result
// also carries the booked closing deal.
type CloseAllPositionsResult struct {
	// The position ticket.
	Ticket Ticket `json:"ticket"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// Whether it was closed.
	Status BatchStatus `json:"status"`
	// true on a successful close; absent on a failure.
	Closed *bool `json:"closed"`
	// Broker fill price of the close deal; nil until the close deal is booked.
	ClosePrice *float64 `json:"closePrice"`
	// Ticket of the close deal in deal history; nil until booked.
	DealTicket *string `json:"dealTicket"`
	// Booked profit of the close deal (account currency); nil until booked, 0 is a real 0.
	Profit *float64 `json:"profit"`
	// Booked swap; nil until booked.
	Swap *float64 `json:"swap"`
	// Booked commission; nil until booked.
	Commission *float64 `json:"commission"`
	// Failure code: present only when Status is failed. TRADE_UNCONFIRMED means the close was sent but its
	// outcome is unknown: look at the positions, and again later.
	Code *string `json:"code"`
	// What is known of a failed close; absent on a broker refusal and on success.
	Outcome *TradeOutcome `json:"outcome"`
	// Human-readable failure reason: present only when Status is failed.
	Reason *string `json:"reason"`
}

// CloseAllPositionsResponse is the response of [PositionsService.CloseAll]. Always HTTP 200: no matching
// positions is an empty success (no results, all-zero summary), never an error.
type CloseAllPositionsResponse struct {
	// One entry per matching position.
	Results []CloseAllPositionsResult `json:"results"`
	// The tallies.
	Summary BatchSummary `json:"summary"`
}

// ModifyPositionResult is a modified position.
type ModifyPositionResult struct {
	// The position ticket.
	Ticket Ticket `json:"ticket"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// Volume in lots.
	Volume float64 `json:"volume"`
	// The stop-loss in force; 0 = not set.
	StopLoss float64 `json:"stopLoss"`
	// The take-profit in force; 0 = not set.
	TakeProfit float64 `json:"takeProfit"`
	// When it was modified (ISO-8601 UTC).
	Timestamp string `json:"timestamp"`
}

// ExpirationSchedule is a scheduled auto-close of a position at CloseAt.
type ExpirationSchedule struct {
	// The schedule's id.
	ID string `json:"id"`
	// The account's id.
	AccountID string `json:"accountId"`
	// The position ticket.
	Ticket TicketText `json:"ticket"`
	// When it closes the position (ISO-8601 UTC).
	CloseAt string `json:"closeAt"`
	// scheduled → closed (fired), cancelled, detached (position already gone) or failed.
	Status ExpirationStatus `json:"status"`
	// Who scheduled it.
	Source string `json:"source"`
	// When it was scheduled (ISO-8601 UTC).
	CreatedAt string `json:"createdAt"`
	// When it stopped being scheduled (ISO-8601 UTC).
	ResolvedAt *string `json:"resolvedAt"`
}

// ExpirationsResponse is the answer of the expirations endpoint.
type ExpirationsResponse struct {
	// The schedules, newest first.
	Expirations []ExpirationSchedule `json:"expirations"`
}

// ClearExpirationResult is the result of [PositionsService.ClearExpiration].
type ClearExpirationResult struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// The position ticket.
	Ticket TicketText `json:"ticket"`
	// Whether a schedule was cancelled.
	Cancelled bool `json:"cancelled"`
}

// CancelExpirationResult is the result of [PositionsService.CancelExpiration].
type CancelExpirationResult struct {
	// The schedule's id.
	ID string `json:"id"`
	// Whether it was cancelled.
	Cancelled bool `json:"cancelled"`
}
