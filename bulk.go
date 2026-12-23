package tickerall

import "context"

// BulkService holds the bulk operations across MANY accounts in a single call.
//
// The server fans each request out to every named account and returns a per-account result plus a summary.
// These are NOT account-scoped: there is no automatic re-arm, and one Idempotency-Key covers the whole
// fan-out.
type BulkService struct{ core *core }

// Place places orders across many accounts.
//
// Each element names its own account, and an account may appear more than once (several legs on one account);
// results come back in request order. The type defaults to market server-side (a limit or stop order needs a
// price).
func (s *BulkService) Place(ctx context.Context, orders []BulkOrderInput, opts ...IdempotentOption) (*BulkPlaceResponse, error) {
	req := post("/v1/bulk/orders").json(struct {
		Orders []BulkOrderInput `json:"orders"`
	}{orders})
	return idempotent[BulkPlaceResponse](ctx, s.core, req, opts)
}

// ClosePositions closes positions across many accounts. Pass EITHER explicit items (ticket, optional partial volume)
// OR one target per account with an optional symbol / side filter to close every matching position.
func (s *BulkService) ClosePositions(ctx context.Context, input BulkCloseInput, opts ...IdempotentOption) (*BulkWriteResponse, error) {
	if isNil(input) {
		return nil, argumentErrorf("there is nothing to close")
	}
	return idempotent[BulkWriteResponse](ctx, s.core, input.bulkClose(post("/v1/bulk/positions/close")), opts)
}

// ModifyPositions modifies the stop-loss / take-profit on positions across many accounts: one item per position, or
// one target per account.
func (s *BulkService) ModifyPositions(ctx context.Context, input BulkModifyPositionsInput, opts ...IdempotentOption) (*BulkWriteResponse, error) {
	if isNil(input) {
		return nil, argumentErrorf("there is nothing to modify")
	}
	return idempotent[BulkWriteResponse](ctx, s.core, input.bulkModifyPositions(post("/v1/bulk/positions/modify")), opts)
}

// CancelPending cancels resting pending orders across many accounts. Pass EITHER explicit items (ticket) OR one
// target per account with an optional symbol filter to cancel every matching pending order.
func (s *BulkService) CancelPending(ctx context.Context, input BulkCancelInput, opts ...IdempotentOption) (*BulkWriteResponse, error) {
	if isNil(input) {
		return nil, argumentErrorf("there is nothing to cancel")
	}
	return idempotent[BulkWriteResponse](ctx, s.core, input.bulkCancel(post("/v1/bulk/orders/cancel")), opts)
}

// ModifyPending modifies the trigger price / stop-loss / take-profit on pending orders across many accounts.
func (s *BulkService) ModifyPending(ctx context.Context, input BulkModifyPendingBody, opts ...IdempotentOption) (*BulkWriteResponse, error) {
	if isNil(input) {
		return nil, argumentErrorf("there is nothing to modify")
	}
	return idempotent[BulkWriteResponse](ctx, s.core, input.bulkModifyPending(post("/v1/bulk/orders/modify")), opts)
}

// ReadAccounts reads the state for many accounts at once.
//
// IDs restricts the read (default: your whole roster); Include chooses the payload depth (account and/or
// positions; both when left out). Each row is what [AccountsService.Get] returns for that account (connection
// status, ReadOnly, MarginMode, CredentialRejectedAt included), so there is no need to read accounts one by
// one. A plain read: no idempotency, no body.
func (s *BulkService) ReadAccounts(ctx context.Context, options BulkReadOptions, opts ...CallOption) (*BulkAccountsResponse, error) {
	req := get("/v1/bulk/accounts").addList("ids", options.IDs)
	include := make([]string, len(options.Include))
	for i, part := range options.Include {
		include[i] = string(part)
	}
	return call[BulkAccountsResponse](ctx, s.core, req.addList("include", include), opts)
}
