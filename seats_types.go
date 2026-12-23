package tickerall

// CreateSeatParams is a seat to create ([SeatsService.Create]).
type CreateSeatParams struct {
	// The id you assign the seat (1–191 chars), later sent as X-Tickerall-User.
	ExternalID string `json:"externalId"`
	// The seat's connection cap. The sum of all seat caps must stay ≤ your reserved capacity.
	MaxConnections int64 `json:"maxConnections"`
	// Your friendly label.
	Label Patch[string] `json:"label,omitzero"`
	// Optional UNIFORM per-seat rate-limit override (requests per minute); leave out (or null) to inherit
	// your tier default.
	RateLimit Patch[int64] `json:"rateLimit,omitzero"`
	// Optional PER-CLASS overrides, requests per minute by class (connect / order / candle / read), each a
	// positive number. Takes precedence over RateLimit for the named classes; leave out (or an empty map /
	// null) to inherit.
	RateLimits Patch[map[string]int64] `json:"rateLimits,omitzero"`
}

// UpdateSeatParams holds the changes to a seat ([SeatsService.Update]). A field left out is unchanged; null
// CLEARS the value.
type UpdateSeatParams struct {
	// The seat's connection cap.
	MaxConnections *int64 `json:"maxConnections,omitzero"`
	// Your friendly label.
	Label Patch[string] `json:"label,omitzero"`
	// The uniform rate-limit override (requests per minute).
	RateLimit Patch[int64] `json:"rateLimit,omitzero"`
	// Per-class overrides, requests per minute by class; null or an empty map clears them (→ inherit).
	RateLimits Patch[map[string]int64] `json:"rateLimits,omitzero"`
}

// SetSeatsEnablementParams is the body of [SeatsService.SetEnablement].
type SetSeatsEnablementParams struct {
	// Whether seats are enabled for your key.
	Enabled bool `json:"enabled"`
	// The cap of an auto-created seat; null CLEARS it (→ server default), left out it is unchanged.
	DefaultAutoCap Patch[int64] `json:"defaultAutoCap,omitzero"`
}

// CreateSeatTokenParams holds the options of [SeatsService.CreateToken].
type CreateSeatTokenParams struct {
	// Your friendly label for the token.
	Label Patch[string] `json:"label,omitzero"`
}

// Seat is a seat: one downstream sub-user under a white-label owner's key.
type Seat struct {
	// The seat's stable id (distinct from the owner-assigned ExternalID).
	ID string `json:"id"`
	// The owner (your key's account) this seat belongs to.
	OwnerID string `json:"ownerId"`
	// The id YOU assign the seat: the value you send as X-Tickerall-User.
	ExternalID string `json:"externalId"`
	// Your friendly label, or nil if none.
	Label *string `json:"label"`
	// The seat's connection cap: its slice of your reserved capacity.
	MaxConnections int64 `json:"maxConnections"`
	// Uniform per-seat request rate-limit override (requests per minute), or nil to inherit your tier
	// default. Applied to every request class except where RateLimits overrides it per class.
	RateLimit *int64 `json:"rateLimit"`
	// Per-CLASS request rate-limit overrides: requests per minute keyed by request class (connect / order /
	// candle / read), or nil. Precedence per class is its entry here → RateLimit (uniform) → your tier
	// default. A class left out of the map inherits per class; nil means inherit, never a 0 budget.
	RateLimits map[string]int64 `json:"rateLimits,omitzero"`
	// true if the seat was auto-created on first connect under an unknown id.
	AutoCreated bool `json:"autoCreated"`
	// Active connections under the seat right now.
	ConnectionsUsed int64 `json:"connectionsUsed"`
	// When it was created (ISO-8601 UTC).
	CreatedAt string `json:"createdAt"`
	// When it last changed (ISO-8601 UTC).
	UpdatedAt string `json:"updatedAt"`
}

// SeatsResponse is the answer of the seats endpoint.
type SeatsResponse struct {
	// Your seats.
	Seats []Seat `json:"seats"`
}

// SeatDeletion is the result of [SeatsService.Delete].
type SeatDeletion struct {
	// Whether it was deleted.
	Deleted bool `json:"deleted"`
	// The seat's external id.
	ExternalID string `json:"externalId"`
}

// SeatToken is a seat token's metadata: the plaintext secret is NEVER returned by a list.
type SeatToken struct {
	// The token's id.
	ID string `json:"id"`
	// Your friendly label, or nil if none.
	Label *string `json:"label"`
	// Last 4 chars of the plaintext, for display only.
	LastFour string `json:"lastFour"`
	// When it was created (ISO-8601 UTC).
	CreatedAt string `json:"createdAt"`
}

// SeatTokensResponse is the answer of the seat-tokens endpoint.
type SeatTokensResponse struct {
	// The seat's active tokens.
	Tokens []SeatToken `json:"tokens"`
}

// MintedSeatToken is the result of [SeatsService.CreateToken]: carries the plaintext Token ONCE. Store it
// immediately; it is never retrievable again.
type MintedSeatToken struct {
	// The token's id.
	ID string `json:"id"`
	// Your friendly label, or nil if none.
	Label *string `json:"label"`
	// Last 4 chars of the plaintext, for display only.
	LastFour string `json:"lastFour"`
	// When it was created (ISO-8601 UTC).
	CreatedAt string `json:"createdAt"`
	// The cf_seat_… secret, returned exactly once. Hand it to the seat's end user to use as a Bearer token.
	// Not logged or retrievable later.
	Token Secret `json:"token"`
}

// SeatTokenRevocation is the result of [SeatsService.RevokeToken].
type SeatTokenRevocation struct {
	// Whether it was revoked.
	Revoked bool `json:"revoked"`
	// The token's id.
	TokenID string `json:"tokenId"`
}

// SeatsEnablement is your seats-feature state ([SeatsService.GetEnablement]).
type SeatsEnablement struct {
	// Whether seats are enabled for your key.
	Enabled bool `json:"enabled"`
	// Cap drawn for an AUTO-created seat on first connect, or nil = the server default.
	DefaultAutoCap *int64 `json:"defaultAutoCap"`
}

// SeatUsageRow is one seat's line in a [SeatUsageReport].
type SeatUsageRow struct {
	// The seat's external id.
	ExternalID string `json:"externalId"`
	// Your friendly label, or nil if none.
	Label *string `json:"label"`
	// The seat's connection cap.
	MaxConnections int64 `json:"maxConnections"`
	// Active connections under the seat right now.
	ConnectionsUsed int64 `json:"connectionsUsed"`
}

// SeatUsageReport is the per-seat usage and capacity accounting ([SeatsService.Usage]). TickerAll bills you
// by RESERVED capacity (committed max), never active usage.
type SeatUsageReport struct {
	// Your committed max accounts: the billing basis.
	ReservedCapacity int64 `json:"reservedCapacity"`
	// What TickerAll bills you (the same as ReservedCapacity).
	BillableCapacity int64 `json:"billableCapacity"`
	// The sum of the seat caps, allocated out of your reserved capacity.
	AllocatedCapacity int64 `json:"allocatedCapacity"`
	// Reserved capacity not yet allocated to any seat.
	UnallocatedCapacity int64 `json:"unallocatedCapacity"`
	// Active connections across all seats.
	ConnectionsUsed int64 `json:"connectionsUsed"`
	// One line per seat.
	Seats []SeatUsageRow `json:"seats"`
}
