package tickerall

import "context"

// PositionsService closes and modifies positions, and schedules their expiration.
//
// Read the open positions with [AccountsService.Get].
type PositionsService struct{ core *core }

// Close closes a position, or part of it with a Volume. Leave it out to close all of it.
func (s *PositionsService) Close(ctx context.Context, accountID string, ticket AnyTicket, params ClosePositionParams, opts ...IdempotentOption) (*ClosePositionResult, error) {
	req := del("/v1/accounts/{}/positions/{}", accountID).ticket(ticket).json(params)
	return idempotent[ClosePositionResult](ctx, s.core, req.forAccount(accountID).directly(accountID), opts)
}

// CloseAll flattens the account: it closes every open position in one call, optionally narrowed by symbol and/or side
// (an empty [CloseAllPositionsParams] closes everything).
//
// The server reads the open positions once and closes the matches in parallel. No matching position is an
// empty success (no results), not an error. Each position's outcome is in Results; Summary tallies them.
func (s *PositionsService) CloseAll(ctx context.Context, accountID string, params CloseAllPositionsParams, opts ...IdempotentOption) (*CloseAllPositionsResponse, error) {
	req := post("/v1/accounts/{}/positions/close-all", accountID).json(params).narrowed(
		filter{"symbol", params.Symbol}, filter{"side", (*string)(params.Side)})
	return idempotent[CloseAllPositionsResponse](ctx, s.core, req.forAccount(accountID).directly(accountID), opts)
}

// Modify changes a position's stop-loss and/or take-profit.
func (s *PositionsService) Modify(ctx context.Context, accountID string, ticket AnyTicket, params ModifyPositionParams, opts ...IdempotentOption) (*ModifyPositionResult, error) {
	req := patch("/v1/accounts/{}/positions/{}", accountID).ticket(ticket).json(params)
	return idempotent[ModifyPositionResult](ctx, s.core, req.forAccount(accountID).directly(accountID), opts)
}

// SetExpiration schedules an auto-close ("expiration") on an open position: TickerAll closes it at expireAt
// (options-style). Durable and restart-safe. Setting one again replaces it.
//
// Pro/Enterprise only. expireAt is a [TimeText] (ISO-8601) or a [Time], and must be in the future.
func (s *PositionsService) SetExpiration(ctx context.Context, accountID string, ticket AnyTicket, expireAt AnyTime, opts ...IdempotentOption) (*ExpirationSchedule, error) {
	req := post("/v1/accounts/{}/positions/{}/expiration", accountID).ticket(ticket)
	if isNil(expireAt) {
		return nil, argumentErrorf("the expiration time is missing")
	}
	req.json(struct {
		ExpireAt AnyTime `json:"expireAt"`
	}{expireAt})
	return idempotent[ExpirationSchedule](ctx, s.core, req, opts)
}

// ClearExpiration clears the scheduled auto-close on a position (if any).
func (s *PositionsService) ClearExpiration(ctx context.Context, accountID string, ticket AnyTicket, opts ...IdempotentOption) (*ClearExpirationResult, error) {
	req := del("/v1/accounts/{}/positions/{}/expiration", accountID).ticket(ticket)
	return idempotent[ClearExpirationResult](ctx, s.core, req, opts)
}

// ListExpirations lists this account's position-expiration schedules, newest first.
func (s *PositionsService) ListExpirations(ctx context.Context, accountID string, opts ...CallOption) ([]ExpirationSchedule, error) {
	body, err := call[ExpirationsResponse](ctx, s.core, get("/v1/accounts/{}/expirations", accountID), opts)
	if err != nil {
		return nil, err
	}
	return body.Expirations, nil
}

// CancelExpiration cancels a scheduled expiration by its id.
func (s *PositionsService) CancelExpiration(ctx context.Context, expirationID string, opts ...IdempotentOption) (*CancelExpirationResult, error) {
	return idempotent[CancelExpirationResult](ctx, s.core, del("/v1/expirations/{}", expirationID), opts)
}
