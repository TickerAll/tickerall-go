package tickerall

// OCOLegStatus is the state of one leg of an OCO group.
type OCOLegStatus string

// The known values of [OCOLegStatus].
const (
	// Resting. In a triggered group a sibling still reads this while its cancel is being retried.
	OCOLegStatusPending OCOLegStatus = "pending"
	// Triggered: after ANY fill, a partial one included (its unfilled remainder keeps working as a normal
	// order).
	OCOLegStatusFilled OCOLegStatus = "filled"
	// The sibling, once its cancel is confirmed.
	OCOLegStatusCancelled OCOLegStatus = "cancelled"
)

// OCOGroupStatus is the lifecycle of an OCO group.
type OCOGroupStatus string

// The known values of [OCOGroupStatus].
const (
	// Both legs rest.
	OCOGroupStatusArmed OCOGroupStatus = "armed"
	// One leg filled, in full or in part.
	OCOGroupStatusTriggered OCOGroupStatus = "triggered"
	// You cancelled both orders.
	OCOGroupStatusCancelled OCOGroupStatus = "cancelled"
	// A leg vanished without filling.
	OCOGroupStatusDetached OCOGroupStatus = "detached"
	// You disarmed it with [OCOService.Unlink]; both orders were left resting.
	OCOGroupStatusUnlinked OCOGroupStatus = "unlinked"
	// Reserved.
	OCOGroupStatusFailed OCOGroupStatus = "failed"
)

// OCOCancelOutcome tells what became of one leg on [OCOService.Cancel].
type OCOCancelOutcome string

// The known values of [OCOCancelOutcome].
const (
	// Cancelled.
	OCOCancelOutcomeCancelled OCOCancelOutcome = "cancelled"
	// It had filled.
	OCOCancelOutcomeFilled OCOCancelOutcome = "filled"
	// Its cancel was not confirmed: it may still rest.
	OCOCancelOutcomeNotCancelled OCOCancelOutcome = "not_cancelled"
)

// OCOLegParams is one leg of an OCO (one-cancels-other) pair: a pending limit or stop order.
type OCOLegParams struct {
	// Limit or stop.
	Type OrderType `json:"type"`
	// The broker-native symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// Volume in lots.
	Volume float64 `json:"volume"`
	// The pending trigger price.
	Price float64 `json:"price"`
	// Stop-loss price.
	StopLoss *float64 `json:"stopLoss,omitzero"`
	// Take-profit price.
	TakeProfit *float64 `json:"takeProfit,omitzero"`
	// The order's comment at the broker, up to 31 characters. Left out, the server writes its own tag (oco-<8
	// hex>-<0|1>) as the comment. Not available on an account connected as a web terminal (422
	// OCO_COMMENT_UNSUPPORTED).
	Comment *string `json:"comment,omitzero"`
	// This leg's time-in-force, exactly as on [OrdersService.Place]: GTC (default), DAY (the broker removes
	// it at the end of its trading day) or GTD (removed at ExpirationTime).
	TimeType *TimeType `json:"timeType,omitzero"`
	// When a good-till-date leg expires: a native time, or an ISO 8601 string WITH an offset. Sending it
	// alone implies GTD. Kept to the whole minute (seconds are dropped): the leg in the response carries the
	// instant that applies.
	ExpirationTime AnyTime `json:"expirationTime,omitzero"`
}

// OCOLeg is a leg of an OCO group, with its resolved broker ticket.
type OCOLeg struct {
	// The order ticket.
	Ticket *TicketText `json:"ticket"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// Limit or stop.
	Type OrderType `json:"type"`
	// Volume in lots.
	Volume float64 `json:"volume"`
	// The trigger price.
	Price float64 `json:"price"`
	// Stop-loss price.
	StopLoss *float64 `json:"stopLoss"`
	// Take-profit price.
	TakeProfit *float64 `json:"takeProfit"`
	// The order's comment at the broker: yours, or the server's oco-… tag when you sent none. On a leg linked
	// with [OCOService.Link], the order's own comment (empty when it has none). Absent when the server
	// does not send it.
	Comment *string `json:"comment"`
	// The leg's time-in-force as it was sent to the broker. On a linked leg, the order's own, as
	// [OrdersService.ListPending] shows it (so it can be GTD_DAY). Absent when the server does not send it.
	TimeType *TimeType `json:"timeType"`
	// The expiry of a GTD leg (ISO 8601, whole minutes); nil for GTC and DAY.
	ExpirationTime *string `json:"expirationTime"`
	// Whether the leg rests, filled or was cancelled.
	Status OCOLegStatus `json:"status"`
}

// OCOGroup is an OCO group: two legs, with its lifecycle status.
type OCOGroup struct {
	// The group's id.
	ID string `json:"id"`
	// The account's id.
	AccountID string `json:"accountId"`
	// Where the group is in its life.
	Status OCOGroupStatus `json:"status"`
	// The ticket of the leg that filled, once triggered.
	TriggeredTicket *TicketText `json:"triggeredTicket"`
	// When it was armed (ISO-8601 UTC).
	CreatedAt string `json:"createdAt"`
	// When it stopped being armed (ISO-8601 UTC).
	ResolvedAt *string `json:"resolvedAt"`
	// The two legs.
	Legs []OCOLeg `json:"legs"`
}

// OCOGroupsResponse is the answer of the OCO-groups endpoint.
type OCOGroupsResponse struct {
	// The groups, newest first.
	Groups []OCOGroup `json:"groups"`
}

// OCOCancelLeg tells what became of one leg on [OCOService.Cancel].
type OCOCancelLeg struct {
	// The order ticket.
	Ticket *TicketText `json:"ticket"`
	// Its outcome.
	Result OCOCancelOutcome `json:"result"`
}

// CancelOCOResult is the answer of [OCOService.Cancel], which succeeds only when both legs are known not to
// rest.
//
// When a cancel is not confirmed the call fails with 409 OCO_CANCEL_INCOMPLETE (the group stays armed: call
// it again), and a group that is no longer armed fails with 409 NOT_ARMED; both carry Legs in
// APIError.Details.
type CancelOCOResult struct {
	// The group's id.
	GroupID string `json:"groupId"`
	// Whether it was cancelled.
	Cancelled bool `json:"cancelled"`
	// The group's status after the call. Absent when the server does not send it.
	Status *OCOGroupStatus `json:"status"`
	// Each leg's outcome. Absent when the server does not send it.
	Legs []OCOCancelLeg `json:"legs,omitzero"`
}

// PlaceOCOParams is the two legs of an OCO pair to place ([OCOService.Place]).
type PlaceOCOParams struct {
	// Exactly two legs.
	Legs [2]OCOLegParams `json:"legs"`
}

// LinkOCOParams is the tickets of two pending orders that already rest on the account, as [OrdersService.ListPending]
// returns them ([OCOService.Link]).
type LinkOCOParams struct {
	// Exactly two tickets.
	Tickets [2]AnyTicket
}
