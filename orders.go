package tickerall

import "context"

// OrdersService places, lists, modifies and cancels orders.
type OrdersService struct{ core *core }

// Place places a market, limit or stop order.
func (s *OrdersService) Place(ctx context.Context, accountID string, params PlaceOrderParams, opts ...IdempotentOption) (*PlaceOrderResult, error) {
	req := post("/v1/accounts/{}/orders", accountID).json(params)
	return idempotent[PlaceOrderResult](ctx, s.core, req.forAccount(accountID).directly(accountID), opts)
}

// ListPending lists the account's resting pending orders (limit / stop), on MT4 and MT5 accounts.
//
// WaitMs lets a just-warmed connection's pending snapshot settle; pass 0 on a hot poller to skip the wait.
func (s *OrdersService) ListPending(ctx context.Context, accountID string, params ListPendingParams, opts ...CallOption) ([]PendingOrder, error) {
	req := get("/v1/accounts/{}/orders/pending", accountID).addInt("waitMs", params.WaitMs)
	body, err := call[PendingOrdersResponse](ctx, s.core, req.forAccount(accountID).directly(accountID), opts)
	if err != nil {
		return nil, err
	}
	return body.Orders, nil
}

// CancelPending cancels a resting pending order by its ticket. Works on MT4 and MT5 accounts.
func (s *OrdersService) CancelPending(ctx context.Context, accountID string, ticket AnyTicket, opts ...IdempotentOption) (*CancelPendingResult, error) {
	req := del("/v1/accounts/{}/orders/{}", accountID).ticket(ticket)
	return idempotent[CancelPendingResult](ctx, s.core, req.forAccount(accountID).directly(accountID), opts)
}

// CancelAll cancels every resting pending order on the account in one call, optionally narrowed by symbol, side and/or
// type (an empty [CancelAllOrdersParams] cancels everything).
//
// The server lists the pending orders once and cancels the matches in parallel. No matching order is an empty
// success (no results), not an error. Each order's outcome is in Results; Summary tallies them.
func (s *OrdersService) CancelAll(ctx context.Context, accountID string, params CancelAllOrdersParams, opts ...IdempotentOption) (*CancelAllOrdersResponse, error) {
	req := post("/v1/accounts/{}/orders/cancel-all", accountID).json(params).narrowed(
		filter{"symbol", params.Symbol}, filter{"side", (*string)(params.Side)}, filter{"type", (*string)(params.Type)})
	return idempotent[CancelAllOrdersResponse](ctx, s.core, req.forAccount(accountID).directly(accountID), opts)
}

// ModifyPending modifies a resting pending order's trigger price / stop-loss / take-profit.
//
// Any field you leave out is preserved at its current value. Provide at least one. Works on MT4 and MT5
// accounts.
func (s *OrdersService) ModifyPending(ctx context.Context, accountID string, ticket AnyTicket, params ModifyPendingParams, opts ...IdempotentOption) (*ModifyPendingResult, error) {
	req := patch("/v1/accounts/{}/orders/{}", accountID).ticket(ticket).json(params)
	return idempotent[ModifyPendingResult](ctx, s.core, req.forAccount(accountID).directly(accountID), opts)
}
