package tickerall

// OrderSide is buy or sell.
type OrderSide string

// The known values of [OrderSide].
const (
	// Buy.
	OrderSideBuy OrderSide = "BUY"
	// Sell.
	OrderSideSell OrderSide = "SELL"
)

// OrderType is market, limit or stop.
type OrderType string

// The known values of [OrderType].
const (
	// Executes now.
	OrderTypeMarket OrderType = "market"
	// Rests until the price reaches a better level.
	OrderTypeLimit OrderType = "limit"
	// Rests until the price reaches a worse level.
	OrderTypeStop OrderType = "stop"
)

// TimeType tells how long a pending order lives.
type TimeType string

// The known values of [TimeType].
const (
	// Good till cancelled.
	TimeTypeGTC TimeType = "GTC"
	// Until the end of the broker's trading day.
	TimeTypeDay TimeType = "DAY"
	// Good till a date: until the order's expiration time.
	TimeTypeGTD TimeType = "GTD"
	// Read only. A "specified day" order created in a terminal: good until the end of the day in its
	// expiration time.
	TimeTypeGTDDay TimeType = "GTD_DAY"
)

// PlacedOrderStatus tells whether a placed order is a position or rests.
type PlacedOrderStatus string

// The known values of [PlacedOrderStatus].
const (
	// Executed.
	PlacedOrderStatusOpen PlacedOrderStatus = "open"
	// Resting.
	PlacedOrderStatusPending PlacedOrderStatus = "pending"
)

// PendingOrderType is the broker's pending-order type.
type PendingOrderType string

// The known values of [PendingOrderType].
const (
	// Buy limit.
	PendingOrderTypeBuyLimit PendingOrderType = "BUY_LIMIT"
	// Sell limit.
	PendingOrderTypeSellLimit PendingOrderType = "SELL_LIMIT"
	// Buy stop.
	PendingOrderTypeBuyStop PendingOrderType = "BUY_STOP"
	// Sell stop.
	PendingOrderTypeSellStop PendingOrderType = "SELL_STOP"
	// Buy stop-limit.
	PendingOrderTypeBuyStopLimit PendingOrderType = "BUY_STOP_LIMIT"
	// Sell stop-limit.
	PendingOrderTypeSellStopLimit PendingOrderType = "SELL_STOP_LIMIT"
)

// PendingOrderKind is a pending order's type without its side.
type PendingOrderKind string

// The known values of [PendingOrderKind].
const (
	// Limit.
	PendingOrderKindLimit PendingOrderKind = "LIMIT"
	// Stop.
	PendingOrderKindStop PendingOrderKind = "STOP"
	// Stop-limit (MT5 only).
	PendingOrderKindStopLimit PendingOrderKind = "STOP_LIMIT"
)

// CancelOrderType is the pending-order type a cancel-all is narrowed to.
type CancelOrderType string

// The known values of [CancelOrderType].
const (
	// Limit orders.
	CancelOrderTypeLimit CancelOrderType = "limit"
	// Stop orders.
	CancelOrderTypeStop CancelOrderType = "stop"
	// Stop-limit orders.
	CancelOrderTypeStopLimit CancelOrderType = "stopLimit"
)

// BatchStatus is the outcome of one item of a batch.
type BatchStatus string

// The known values of [BatchStatus].
const (
	// Done.
	BatchStatusOK BatchStatus = "ok"
	// Not done, or not known to be: see the item's code and outcome.
	BatchStatusFailed BatchStatus = "failed"
)

// TradeOutcome tells what is known of a trade request that failed (the outcome of a trade error or of a
// failed batch item).
//
// Absent when the broker itself refused the request (that answer has its own code, such as NO_MONEY or
// MARKET_CLOSED).
type TradeOutcome string

// The known values of [TradeOutcome].
const (
	// Nothing was sent to the broker; the same request can be made again.
	TradeOutcomeNotSent TradeOutcome = "not_sent"
	// The request was sent, but the broker's answer did not arrive, so it may have executed. Look for
	// it, and do not send it again: see [ErrServiceUnavailable].
	TradeOutcomeUnknown TradeOutcome = "unknown"
)

// PlaceOrderParams is an order to place ([OrdersService.Place]).
type PlaceOrderParams struct {
	// Market, limit or stop.
	Type OrderType `json:"type"`
	// The broker-native symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// Volume in lots.
	Volume float64 `json:"volume"`
	// The trigger price of a limit or stop order.
	Price *float64 `json:"price,omitzero"`
	// Stop-loss price.
	StopLoss *float64 `json:"stopLoss,omitzero"`
	// Take-profit price.
	TakeProfit *float64 `json:"takeProfit,omitzero"`
	// A comment to store with the order, up to 31 characters: a longer one is refused (400).
	Comment *string `json:"comment,omitzero"`
	// Pending-order time-in-force: GTC (default: rests until cancelled), DAY (expires at the broker's end of
	// trading day) or GTD (good till date: expires at ExpirationTime). Limit/stop orders only; a market order
	// that carries it is rejected with a validation error.
	TimeType *TimeType `json:"timeType,omitzero"`
	// When a good-till-date order expires: a native time, or an ISO 8601 string WITH an offset
	// ("2026-12-01T15:30:00Z"). Must be in the future. Sending it alone implies GTD; sending it beside GTC or
	// DAY is rejected. The broker keeps it to the second.
	ExpirationTime AnyTime `json:"expirationTime,omitzero"`
}

// ListPendingParams holds the filters of [OrdersService.ListPending].
type ListPendingParams struct {
	// How long (ms) the server may wait for a just-warmed connection's pending snapshot to settle. Pass 0 on
	// a hot poller to skip the wait.
	WaitMs *int64
}

// CancelAllOrdersParams holds the filters of [OrdersService.CancelAll]. All optional: a field left out is no
// filter on that axis (leave all three out to cancel every resting pending order on the account).
type CancelAllOrdersParams struct {
	// Only cancel pending orders on this broker-native symbol (case-insensitive).
	Symbol *string `json:"symbol,omitzero"`
	// Only cancel buy or sell pending orders.
	Side *OrderSide `json:"side,omitzero"`
	// Only cancel this order type.
	Type *CancelOrderType `json:"type,omitzero"`
}

// ModifyPendingParams holds the changes to a pending order ([OrdersService.ModifyPending]). A field left out
// keeps its current value.
type ModifyPendingParams struct {
	// New trigger price (the level at which the order activates).
	Price *float64 `json:"price,omitzero"`
	// New stop-loss price.
	StopLoss *float64 `json:"stopLoss,omitzero"`
	// New take-profit price.
	TakeProfit *float64 `json:"takeProfit,omitzero"`
}

// PlaceOrderResult is a placed order.
type PlaceOrderResult struct {
	// The position ticket, or the order ticket of a pending order. 0 = accepted, but the broker has not named the ticket
	// yet, as can happen to a pending order on a WEB account: do not place it again, look for it with
	// [OrdersService.ListPending].
	Ticket Ticket `json:"ticket"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// Market, limit or stop.
	Type OrderType `json:"type"`
	// Volume in lots.
	Volume float64 `json:"volume"`
	// The fill price, or the pending order's price.
	Price *float64 `json:"price"`
	// Stop-loss price; nil = not set.
	StopLoss *float64 `json:"stopLoss"`
	// Take-profit price; nil = not set.
	TakeProfit *float64 `json:"takeProfit"`
	// The order's comment.
	Comment *string `json:"comment"`
	// The time-in-force sent to the broker for a pending order (GTC when none was asked for); nil on a market
	// order.
	TimeType *TimeType `json:"timeType"`
	// The expiry of a good-till-date order, ISO 8601 UTC; nil otherwise.
	ExpirationTime *string `json:"expirationTime"`
	// Executed or resting.
	Status PlacedOrderStatus `json:"status"`
	// When it was placed (ISO-8601 UTC).
	Timestamp string `json:"timestamp"`
}

// PendingOrder is a resting (unfilled) pending order.
//
// Side and OrderType are derived from the broker's pending-order Type (e.g. BUY_LIMIT → side BUY, order type
// LIMIT). MT4 and MT5 accounts return the same row; MT4 has no stop-limit orders, so LimitPrice is always nil
// there.
type PendingOrder struct {
	// The order ticket.
	Ticket TicketText `json:"ticket"`
	// The symbol.
	Symbol string `json:"symbol"`
	// The broker's pending-order type.
	Type PendingOrderType `json:"type"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// The type without its side.
	OrderType PendingOrderKind `json:"orderType"`
	// Volume in lots.
	Volume float64 `json:"volume"`
	// Trigger price: the level at which the order activates.
	Price float64 `json:"price"`
	// The limit price of a stop-limit order.
	LimitPrice *float64 `json:"limitPrice"`
	// Stop-loss price; 0 = not set.
	StopLoss float64 `json:"stopLoss"`
	// Take-profit price; 0 = not set.
	TakeProfit float64 `json:"takeProfit"`
	// ISO-8601 UTC. nil only on an MT4 account while its server time offset is not known yet: the time is
	// then in BrokerSetTime.
	SetTime *string `json:"setTime"`
	// The expiry of a good-till-date order, ISO-8601 UTC; nil for good-till-cancelled and for a DAY order
	// (which has no instant: see TimeType). On an MT4 account while its server time offset is not known yet,
	// an order that has an expiration also reads nil here, with the time in BrokerExpirationTime.
	ExpirationTime *string `json:"expirationTime"`
	// The order's time-in-force as the broker holds it: GTC, DAY (removed at the end of the broker's trading
	// day), GTD (removed at ExpirationTime) or GTD_DAY. nil when it could not be read.
	TimeType *TimeType `json:"timeType"`
	// MT4 only, and only while the server time offset is not known yet: SetTime on the broker's wall clock,
	// with no offset suffix (e.g. "2026-11-12T11:31:16").
	BrokerSetTime *string `json:"brokerSetTime"`
	// MT4 only, same condition: the order's expiration on the broker's wall clock.
	BrokerExpirationTime *string `json:"brokerExpirationTime"`
	// Comment set at placement (e.g. a strategy tag); empty when none.
	Comment string `json:"comment"`
	// EA magic number the order was placed with; 0 = manual / non-EA (a real 0). Exact up to 2^53.
	Magic int64 `json:"magic"`
	// The id of the ARMED OCO group this order is a leg of (placed with [OCOService.Place] or linked with
	// [OCOService.Link]), or nil when it is in none, or when the server does not send it: use
	// [OCOService.List] then.
	OCOGroupID *string `json:"ocoGroupId"`
}

// PendingOrdersResponse is the answer of the pending-orders endpoint.
type PendingOrdersResponse struct {
	// The resting orders.
	Orders []PendingOrder `json:"orders"`
}

// CancelPendingResult is a cancelled pending order.
type CancelPendingResult struct {
	// The order ticket.
	Ticket Ticket `json:"ticket"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// Always true.
	Cancelled bool `json:"cancelled"`
	// When it was cancelled (ISO-8601 UTC).
	Timestamp string `json:"timestamp"`
}

// CancelAllOrdersResult is one pending order's outcome in a [OrdersService.CancelAll] fan-out.
type CancelAllOrdersResult struct {
	// The order ticket.
	Ticket Ticket `json:"ticket"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// Whether it was cancelled.
	Status BatchStatus `json:"status"`
	// true on a successful cancel; absent on a failure.
	Cancelled *bool `json:"cancelled"`
	// Failure code: present only when Status is failed. TRADE_UNCONFIRMED means the cancel was sent but its
	// outcome is unknown: look at the pending orders, and again later.
	Code *string `json:"code"`
	// What is known of a failed cancel; absent on a broker refusal and on success.
	Outcome *TradeOutcome `json:"outcome"`
	// Human-readable failure reason: present only when Status is failed.
	Reason *string `json:"reason"`
}

// BatchSummary holds the tallies of a close-all or cancel-all.
type BatchSummary struct {
	// How many matched.
	Requested int64 `json:"requested"`
	// How many succeeded.
	OK int64 `json:"ok"`
	// How many failed.
	Failed int64 `json:"failed"`
}

// CancelAllOrdersResponse is the response of [OrdersService.CancelAll]. Always HTTP 200: no matching pending
// orders is an empty success (no results, all-zero summary), never an error.
type CancelAllOrdersResponse struct {
	// One entry per matching order.
	Results []CancelAllOrdersResult `json:"results"`
	// The tallies.
	Summary BatchSummary `json:"summary"`
}

// ModifyPendingResult is a modified pending order.
type ModifyPendingResult struct {
	// The order ticket.
	Ticket Ticket `json:"ticket"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// The trigger price in force.
	Price float64 `json:"price"`
	// The stop-loss in force; 0 = not set.
	StopLoss float64 `json:"stopLoss"`
	// The take-profit in force; 0 = not set.
	TakeProfit float64 `json:"takeProfit"`
	// When it was modified (ISO-8601 UTC).
	Timestamp string `json:"timestamp"`
}
