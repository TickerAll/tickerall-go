package tickerall

import "context"

// SeatsService is white-label SEATS management (Enterprise, opt-in).
//
// A SEAT is one downstream customer/sub-user of a white-label OWNER. Every method here runs on your OWNER
// (environment/management) key, NOT under an acted-as seat header. To then ACT AS a seat (connect accounts,
// trade, read) use [Client.AsSeat], which returns a client that sends X-Tickerall-User: <external_id> on every call;
// or give a seat its own cf_seat_ token from CreateToken and let its end user build a client with that token
// as the API key.
//
// The seat caps add up to at most your reserved capacity; each seat sees only its own accounts. Seats must be
// enabled first (SetEnablement); until then every call here answers 404 SEATS_NOT_ENABLED.
type SeatsService struct{ core *core }

// Create creates a seat. 409 SEAT_ALREADY_EXISTS if the external id is taken; 422 if the sum of the seat caps would
// exceed your reserved capacity.
func (s *SeatsService) Create(ctx context.Context, params CreateSeatParams, opts ...CallOption) (*Seat, error) {
	return call[Seat](ctx, s.core, post("/v1/seats").json(params), opts)
}

// List lists all your seats, each with its live ConnectionsUsed.
func (s *SeatsService) List(ctx context.Context, opts ...CallOption) ([]Seat, error) {
	body, err := call[SeatsResponse](ctx, s.core, get("/v1/seats"), opts)
	if err != nil {
		return nil, err
	}
	return body.Seats, nil
}

// Get returns one seat with its live ConnectionsUsed. 404 SEAT_NOT_FOUND if unknown.
func (s *SeatsService) Get(ctx context.Context, externalID string, opts ...CallOption) (*Seat, error) {
	return call[Seat](ctx, s.core, get("/v1/seats/{}", externalID), opts)
}

// Update updates a seat.
//
// Any field left out is unchanged; Label, RateLimit and RateLimits set to [Null] are CLEARED (an empty
// RateLimits map also clears → inherit). RateLimits is a per-class map of requests per minute that takes
// precedence over the uniform RateLimit for the named classes (then the tier default). 422
// SEAT_CAP_BELOW_USED if the new cap is below the seat's current ConnectionsUsed; 422 if the sum of the caps
// would exceed your reserved capacity.
func (s *SeatsService) Update(ctx context.Context, externalID string, params UpdateSeatParams, opts ...CallOption) (*Seat, error) {
	return call[Seat](ctx, s.core, patch("/v1/seats/{}", externalID).json(params), opts)
}

// Delete deletes a seat. 409 SEAT_HOLDS_CONNECTIONS if it still holds live connections: disconnect them first.
func (s *SeatsService) Delete(ctx context.Context, externalID string, opts ...CallOption) (*SeatDeletion, error) {
	return call[SeatDeletion](ctx, s.core, del("/v1/seats/{}", externalID), opts)
}

// Usage returns the capacity accounting: reserved (billable) capacity, how much of it is allocated to seats, and
// each seat's connections against its cap.
func (s *SeatsService) Usage(ctx context.Context, opts ...CallOption) (*SeatUsageReport, error) {
	return call[SeatUsageReport](ctx, s.core, get("/v1/seats/usage"), opts)
}

// GetEnablement returns your current seats-feature state.
func (s *SeatsService) GetEnablement(ctx context.Context, opts ...CallOption) (*SeatsEnablement, error) {
	return call[SeatsEnablement](ctx, s.core, get("/v1/seats/enablement"), opts)
}

// SetEnablement turns seats on or off for your key (self-serve, Enterprise-only) and optionally sets the auto-create
// default cap.
//
// Turning seats OFF leaves your existing (non-seat) accounts working on your plain key. Requires a full (not
// read-only) key.
func (s *SeatsService) SetEnablement(ctx context.Context, params SetSeatsEnablementParams, opts ...CallOption) (*SeatsEnablement, error) {
	return call[SeatsEnablement](ctx, s.core, post("/v1/seats/enablement").json(params), opts)
}

// CreateToken mints a direct-access token for a seat.
//
// The plaintext cf_seat_… secret is returned exactly ONCE (Token): store it immediately; it is never
// retrievable again and is confined to this one seat. The seat's end user then uses it as the API key of
// their own [Client].
func (s *SeatsService) CreateToken(ctx context.Context, externalID string, params CreateSeatTokenParams, opts ...CallOption) (*MintedSeatToken, error) {
	return call[MintedSeatToken](ctx, s.core, post("/v1/seats/{}/tokens", externalID).json(params), opts)
}

// ListTokens lists a seat's tokens: METADATA ONLY (id, label, last 4, creation time), never the secret.
func (s *SeatsService) ListTokens(ctx context.Context, externalID string, opts ...CallOption) ([]SeatToken, error) {
	body, err := call[SeatTokensResponse](ctx, s.core, get("/v1/seats/{}/tokens", externalID), opts)
	if err != nil {
		return nil, err
	}
	return body.Tokens, nil
}

// RevokeToken revokes ONE of a seat's tokens: independent (no cascade to sibling seats, other tokens, or your
// environment/management key). 404 SEAT_TOKEN_NOT_FOUND if the token id isn't this seat's.
func (s *SeatsService) RevokeToken(ctx context.Context, externalID, tokenID string, opts ...CallOption) (*SeatTokenRevocation, error) {
	req := del("/v1/seats/{}/tokens/{}", externalID, tokenID)
	return call[SeatTokenRevocation](ctx, s.core, req, opts)
}
