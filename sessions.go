package tickerall

import (
	"context"
	"errors"
)

// SessionsService connects, reconnects and ends broker sessions.
type SessionsService struct{ core *core }

// Start connects a broker account.
//
// The password may be left out only for an account that has a remembered password (opt-in remembered
// credentials); the request then carries no password at all. Pass [TokenSessionStartParams] to connect with a
// session token instead (see IssueToken).
//
// For an account that is kept alive, the password or token accepted here becomes the one it is re-armed with.
func (s *SessionsService) Start(ctx context.Context, params SessionStart, opts ...IdempotentOption) (*SessionStartResult, error) {
	return s.start(ctx, params, false, opts)
}

// KeepAlive starts a session AND keeps it alive: the broker credentials are cached in this process's memory (never
// persisted) so the client transparently re-arms the account if it later goes cold, e.g. after a TickerAll
// restart.
//
// Pair with an always-hot account for a connection that stays up with no manual reconnect. StopKeepAlive ends the
// re-arms; End, [AccountsService.Remove] and [AccountsService.Disconnect] also drop the credentials. Started without a
// password (a remembered one), a re-arm sends none either. It is re-armed with the login that worked last: a password or
// token that Start, Reconnect or [AccountsService.Reconnect] connected it with replaces the one before.
func (s *SessionsService) KeepAlive(ctx context.Context, params SessionStart, opts ...IdempotentOption) (*SessionStartResult, error) {
	return s.start(ctx, params, true, opts)
}

// Reconnect reconnects the account a session token belongs to, with the token alone: no account id, no password. Same as
// [AccountsService.Reconnect] with SessionToken, same result: it does not say whether the account is a demo account
// (SessionStartResult.IsDemoKnown is false).
func (s *SessionsService) Reconnect(ctx context.Context, params TokenReconnectParams, opts ...IdempotentOption) (*SessionStartResult, error) {
	req := post("/v1/sessions/reconnect").json(params)
	started, err := idempotent[reconnected](ctx, s.core, req, opts)
	if err != nil {
		return nil, err
	}
	s.core.accepted(started.AccountID, Secret{}, params.SessionToken)
	return &started.SessionStartResult, nil
}

// RevokeToken revokes the account's session token: it stops working at once, and a new connect by API key then needs the
// password (one with neither token nor password answers 401 SESSION_TOKEN_REQUIRED).
//
// A live connection stays up and the API key keeps working on it; End disconnects it. The stored password
// stays (turn remembered credentials off for the account to destroy it). The account keeps running.
//
// Pass the account id (revoked: false = there was none), or RevokeTarget.SessionToken to revoke by the token
// alone: a token that is unknown, already revoked or replaced, or another customer's then fails with 401
// SESSION_TOKEN_INVALID. A new token needs Start with the full login (broker, server, account, password) and
// IssueToken.
func (s *SessionsService) RevokeToken(ctx context.Context, target RevokeTarget, opts ...CallOption) (*TokenRevocation, error) {
	var req *request
	switch {
	case (target.AccountID == "") == target.SessionToken.IsZero():
		return nil, argumentErrorf("name either an account id or a session token to revoke")
	case target.AccountID != "":
		req = del("/v1/sessions/{}/token", target.AccountID)
	default:
		req = del("/v1/sessions/token").json(struct {
			SessionToken Secret `json:"sessionToken"`
		}{target.SessionToken})
	}
	return call[TokenRevocation](ctx, s.core, req, opts)
}

// StopKeepAlive stops auto-re-arming an account. The session stays up.
//
// It does not take the login out of memory: direct routing (on by default, see [WithMesh]) holds it, and sends it to
// renew its short-lived token, until End, [AccountsService.Remove], [AccountsService.Disconnect] or [Client.Close].
func (s *SessionsService) StopKeepAlive(accountID string) {
	s.core.forgetKept(accountID)
}

// Rearm manually re-arms a kept account now (a fresh session start with the cached credentials).
//
// Normally unnecessary, since the client re-arms on demand, but useful to proactively recover accounts listed
// by PendingRearm. Fails with code NO_KEPT_CREDENTIALS when the account is not kept.
func (s *SessionsService) Rearm(ctx context.Context, accountID string, opts ...CallOption) error {
	timeout, err := s.core.callTimeout(opts)
	if err != nil {
		return err
	}
	ctx, release := s.core.scope(ctx)
	defer release()
	return s.core.rearm(ctx, accountID, after(timeout))
}

// PendingRearm lists the always-hot accounts that currently have no live connection: they need a credentials refresh
// (e.g. after a TickerAll restart). Poll this after a suspected outage; the next call or stream reconnect also
// re-arms them automatically.
func (s *SessionsService) PendingRearm(ctx context.Context, opts ...CallOption) ([]PendingRearmAccount, error) {
	body, err := call[pendingRearm](ctx, s.core, get("/v1/always-hot/pending"), opts)
	if err != nil {
		return nil, err
	}
	return body.Pending, nil
}

// RearmPending re-arms every pending account we hold kept credentials for (the ones we actually can recover). Returns the
// ids of the accounts it re-armed. One whose login failed is not among them: PendingRearm still lists it.
func (s *SessionsService) RearmPending(ctx context.Context, opts ...CallOption) ([]string, error) {
	pending, err := s.PendingRearm(ctx, opts...)
	if err != nil {
		return nil, err
	}
	kept := s.core.keptIDs(true)
	rearmed := []string{}
	for _, account := range pending {
		if !kept[account.ID] {
			continue
		}
		err := s.Rearm(ctx, account.ID)
		if err == nil {
			rearmed = append(rearmed, account.ID)
		} else if ctx.Err() != nil || errors.Is(err, ErrClosed) {
			return rearmed, err
		}
	}
	return rearmed, nil
}

// End ends a session. Also stops keeping it alive and drops every credential held for it, so no broker password
// lingers in memory after the session is gone.
func (s *SessionsService) End(ctx context.Context, accountID string, opts ...CallOption) error {
	req := del("/v1/sessions/{}", accountID)
	if req.err != nil {
		return req.err
	}
	s.core.forgetLogin(accountID)
	_, err := s.core.plain(ctx, req, opts)
	return err
}

type pendingRearm struct {
	Pending []PendingRearmAccount `json:"pending"`
}

func (s *SessionsService) start(
	ctx context.Context, params SessionStart, keep bool, opts []IdempotentOption,
) (*SessionStartResult, error) {
	if isNil(params) {
		return nil, argumentErrorf("there is no login to connect with")
	}
	started, err := idempotent[SessionStartResult](ctx, s.core, post("/v1/sessions").json(params), opts)
	if err != nil {
		return nil, err
	}
	login := params.retained(started)
	// Kept: the account did not take this password, so it replaces no login held for it.
	stands := started.PasswordUpdate != nil && *started.PasswordUpdate == PasswordUpdateKept &&
		s.core.holdsLogin(started.AccountID)
	if !stands {
		s.core.direct.retain(started.AccountID, login)
	}
	if keep {
		s.core.keep(started.AccountID, login)
	} else if !stands {
		s.core.acceptedKept(started.AccountID, login.Password, login.SessionToken)
	}
	return started, nil
}
