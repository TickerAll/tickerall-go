package tickerall

// HistoryCoverageReason tells why a history list is not known to be the account's whole history.
type HistoryCoverageReason string

// The known values of [HistoryCoverageReason].
const (
	// The account's history had not finished loading on this connection. Read again shortly: the list is then
	// either whole or HistoryLoadFailed.
	HistoryCoverageReasonHistoryStillLoading HistoryCoverageReason = "history_still_loading"
	// It could not be loaded on this connection (or the broker did not answer the request for it); it loads
	// again when the account reconnects.
	HistoryCoverageReasonHistoryLoadFailed HistoryCoverageReason = "history_load_failed"
	// The history was loaded for a recent window only (an MT4 account limited to a window, or an MT5 account
	// connected with terminal type CLIENT): the list covers that window, not the whole account.
	HistoryCoverageReasonBrokerSessionWindow HistoryCoverageReason = "broker_session_window"
)

// HistoryCoverage is the coverage marker of a history list.
type HistoryCoverage string

// The known values of [HistoryCoverage].
const (
	// The list is not known to be the account's whole history.
	HistoryCoveragePartial HistoryCoverage = "partial"
)

// HistoryOrderState tells how an order ended, the broker's own verdict: a rejected order is REJECTED and an
// expired one EXPIRED, never CANCELED.
type HistoryOrderState string

// The known values of [HistoryOrderState].
const (
	// Filled.
	HistoryOrderStateFilled HistoryOrderState = "FILLED"
	// Cancelled. An order that filled in part and was then cancelled reads this with its fills.
	HistoryOrderStateCanceled HistoryOrderState = "CANCELED"
	// Rejected.
	HistoryOrderStateRejected HistoryOrderState = "REJECTED"
	// Expired. An order that filled in part and then expired reads this with its fills.
	HistoryOrderStateExpired HistoryOrderState = "EXPIRED"
	// Filled in part, and the record still says so; it always has DealCount above 0.
	HistoryOrderStatePartial HistoryOrderState = "PARTIAL"
	// The state could not be read; treat it as not filled.
	HistoryOrderStateUnknown HistoryOrderState = "UNKNOWN"
)

// OrderFillingType is an order's filling type, by MT5's names (ORDER_FILLING_*).
type OrderFillingType string

// The known values of [OrderFillingType].
const (
	// Fill or kill.
	OrderFillingTypeFOK OrderFillingType = "FOK"
	// Immediate or cancel.
	OrderFillingTypeIOC OrderFillingType = "IOC"
	// Return.
	OrderFillingTypeReturn OrderFillingType = "RETURN"
	// Book or cancel.
	OrderFillingTypeBOC OrderFillingType = "BOC"
)

// DealEntry tells which way a deal changed its position.
type DealEntry string

// The known values of [DealEntry].
const (
	// Opens or adds.
	DealEntryIn DealEntry = "IN"
	// Closes or reduces.
	DealEntryOut DealEntry = "OUT"
	// Turns the position around.
	DealEntryInOut DealEntry = "INOUT"
	// Closed by an opposite position.
	DealEntryOutBy DealEntry = "OUT_BY"
)

// BalanceOperationType is the kind of a balance operation. deposit / withdrawal are derived from the sign of
// amount; the rest map the broker's own ledger kinds. MT4 rows are deposit, withdrawal or credit.
type BalanceOperationType string

// The known values of [BalanceOperationType].
const (
	// Money in.
	BalanceOperationTypeDeposit BalanceOperationType = "deposit"
	// Money out.
	BalanceOperationTypeWithdrawal BalanceOperationType = "withdrawal"
	// Credit.
	BalanceOperationTypeCredit BalanceOperationType = "credit"
	// Charge.
	BalanceOperationTypeCharge BalanceOperationType = "charge"
	// Correction.
	BalanceOperationTypeCorrection BalanceOperationType = "correction"
	// Bonus.
	BalanceOperationTypeBonus BalanceOperationType = "bonus"
	// Commission.
	BalanceOperationTypeCommission BalanceOperationType = "commission"
	// A kind that is not recognised: see the raw DealType.
	BalanceOperationTypeOther BalanceOperationType = "other"
)

// HistoryParams holds the filters and paging of the trade, order and deal lists
// ([HistoryService]).
type HistoryParams struct {
	// Narrow to one broker-native symbol, e.g. "BTCUSDm".
	Symbol *string
	// Lower bound on close time: an ISO-8601 string, epoch seconds/ms, or a native time.
	From AnyTime
	// Upper bound on close time: an ISO-8601 string, epoch seconds/ms, or a native time.
	To AnyTime
	// Max rows per page (the server caps at 5000; defaults to 500).
	Limit *int64
	// Page cursor: the NextCursor from the previous page's response, passed back unchanged to the same
	// endpoint. Leave out for the first (newest) page.
	Cursor *string
	// How long (ms) the server may wait for the account's history to finish loading on a just-connected
	// account. Pass 0 on a hot poller to skip the wait.
	WaitMs *int64
}

// BalanceOperationsParams holds the filters of [HistoryService.BalanceOperations]. No symbol: balance
// operations are account-level.
type BalanceOperationsParams struct {
	// Only operations at/after this time (ISO-8601, epoch seconds, or a native time).
	From AnyTime
	// Only operations at/before this time.
	To AnyTime
	// Max rows per page. Server default 500, cap 5000.
	Limit *int64
	// Page cursor: the previous page's NextCursor. Leave out for the first (newest) page.
	Cursor *string
	// Settle wait (ms) for a just-connected account. Server default 4000; 0 skips it.
	WaitMs *int64
}

// HistoryPageInfo holds the fields every history response carries: the page cursor and the coverage marker.
type HistoryPageInfo struct {
	// True when older rows exist past this page.
	HasMore bool `json:"hasMore"`
	// Pass as cursor to get the next (older) page; nil on the last page.
	NextCursor *string `json:"nextCursor"`
	// Present, and always partial, when the list is not known to be the account's whole history. ABSENT
	// otherwise: there is no complete value and the SDK never fills one in.
	Coverage *HistoryCoverage `json:"coverage"`
	// Why the list is partial. Present only together with Coverage.
	CoverageReason *HistoryCoverageReason `json:"coverageReason"`
	// Present only on an MT4 account whose server time offset is not known yet: the rows' UTC times are then
	// nil, their Broker… twins carry the broker's wall-clock time, and ordering, paging and from / to used
	// that clock. Absent in every other case; read again once the offset is known.
	TimeBasis *TimeBasis `json:"timeBasis"`
	// Plain-language explanation that comes with TimeBasis.
	TimeBasisNote *string `json:"timeBasisNote"`
}

// HistoryTrade is a closed trade: one round trip from open to close.
type HistoryTrade struct {
	// Opening deal ticket: the round trip's identity.
	Ticket string `json:"ticket"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// Volume in lots.
	Volume float64 `json:"volume"`
	// Open price.
	OpenPrice float64 `json:"openPrice"`
	// Close price.
	ClosePrice float64 `json:"closePrice"`
	// ISO-8601 UTC. nil only on an MT4 account while its server time offset is not known yet: the time is
	// then in BrokerOpenTime.
	OpenTime *string `json:"openTime"`
	// ISO-8601 UTC. nil only on an MT4 account while its server time offset is not known yet: the time is
	// then in BrokerCloseTime.
	CloseTime *string `json:"closeTime"`
	// OpenTime in the broker's server-local zone (RFC 3339 with numeric offset); nil when the offset is not
	// known yet, except on an MT4 account, where it is then the broker's wall-clock time with no offset
	// suffix (e.g. "2026-11-12T18:06:12") and OpenTime is nil.
	BrokerOpenTime *string `json:"brokerOpenTime"`
	// CloseTime in the broker's server-local zone; same rules as BrokerOpenTime.
	BrokerCloseTime *string `json:"brokerCloseTime"`
	// Realised P/L in account currency; nil if the broker didn't report it. On MT4 it is before swap and
	// commission (net = profit + swap + commission).
	Profit *float64 `json:"profit"`
	// Swap.
	Swap float64 `json:"swap"`
	// Commission.
	Commission float64 `json:"commission"`
	// The position's stop-loss when it closed (on a partial row, when its latest part closed). Always a
	// number; 0 = no level was set. The level it was opened with is on its opening deal
	// (HistoryDeal.StopLoss).
	StopLoss float64 `json:"stopLoss"`
	// The position's take-profit when it closed; same rules as StopLoss. nil only when the row does not carry
	// one (possible on MT4).
	TakeProfit *float64 `json:"takeProfit"`
	// Closing deal ticket. On a row not yet matched to its closing deal (Complete is false) it is nil or
	// repeats Ticket; always nil on MT4 (a trade has one ticket).
	CloseTicket *string `json:"closeTicket"`
	// The broker's comment from the opening fill, verbatim (empty = none). nil only when the row does not
	// carry one (possible on MT4).
	Comment *string `json:"comment"`
	// EA magic number from the opening fill; 0 = manual / non-EA (a real 0). nil only when the row does not
	// carry one (possible on MT4).
	Magic *int64 `json:"magic"`
	// True when both legs were paired into a complete round trip.
	Complete bool `json:"complete"`
}

// HistoryOrder is one order from the account's history: every order that reached a final state (filled,
// cancelled, rejected, expired).
//
// Distinct from a round-trip [HistoryTrade] and from the individual fills ([HistoryDeal]); lets you reconcile
// intent (orders) against fills.
//
// The fields from Type down are set on MT4 accounts only. On MT4 a row is either a closed trade (ONE row from
// open to close, State FILLED, OrderTicket and PositionID both the trade's ticket) or a pending order that
// left the book without filling (CANCELED). On MT4 State is only ever FILLED or CANCELED: an order that
// expired also reads CANCELED, because MT4 does not tell an expiry from a cancel. Time is when the row became
// history: the trade's close, the order's removal. While the account's server time offset is not known yet,
// each UTC time is nil and its Broker… twin carries the broker's wall-clock time with no offset suffix.
type HistoryOrder struct {
	// Order ticket.
	OrderTicket TicketText `json:"orderTicket"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// Volume in lots.
	Volume float64 `json:"volume"`
	// The order's request / fill price.
	Price float64 `json:"price"`
	// ISO-8601 UTC. nil only on an MT4 account while its server time offset is not known yet: the time is
	// then in BrokerTime.
	Time *string `json:"time"`
	// The same instant in the broker's server-local zone (RFC 3339 with offset); nil when the offset is not
	// known yet, except on an MT4 account, where it is then the broker's wall-clock time with no offset
	// suffix (e.g. "2026-11-12T18:06:12") and Time is nil.
	BrokerTime *string `json:"brokerTime"`
	// Position this order opened or acted on; "0" for an order that never filled.
	PositionID TicketText `json:"positionId"`
	// How the order ended.
	State HistoryOrderState `json:"state"`
	// The order's filling type. A separate fact from State. Set on cancelled, rejected and expired orders;
	// nil on orders that have fills.
	FillingType *OrderFillingType `json:"fillingType"`
	// How many deal fills the order produced: normally 1 for a market order, 0 for an order that never filled
	// (0 is a real value). nil on an MT4 closed trade: MT4 has no deal records.
	DealCount *int64 `json:"dealCount"`
	// The order type: BUY | SELL for a trade, BUY_LIMIT | SELL_LIMIT | BUY_STOP | SELL_STOP for a pending
	// order.
	Type *string `json:"type"`
	// Stop-loss price.
	StopLoss *float64 `json:"stopLoss"`
	// Take-profit price; nil when the row does not carry it.
	TakeProfit *float64 `json:"takeProfit"`
	// The order's comment.
	Comment *string `json:"comment"`
	// EA magic number.
	Magic *int64 `json:"magic"`
	// Closed trade: when it opened (Price is the open price). ISO-8601 UTC.
	OpenTime *string `json:"openTime"`
	// Closed trade: when it closed (the same instant as Time).
	CloseTime *string `json:"closeTime"`
	// Closed trade: the close price.
	ClosePrice *float64 `json:"closePrice"`
	// Closed trade: gross profit, before swap and commission.
	Profit *float64 `json:"profit"`
	// Closed trade: swap.
	Swap *float64 `json:"swap"`
	// Closed trade: commission.
	Commission *float64 `json:"commission"`
	// Pending order: when it was placed.
	SetTime *string `json:"setTime"`
	// Pending order: its expiration; nil = none.
	ExpirationTime *string `json:"expirationTime"`
	// OpenTime on the broker's clock.
	BrokerOpenTime *string `json:"brokerOpenTime"`
	// CloseTime on the broker's clock.
	BrokerCloseTime *string `json:"brokerCloseTime"`
	// SetTime on the broker's clock.
	BrokerSetTime *string `json:"brokerSetTime"`
	// ExpirationTime on the broker's clock.
	BrokerExpirationTime *string `json:"brokerExpirationTime"`
}

// HistoryDeal is one executed DEAL fill from the account's history: the "Deals" view, distinct from a
// round-trip [HistoryTrade] and from a [HistoryOrder] (one row per order).
//
// A position's open and close legs are SEPARATE deal rows, linked by PositionID. Real buy/sell fills only:
// balance / credit ledger entries live on [HistoryService.BalanceOperations] instead.
type HistoryDeal struct {
	// This deal's own ticket (deal id).
	Ticket string `json:"ticket"`
	// Linked position ticket: groups a position's open + close fills (equals the deal ticket itself for a
	// self-referencing open).
	PositionID TicketText `json:"positionId"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Fill side.
	Side OrderSide `json:"side"`
	// Which way it changed the position.
	Entry DealEntry `json:"entry"`
	// Volume in lots.
	Volume float64 `json:"volume"`
	// Fill price.
	Price float64 `json:"price"`
	// The stop-loss level on this deal. On an IN deal: the level the position was opened with. On an OUT
	// deal: the position's level when that deal closed it. Always a number; 0 = no level was set.
	StopLoss float64 `json:"stopLoss"`
	// The take-profit level on this deal; same rules as StopLoss.
	TakeProfit float64 `json:"takeProfit"`
	// Realised P/L the broker booked on a closing (OUT) deal, account currency. ABSENT on an IN deal, which
	// books none: absent means "not booked", never 0.
	Profit *float64 `json:"profit"`
	// Swap booked on a closing deal; absent on an IN deal.
	Swap *float64 `json:"swap"`
	// Commission booked on a closing deal; absent on an IN deal.
	Commission *float64 `json:"commission"`
	// Execution time, ISO-8601 UTC.
	Time string `json:"time"`
	// The same instant in the broker's server-local zone (RFC 3339 with offset); nil when the offset is not
	// known yet.
	BrokerTime *string `json:"brokerTime"`
}

// BalanceOperation is one balance operation: money moving in or out of the account, as opposed to a trade
// (the MT5 DEAL_TYPE_BALANCE family).
//
// Shares no fields with [HistoryDeal] beyond ticket/time on purpose: a caller summing deals must never count
// a deposit as P/L.
type BalanceOperation struct {
	// The broker's deal ticket for the operation.
	Ticket string `json:"ticket"`
	// What kind of operation it is.
	Type BalanceOperationType `json:"type"`
	// The broker's raw ENUM_DEAL_TYPE, passed through unmapped. nil on MT4, which has no deal types (0 is a
	// real MT5 value, not "missing").
	DealType *int64 `json:"dealType"`
	// Signed amount in the account currency, exactly as the broker booked it: positive = money in, negative =
	// money out.
	Amount float64 `json:"amount"`
	// API v1.41.0+. The amount as the broker booked it; always equal to Amount. 0 is a real value. Absent
	// when the server does not send it, as are Symbol, PositionID and Comment.
	Profit *float64 `json:"profit"`
	// API v1.41.0+. The instrument the entry names. Filled only when the broker's entry carries one, and
	// brokers generally do not: nil otherwise. Always nil on MT4.
	Symbol *string `json:"symbol"`
	// API v1.41.0+. The position the entry belongs to, as a string (ids can exceed 2^53). Filled only when
	// the broker's entry carries one, and brokers generally do not: a dividend or adjustment tied to a
	// position usually names it only in Comment. nil otherwise, never "0". Always nil on MT4.
	PositionID *TicketText `json:"positionId"`
	// Transaction time, ISO-8601 UTC. nil only on an MT4 account while its server time offset is not known
	// yet: the time is then in BrokerTime.
	Time *string `json:"time"`
	// The same instant in the broker's server-local zone, RFC 3339 with the numeric offset (e.g.
	// "2026-09-12T18:44:08+03:00"). Lets you see the broker's own clock next to the UTC Time. nil when the
	// offset is not known on this session, except on an MT4 account, where it is then the broker's wall-clock
	// time with no offset suffix (e.g. "2026-11-12T18:06:12") and Time is nil.
	BrokerTime *string `json:"brokerTime"`
	// Broker account number the operation applies to.
	Account int64 `json:"account"`
	// API v1.41.0+. The broker's own text for the entry, as written (e.g. "Deposit"); nil when the broker
	// wrote none.
	Comment *string `json:"comment"`
}

// HistoryResponse is one page of closed trades, newest first.
type HistoryResponse struct {
	// The trades.
	Trades []HistoryTrade `json:"trades"`
	// The symbol filter in force, echoed.
	Symbol *string `json:"symbol"`
	// How many rows this page carries.
	Count int64 `json:"count"`
	// The lower bound in force, echoed.
	From *string `json:"from"`
	// The upper bound in force, echoed.
	To *string `json:"to"`
	// The page size in force.
	Limit int64 `json:"limit"`

	HistoryPageInfo
}

// HistoryOrdersResponse is one page of orders, newest first.
type HistoryOrdersResponse struct {
	// The orders.
	Orders []HistoryOrder `json:"orders"`
	// The symbol filter in force, echoed.
	Symbol *string `json:"symbol"`
	// How many rows this page carries.
	Count int64 `json:"count"`
	// The lower bound in force, echoed.
	From *string `json:"from"`
	// The upper bound in force, echoed.
	To *string `json:"to"`
	// The page size in force.
	Limit int64 `json:"limit"`

	HistoryPageInfo
}

// HistoryDealsResponse is one page of deals, newest first.
type HistoryDealsResponse struct {
	// The deals.
	Deals []HistoryDeal `json:"deals"`
	// The symbol filter in force, echoed.
	Symbol *string `json:"symbol"`
	// How many rows this page carries.
	Count int64 `json:"count"`
	// The lower bound in force, echoed.
	From *string `json:"from"`
	// The upper bound in force, echoed.
	To *string `json:"to"`
	// The page size in force.
	Limit int64 `json:"limit"`

	HistoryPageInfo
}

// BalanceOperationsResponse is one page of balance operations, newest first.
type BalanceOperationsResponse struct {
	// The operations.
	Operations []BalanceOperation `json:"operations"`
	// Always true: the list is bounded by what the broker provided on connect.
	Windowed bool `json:"windowed"`
	// Broker server-local minus UTC, seconds, measured from the broker's own records (each row's BrokerTime =
	// time + this). nil when not known on this session.
	ServerTimeOffsetSeconds *int64 `json:"serverTimeOffsetSeconds"`
	// How many rows this page carries.
	Count int64 `json:"count"`
	// The lower bound in force, echoed.
	From *string `json:"from"`
	// The upper bound in force, echoed.
	To *string `json:"to"`
	// The page size in force.
	Limit int64 `json:"limit"`

	HistoryPageInfo
}
