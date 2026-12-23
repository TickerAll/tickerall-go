package tickerall

import "context"

// AccountsService reads and manages the accounts of your roster.
type AccountsService struct{ core *core }

// List returns every account of your roster.
func (s *AccountsService) List(ctx context.Context, opts ...CallOption) ([]AccountListing, error) {
	accounts, err := call[[]AccountListing](ctx, s.core, get("/v1/accounts"), opts)
	if err != nil {
		return nil, err
	}
	return *accounts, nil
}

// Get returns one account: its live figures, positions and pending orders when it is online.
func (s *AccountsService) Get(ctx context.Context, accountID string, opts ...CallOption) (*AccountDetail, error) {
	return call[AccountDetail](ctx, s.core, get("/v1/accounts/{}", accountID).forAccount(accountID), opts)
}

// Symbols returns the broker-native symbol names the account can trade.
func (s *AccountsService) Symbols(ctx context.Context, accountID string, opts ...CallOption) ([]string, error) {
	body, err := call[SymbolsResponse](ctx, s.core, get("/v1/accounts/{}/symbols", accountID).forAccount(accountID).directly(accountID), opts)
	if err != nil {
		return nil, err
	}
	return body.Symbols, nil
}

// SymbolSpecs returns the per-symbol volume specs (min / max / step) for this account's tradeable symbols. Use
// them to check an order volume before placing it.
//
// Each spec carries SpecSource: broker (the broker pushed it, authoritative) or derived (filled from category
// defaults, best-effort), or on MT4 default (placeholder limits; the broker decides at order time, so
// validate leniently). Available on MT4 and MT5; an MT4 spec is never broker.
func (s *AccountsService) SymbolSpecs(ctx context.Context, accountID string, opts ...CallOption) ([]SymbolSpec, error) {
	body, err := call[SymbolSpecsResponse](ctx, s.core, get("/v1/accounts/{}/symbol-specs", accountID).forAccount(accountID).directly(accountID), opts)
	if err != nil {
		return nil, err
	}
	return body.Specs, nil
}

// Remove removes a broker account from your roster.
//
// This disconnects its live connection and drops it from your account list and billing; it does NOT touch the
// broker account itself or any open positions. To undo it, connect the same account again with
// [SessionsService.Start]. Idempotent: removing an already-removed account succeeds.
//
// Once the API has said yes, the credentials held for the account are dropped, as [SessionsService.End] does: it is no
// longer kept alive. After an error they are still held.
func (s *AccountsService) Remove(ctx context.Context, accountID string, opts ...CallOption) (*AccountRemoval, error) {
	a, err := s.core.plain(ctx, del("/v1/accounts/{}", accountID).forAccount(accountID), opts)
	if err != nil {
		return nil, err
	}
	s.core.forgetLogin(accountID)
	return result[AccountRemoval](a)
}

// Disconnect disconnects (cools) a broker account's LIVE session WITHOUT removing it.
//
// Distinct from Remove: this keeps the account in your roster (it stays listed, just not hot) and merely
// tears the live broker connection down, so it re-warms on the next Reconnect. The broker account and any
// open positions are untouched. Use it to stop a session, free a hot slot, or force a clean re-warm.
// Idempotent: a no-op if the account is already cold.
//
// Once the API has said yes, the credentials held for the account are dropped, as [SessionsService.End] does: it is no
// longer kept alive, or it would be connected again. After an error they are still held.
func (s *AccountsService) Disconnect(ctx context.Context, accountID string, opts ...IdempotentOption) (*AccountDisconnect, error) {
	a, err := s.core.keyed(ctx, post("/v1/accounts/{}/disconnect", accountID).forAccount(accountID), opts)
	if err != nil {
		return nil, err
	}
	s.core.forgetLogin(accountID)
	return result[AccountDisconnect](a)
}

// Migrate switches which terminal type the account's connection uses (MOBILE or WEB) on a live account.
//
// Broker-side state (open positions, pending orders, balance) lives on the account, not the connection, so it
// is preserved across the switch. The switch is zero-gap (the new transport is warmed before the old is
// dropped) and runs only when the account is idle (no in-flight trade, otherwise 409).
//
// Migrating to WEB requires the broker's web-terminal URL (unless one is already cached on the account from a
// prior web connect); WebEndpoint is an optional WebSocket override. Returns status noop when already on to.
func (s *AccountsService) Migrate(ctx context.Context, accountID string, to TerminalType, params MigrateParams, opts ...IdempotentOption) (*AccountMigration, error) {
	req := post("/v1/accounts/{}/migrate", accountID).json(struct {
		To TerminalType `json:"to"`
		MigrateParams
	}{to, params})
	return idempotent[AccountMigration](ctx, s.core, req.forAccount(accountID), opts)
}

// MigrateKey moves a broker account between shared and an isolated API key, in place.
//
// Pass an isolated key's id to move the account under that key (only that key, plus your dashboard, will then
// see it); pass nil to make it shared again. The live broker session is NOT dropped: a warm account stays
// warm, positions/orders/balance untouched. Only shared ↔ an isolated key are valid moves (moving directly
// between two isolated keys is rejected: go via shared). Migrated is false when the account is already
// there.
func (s *AccountsService) MigrateKey(ctx context.Context, accountID string, ownerAPIKeyID *string, opts ...IdempotentOption) (*AccountKeyMigration, error) {
	req := post("/v1/accounts/{}/migrate-key", accountID).json(struct {
		OwnerAPIKeyID *string `json:"ownerApiKeyId"`
	}{ownerAPIKeyID})
	return idempotent[AccountKeyMigration](ctx, s.core, req.forAccount(accountID), opts)
}

// Reconnect re-warms a COLD listed account by id, supplying at most the broker password.
//
// TickerAll already holds the broker, server, full account number and the account's transport, so you never
// re-enter the (masked) number: pass the id from List and the password. Use this to bring back an account
// whose Hot is false (e.g. after your app or TickerAll restarted).
//
// Leave the password out only for an account that has a remembered password (opt-in remembered credentials,
// Pro and Enterprise): the remembered one is then used, and a refusal fails with [APIError.CredentialRejected].
// Otherwise TickerAll does not store broker passwords. The transport defaults to the account's persisted
// terminal type and web-terminal URL; set them only to change it (or to supply the URL on a broker's first
// web connect).
//
// It returns the type [SessionsService.Start] does, but does not say whether the account is a demo account
// (SessionStartResult.IsDemoKnown is false). For an account that is kept alive, the password or token accepted here becomes
// the one it is re-armed with.
//
// Session tokens: set SessionToken instead of Password to reconnect with the account's token. A token is
// issued only by [SessionsService.Start] with the full login and IssueToken; a password reconnect here
// issues none (and lifts a revoke's block).
func (s *AccountsService) Reconnect(ctx context.Context, accountID string, params ReconnectParams, opts ...IdempotentOption) (*SessionStartResult, error) {
	req := post("/v1/accounts/{}/reconnect", accountID).json(params)
	started, err := idempotent[reconnected](ctx, s.core, req.forAccount(accountID), opts)
	if err != nil {
		return nil, err
	}
	s.core.accepted(accountID, params.Password, params.SessionToken)
	return &started.SessionStartResult, nil
}

// RememberPassword chooses remembered credentials for ONE account, overriding the account-wide setting.
//
// on remembers it even with the account-wide switch off (Pro and Enterprise; ConsentText required). off never
// remembers it and destroys what is stored now (every plan). inherit follows the account-wide switch.
func (s *AccountsService) RememberPassword(ctx context.Context, accountID string, choice RememberChoice, params RememberPasswordParams, opts ...CallOption) (*RememberChoiceResult, error) {
	if params.ConsentText != nil && *params.ConsentText == "" {
		params.ConsentText = nil
	}
	req := patch("/v1/accounts/{}/remember-password", accountID).json(struct {
		Choice RememberChoice `json:"choice"`
		RememberPasswordParams
	}{choice, params})
	return call[RememberChoiceResult](ctx, s.core, req.forAccount(accountID), opts)
}

// SetAlias sets (or clears) a custom alias for one account.
//
// The alias is stored server-side, so it is the same across every device and API client, and it is returned
// on List and Get as Alias. Pass nil or an empty string to clear it. Max 120 characters. The account's broker
// display name (Name) and id are unaffected: you pick which of the id, Name and Alias to show.
func (s *AccountsService) SetAlias(ctx context.Context, accountID string, alias *string, opts ...CallOption) (*AccountAliasResult, error) {
	req := patch("/v1/accounts/{}/alias", accountID).json(struct {
		Alias *string `json:"alias"`
	}{alias})
	return call[AccountAliasResult](ctx, s.core, req.forAccount(accountID), opts)
}
