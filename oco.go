package tickerall

import "context"

// OCOService manages OCO (one-cancels-other) pairs.
//
// Two pending legs on ONE account; when one FILLS, the server cancels the sibling immediately (durable,
// event-driven, restart-safe). ANY fill counts, a partial one included: the sibling is cancelled, the group
// is triggered, and the unfilled remainder of the filled leg keeps working as a normal order.
//
// Pro/Enterprise only. MT5 hedging accounts only: an MT4 account (OCO_MT4_UNSUPPORTED) and a netting account
// (OCO_NETTING_UNSUPPORTED) are refused with a 422. NOT atomic: a price gap through both levels can fill both
// before the cancel lands. Placing requires an Idempotency-Key (the SDK sends one automatically): once a
// placement succeeded, a retry with the same key returns the same group rather than arming a second pair. One
// call counts once against the order rate limit.
type OCOService struct{ core *core }

// Place arms a new OCO pair: exactly two pending legs (limit or stop) on this account. The first to fill triggers
// the group and cancels the other.
//
// A leg takes the pending-order fields Comment, TimeType and ExpirationTime, e.g. a breakout pair that dies with the
// trading day:
//
//	pair, err := client.OCO.Place(ctx, accountID, tickerall.PlaceOCOParams{Legs: [2]tickerall.OCOLegParams{
//		{Type: "stop", Symbol: "EURUSD", Side: "BUY", Volume: 0.1, Price: 1.09, TimeType: new(tickerall.TimeTypeDay)},
//		{Type: "stop", Symbol: "EURUSD", Side: "SELL", Volume: 0.1, Price: 1.08, TimeType: new(tickerall.TimeTypeDay)},
//	}})
func (s *OCOService) Place(ctx context.Context, accountID string, params PlaceOCOParams, opts ...IdempotentOption) (*OCOGroup, error) {
	return idempotent[OCOGroup](ctx, s.core, post("/v1/accounts/{}/oco", accountID).json(params), opts)
}

// Link arms an OCO group over two pending orders that ALREADY rest on this account: when one fills, the server
// cancels the other. Neither order is modified. Returns the same group object as Place.
//
// Both must be limit or stop orders; a ticket that is not resting, is already in an armed group, or is a
// stop-limit order is refused with a 422 whose code says which (OCO_ORDER_NOT_PENDING, OCO_ALREADY_LINKED,
// …). The account is refused exactly as by Place, with the same codes (MT5 hedging accounts only).
func (s *OCOService) Link(ctx context.Context, accountID string, params LinkOCOParams, opts ...IdempotentOption) (*OCOGroup, error) {
	var body struct {
		Tickets [2]string `json:"tickets"`
	}
	for i, ticket := range params.Tickets {
		text, err := ticketText("a ticket", ticket)
		if err != nil {
			return nil, err
		}
		body.Tickets[i] = text
	}
	return idempotent[OCOGroup](ctx, s.core, post("/v1/accounts/{}/oco/link", accountID).json(body), opts)
}

// Unlink disarms an armed OCO group and leaves BOTH orders resting (use Cancel to cancel them).
//
// Returns the group with status unlinked. Safe to repeat. While a fill or a cancel of the group is being
// handled it is refused with 409 OCO_SETTLING and nothing changes: send it again.
func (s *OCOService) Unlink(ctx context.Context, groupID string, opts ...IdempotentOption) (*OCOGroup, error) {
	return idempotent[OCOGroup](ctx, s.core, post("/v1/oco/{}/unlink", groupID), opts)
}

// List lists this account's OCO groups, newest first.
func (s *OCOService) List(ctx context.Context, accountID string, opts ...CallOption) ([]OCOGroup, error) {
	body, err := call[OCOGroupsResponse](ctx, s.core, get("/v1/accounts/{}/oco", accountID), opts)
	if err != nil {
		return nil, err
	}
	return body.Groups, nil
}

// Cancel cancels a whole armed OCO group (both resting legs) by its id.
func (s *OCOService) Cancel(ctx context.Context, groupID string, opts ...IdempotentOption) (*CancelOCOResult, error) {
	return idempotent[CancelOCOResult](ctx, s.core, del("/v1/oco/{}", groupID), opts)
}
