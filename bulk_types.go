package tickerall

import "encoding/json"

// BulkPlaceStatus is the outcome of one order of a bulk placement.
type BulkPlaceStatus string

// The known values of [BulkPlaceStatus].
const (
	// Placed.
	BulkPlaceStatusFilled BulkPlaceStatus = "filled"
	// Not placed, or not known to be: see Code and Outcome.
	BulkPlaceStatusFailed BulkPlaceStatus = "failed"
)

// MarginMode is the margin model of an account.
type MarginMode string

// The known values of [MarginMode].
const (
	// One aggregate position per symbol.
	MarginModeNetting MarginMode = "netting"
	// Independent positions per symbol.
	MarginModeHedging MarginMode = "hedging"
	// Exchange margin.
	MarginModeExchange MarginMode = "exchange"
)

// BulkInclude tells how deep a bulk account read goes.
type BulkInclude string

// The known values of [BulkInclude].
const (
	// The live account figures.
	BulkIncludeAccount BulkInclude = "account"
	// The open positions.
	BulkIncludePositions BulkInclude = "positions"
)

// BulkOrderInput is one order of [BulkService.Place]. The type defaults to market server-side; a limit or
// stop order needs Price.
type BulkOrderInput struct {
	// The account to place it on.
	AccountID string `json:"accountId"`
	// The broker-native symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side OrderSide `json:"side"`
	// Volume in lots.
	Volume float64 `json:"volume"`
	// Market (the default), limit or stop.
	Type *OrderType `json:"type,omitzero"`
	// The trigger price of a limit or stop order.
	Price *float64 `json:"price,omitzero"`
	// Stop-loss price.
	StopLoss *float64 `json:"stopLoss,omitzero"`
	// Take-profit price.
	TakeProfit *float64 `json:"takeProfit,omitzero"`
	// A comment to store with the order.
	Comment *string `json:"comment,omitzero"`
	// Pending-order time-in-force: GTC (default), DAY, or GTD with an ExpirationTime. Limit/stop legs only: a
	// market leg that carries it fails on its own with a validation error.
	TimeType *TimeType `json:"timeType,omitzero"`
	// Expiry of a good-till-date leg: a native time or an ISO 8601 string with an offset, in the future.
	ExpirationTime AnyTime `json:"expirationTime,omitzero"`
}

// BulkCloseItem is one position to close, by ticket.
type BulkCloseItem struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// The position ticket.
	Ticket Ticket `json:"ticket"`
	// The volume to close; the whole position when left out.
	Volume *float64 `json:"volume,omitzero"`
}

// BulkCloseTarget is the positions to close on one account, by filter.
type BulkCloseTarget struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// Only this account's own broker-native symbol.
	Symbol *string `json:"symbol,omitzero"`
	// Only buy or sell positions.
	Side *OrderSide `json:"side,omitzero"`
}

// BulkModifyPositionInput is one position to modify, by ticket.
type BulkModifyPositionInput struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// The position ticket.
	Ticket Ticket `json:"ticket"`
	// New stop-loss price.
	StopLoss *float64 `json:"stopLoss,omitzero"`
	// New take-profit price.
	TakeProfit *float64 `json:"takeProfit,omitzero"`
}

// BulkModifyPositionTarget is the per-account intent target for [BulkService.ModifyPositions]: set the
// stop-loss / take-profit on EVERY open position matching this account's own broker-native Symbol / Side (all
// open positions when neither is given). Each target carries its own symbol, so a mixed-broker roster works
// in one call.
type BulkModifyPositionTarget struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// Only this account's own broker-native symbol.
	Symbol *string `json:"symbol,omitzero"`
	// Only buy or sell positions.
	Side *OrderSide `json:"side,omitzero"`
	// New stop-loss price.
	StopLoss *float64 `json:"stopLoss,omitzero"`
	// New take-profit price.
	TakeProfit *float64 `json:"takeProfit,omitzero"`
}

// BulkCancelItem is one pending order to cancel, by ticket.
type BulkCancelItem struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// The order ticket.
	Ticket Ticket `json:"ticket"`
}

// BulkCancelTarget is the pending orders to cancel on one account, by filter.
type BulkCancelTarget struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// Only this account's own broker-native symbol.
	Symbol *string `json:"symbol,omitzero"`
}

// BulkModifyPendingInput is one pending order to modify, by ticket.
type BulkModifyPendingInput struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// The order ticket.
	Ticket Ticket `json:"ticket"`
	// New trigger price.
	Price *float64 `json:"price,omitzero"`
	// New stop-loss price.
	StopLoss *float64 `json:"stopLoss,omitzero"`
	// New take-profit price.
	TakeProfit *float64 `json:"takeProfit,omitzero"`
}

// BulkModifyPendingTarget is the per-account intent target for [BulkService.ModifyPending]: set the stop-loss
// / take-profit on EVERY pending order matching this account's Symbol (all pending orders when unset). No
// price: an entry price is per order; use explicit items to change it.
type BulkModifyPendingTarget struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// Only this account's own broker-native symbol.
	Symbol *string `json:"symbol,omitzero"`
	// New stop-loss price.
	StopLoss *float64 `json:"stopLoss,omitzero"`
	// New take-profit price.
	TakeProfit *float64 `json:"takeProfit,omitzero"`
}

// BulkPlaceResult is the per-order outcome of [BulkService.Place]. A Code of TRADE_UNCONFIRMED means the
// order was sent but its outcome is unknown: look for it, and do not send it again. See [ErrServiceUnavailable].
type BulkPlaceResult struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// Whether it was placed.
	Status BulkPlaceStatus `json:"status"`
	// The ticket.
	Ticket *TicketText `json:"ticket"`
	// The fill price, or the pending order's price.
	Price *float64 `json:"price"`
	// The symbol.
	Symbol *string `json:"symbol"`
	// Failure code.
	Code *string `json:"code"`
	// Human-readable failure reason.
	Reason *string `json:"reason"`
	// What is known of a failed order; absent on a broker refusal and on success.
	Outcome *TradeOutcome `json:"outcome"`
}

// BulkPlaceSummary holds the tallies of a bulk placement.
type BulkPlaceSummary struct {
	// How many orders were asked for.
	Total int64 `json:"total"`
	// How many were placed.
	Filled int64 `json:"filled"`
	// How many failed.
	Failed int64 `json:"failed"`
}

// BulkPlaceResponse is the answer of [BulkService.Place].
type BulkPlaceResponse struct {
	// One entry per order, in request order.
	Results []BulkPlaceResult `json:"results"`
	// The tallies.
	Summary BulkPlaceSummary `json:"summary"`
}

// BulkWriteResult is the per-item outcome of a bulk close / modify / cancel. Which of Closed / Cancelled /
// Modified is set depends on the method. An ok close also carries the booked closing deal. A Code of
// TRADE_UNCONFIRMED means it was sent but its outcome is unknown.
type BulkWriteResult struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// The ticket.
	Ticket *TicketText `json:"ticket"`
	// Whether it was done.
	Status BatchStatus `json:"status"`
	// The symbol.
	Symbol *string `json:"symbol"`
	// Buy or sell.
	Side *OrderSide `json:"side"`
	// Volume in lots.
	Volume *float64 `json:"volume"`
	// The price.
	Price *float64 `json:"price"`
	// The stop-loss in force.
	StopLoss *float64 `json:"stopLoss"`
	// The take-profit in force.
	TakeProfit *float64 `json:"takeProfit"`
	// Set by a close.
	Closed *bool `json:"closed"`
	// Set by a cancel.
	Cancelled *bool `json:"cancelled"`
	// Set by a modify.
	Modified *bool `json:"modified"`
	// Close only: the booked fill price; nil until booked.
	ClosePrice *float64 `json:"closePrice"`
	// Close only: the booked deal's ticket; nil until booked.
	DealTicket *string `json:"dealTicket"`
	// Close only: the booked profit; nil until booked.
	Profit *float64 `json:"profit"`
	// Close only: the booked swap; nil until booked.
	Swap *float64 `json:"swap"`
	// Close only: the booked commission; nil until booked.
	Commission *float64 `json:"commission"`
	// Failure code.
	Code *string `json:"code"`
	// Human-readable failure reason.
	Reason *string `json:"reason"`
	// What is known of a failed write; absent on a broker refusal and on success.
	Outcome *TradeOutcome `json:"outcome"`
}

// BulkWriteSummary holds the tallies of a bulk write.
type BulkWriteSummary struct {
	// How many items were handled.
	Total int64 `json:"total"`
	// How many succeeded.
	OK int64 `json:"ok"`
	// How many failed.
	Failed int64 `json:"failed"`
}

// BulkWriteResponse is the answer of a bulk close, modify or cancel.
type BulkWriteResponse struct {
	// One entry per item.
	Results []BulkWriteResult `json:"results"`
	// The tallies.
	Summary BulkWriteSummary `json:"summary"`
}

// BulkAccountState is one account in a [BulkService.ReadAccounts] response: the same object
// [AccountsService.Get] returns for that account, so the two never disagree.
//
// Account and Positions are present only while Status is online and Include asked for them. Fields marked
// "API v1.41.0+" are absent on an older API; nil is a real answer ("not known"), and false / 0 are real
// values.
type BulkAccountState struct {
	// The account's id.
	ID string `json:"id"`
	// The platform.
	Broker BrokerName `json:"broker"`
	// The broker's server name.
	Server string `json:"server"`
	// The broker login.
	AccountNumber string `json:"accountNumber"`
	// Your own reference for the account.
	ExternalRef *string `json:"externalRef"`
	// Whether it is a demo account.
	IsDemo bool `json:"isDemo"`
	// API v1.41.0+. The broker's own account group; nil until the account has connected once.
	Group *string `json:"group"`
	// API v1.41.0+. Broker server-local offset from UTC in seconds, last measured on this account; nil until
	// known, 0 = a UTC server.
	ServerTimeOffsetSeconds *int64 `json:"serverTimeOffsetSeconds"`
	// Connected right now.
	Hot bool `json:"hot"`
	// An opaque id of where the account is served.
	PoolID *string `json:"poolId"`
	// API v1.41.0+. The isolated API key that owns the account; nil = shared.
	OwnerAPIKeyID *string `json:"ownerApiKeyId"`
	// API v1.41.0+. true = the broker reports the login as read-only (an investor password): reads work,
	// trades answer 409 BROKER_READ_ONLY. false = full trading rights. nil = not known (the account is not
	// connected or connected only a few seconds ago). MT4 and MT5 alike.
	ReadOnly *bool `json:"readOnly"`
	// API v1.41.0+. The account's margin model, read from the live connection; nil when not known: the
	// account is not connected, connected only a few seconds ago, or is an MT4 account.
	MarginMode *MarginMode `json:"marginMode"`
	// Which terminal type the account uses.
	TerminalType *TerminalType `json:"terminalType"`
	// Configured always-hot.
	AlwaysHot bool `json:"alwaysHot"`
	// API v1.41.0+. nil = nothing is wrong. An ISO-8601 UTC time = the broker refused the account's
	// remembered password then; the account stays offline until one [SessionsService.Start] with the current
	// password.
	CredentialRejectedAt *string `json:"credentialRejectedAt"`
	// When the account last became connected; nil if it never has.
	LastHotAt *string `json:"lastHotAt"`
	// When the account was added (ISO-8601 UTC).
	CreatedAt string `json:"createdAt"`
	// The live connection status, as on [AccountsService.Get]: online = connected and its live figures were
	// read; offline = not connected (Hot false), or connected but the figures could not be read for this
	// response (Hot true: read again). Not the registration Status of [AccountListing].
	Status AccountLiveStatus `json:"status"`
	// The live figures as sent (the shape of [AccountInfo]).
	Account json.RawMessage `json:"account,omitzero"`
	// The open positions as sent (the shape of [Position]).
	Positions []json.RawMessage `json:"positions,omitzero"`
	// The true number of pending orders. The LIST is not inlined on bulk: read it from [AccountsService.Get]
	// (capped at 3000) or the canonical [OrdersService.ListPending]. Present on online rows.
	OrdersCount *int64 `json:"ordersCount"`
	// Whether OrdersCount is above 3000.
	OrdersTruncated *bool `json:"ordersTruncated"`
}

// BulkAccountsSummary holds the tallies of a bulk read.
type BulkAccountsSummary struct {
	// How many accounts are in the answer.
	Total int64 `json:"total"`
	// How many are online.
	Online int64 `json:"online"`
	// How many are offline.
	Offline int64 `json:"offline"`
}

// BulkAccountsResponse is the answer of [BulkService.ReadAccounts].
type BulkAccountsResponse struct {
	// One entry per account.
	Accounts []BulkAccountState `json:"accounts"`
	// The requested ids that name no account of yours.
	NotFound []string `json:"notFound,omitzero"`
	// The tallies.
	Summary BulkAccountsSummary `json:"summary"`
}

// BulkCloseInput is what [BulkService.ClosePositions] closes: EITHER explicit [BulkCloseItems] (optional partial
// volume) OR one of [BulkCloseTargets] per account with an optional symbol / side filter.
type BulkCloseInput interface {
	bulkClose(*request) *request
}

// BulkCloseItems are positions to close, by ticket.
type BulkCloseItems []BulkCloseItem

// BulkCloseTargets are accounts whose positions to close.
type BulkCloseTargets []BulkCloseTarget

// BulkModifyPositionsInput is what [BulkService.ModifyPositions] modifies: EITHER explicit [BulkModifyPositionItems]
// (by ticket) OR one of [BulkModifyPositionTargets] per account (by symbol / side).
type BulkModifyPositionsInput interface {
	bulkModifyPositions(*request) *request
}

// BulkModifyPositionItems are positions to modify, by ticket.
type BulkModifyPositionItems []BulkModifyPositionInput

// BulkModifyPositionTargets are accounts whose positions to modify.
type BulkModifyPositionTargets []BulkModifyPositionTarget

// BulkCancelInput is what [BulkService.CancelPending] cancels: EITHER explicit [BulkCancelItems] OR one of
// [BulkCancelTargets] per account, each with an optional broker-native symbol filter.
type BulkCancelInput interface {
	bulkCancel(*request) *request
}

// BulkCancelItems are pending orders to cancel, by ticket.
type BulkCancelItems []BulkCancelItem

// BulkCancelTargets are accounts whose pending orders to cancel.
type BulkCancelTargets []BulkCancelTarget

// BulkModifyPendingBody is what [BulkService.ModifyPending] modifies: EITHER explicit [BulkModifyPendingItems] (by
// ticket) OR one of [BulkModifyPendingTargets] per account (by symbol).
type BulkModifyPendingBody interface {
	bulkModifyPending(*request) *request
}

// BulkModifyPendingItems are pending orders to modify, by ticket.
type BulkModifyPendingItems []BulkModifyPendingInput

// BulkModifyPendingTargets are accounts whose pending orders to modify.
type BulkModifyPendingTargets []BulkModifyPendingTarget

func items[T any](req *request, list []T) *request {
	return req.json(struct {
		Items []T `json:"items"`
	}{list})
}

func targets[T any](req *request, list []T) *request {
	return req.json(struct {
		Targets []T `json:"targets"`
	}{list})
}

func (list BulkCloseItems) bulkClose(req *request) *request { return items(req, list) }

func (list BulkCloseTargets) bulkClose(req *request) *request {
	for _, target := range list {
		req.narrowed(filter{"symbol", target.Symbol}, filter{"side", (*string)(target.Side)})
	}
	return targets(req, list)
}

func (list BulkModifyPositionItems) bulkModifyPositions(req *request) *request {
	return items(req, list)
}

func (list BulkModifyPositionTargets) bulkModifyPositions(req *request) *request {
	for _, target := range list {
		req.narrowed(filter{"symbol", target.Symbol}, filter{"side", (*string)(target.Side)})
	}
	return targets(req, list)
}

func (list BulkCancelItems) bulkCancel(req *request) *request { return items(req, list) }

func (list BulkCancelTargets) bulkCancel(req *request) *request {
	for _, target := range list {
		req.narrowed(filter{"symbol", target.Symbol})
	}
	return targets(req, list)
}

func (list BulkModifyPendingItems) bulkModifyPending(req *request) *request { return items(req, list) }

func (list BulkModifyPendingTargets) bulkModifyPending(req *request) *request {
	for _, target := range list {
		req.narrowed(filter{"symbol", target.Symbol})
	}
	return targets(req, list)
}

// BulkReadOptions holds the filters of [BulkService.ReadAccounts].
type BulkReadOptions struct {
	// Restrict the read to these accounts; every account when left out.
	IDs []string
	// How deep the read goes.
	Include []BulkInclude
}
