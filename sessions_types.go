package tickerall

import "reflect"

// BrokerName is the trading platform of a broker account.
type BrokerName string

// The known values of [BrokerName].
const (
	// MetaTrader 4.
	BrokerNameMT4 BrokerName = "mt4"
	// MetaTrader 5.
	BrokerNameMT5 BrokerName = "mt5"
)

// TerminalType tells which terminal type a connection uses: mobile (the default), web or
// client (a desktop terminal).
//
// All expose the full surface (account, quotes, positions, history). Web requires the broker's web-terminal
// URL; Mobile and Client take neither web field. The terminal type determines the broker-assigned order
// origin (ENUM_DEAL_REASON).
type TerminalType string

// The known values of [TerminalType].
const (
	// Orders carry DEAL_REASON_WEB.
	TerminalTypeWeb TerminalType = "WEB"
	// Orders carry DEAL_REASON_MOBILE.
	TerminalTypeMobile TerminalType = "MOBILE"
	// Orders carry DEAL_REASON_CLIENT, the desktop-terminal origin: useful where a venue distinguishes
	// desktop-placed orders.
	TerminalTypeClient TerminalType = "CLIENT"
)

// PasswordUpdate tells what became of a different password sent for an account that was already connected.
type PasswordUpdate string

// The known values of [PasswordUpdate].
const (
	// The account switched to it.
	PasswordUpdateApplied PasswordUpdate = "applied"
	// It was not adopted (a password of the other kind, for example): the account stays on its password and
	// nothing is stored.
	PasswordUpdateKept PasswordUpdate = "kept"
)

// SessionTokenError tells why a connect that asked for a session token got none.
type SessionTokenError string

// The known values of [SessionTokenError].
const (
	// The broker did not confirm this password on this connect.
	SessionTokenErrorPasswordNotVerified SessionTokenError = "PASSWORD_NOT_VERIFIED"
	// The password could not be stored; retry.
	SessionTokenErrorUnavailable SessionTokenError = "SESSION_TOKEN_UNAVAILABLE"
)

// SessionStatus is the status of a started session.
type SessionStatus string

// The known values of [SessionStatus].
const (
	// The account is connected.
	SessionStatusConnected SessionStatus = "connected"
)

// SessionStartParams connects a broker account with its full login ([SessionsService.Start]).
//
// A Web session needs WebTerminalURL: web terminals are per-broker-domain. A Mobile (default) or
// Client session takes neither web field.
type SessionStartParams struct {
	// The platform: mt4 or mt5.
	Broker BrokerName `json:"broker"`
	// The broker's server name, e.g. Exness-MT5Trial7.
	Server string `json:"server"`
	// The broker login, sent as a number or a string as you give it.
	Account AnyAccount `json:"account"`
	// The broker password.
	//
	// Omit it only for an account that has a remembered password (opt-in remembered credentials, Pro and
	// Enterprise): the remembered one is then used. If the broker refuses that one, the call fails with 401
	// BROKER_AUTH_FAILED and APIError.CredentialRejected is true.
	Password Secret `json:"password,omitzero"`
	// With Password and the full login: ask for a session token (Pro and Enterprise; accepted on
	// [SessionsService.Start] / KeepAlive only, a reconnect answers 400).
	//
	// Once the broker accepts the password, the result carries SessionToken, shown this once; later connects
	// can send that token instead of the password. Issuing stores the broker password encrypted
	// (remembered credentials on for this account) and replaces any earlier token for the account.
	IssueToken *bool `json:"issueToken,omitzero"`
	// A session token for this account, instead of Password (never both). [TokenSessionStartParams] is the
	// usual way to connect with one.
	SessionToken Secret `json:"sessionToken,omitzero"`
	// Use the same device identity on every connect of this account. Default false; most applications leave it
	// off.
	StableDevice *bool `json:"stableDevice,omitzero"`
	// Which terminal type the connection uses; Mobile when left out.
	TerminalType *TerminalType `json:"terminalType,omitzero"`
	// Web only: the broker's web-terminal URL, e.g. https://mt5.yourbroker.com.
	//
	// The service derives the WebSocket endpoint from it. Persisted on the account, so reconnects on the same
	// broker can reuse it.
	WebTerminalURL *string `json:"webTerminalUrl,omitzero"`
	// Web only, advanced: an explicit WebSocket endpoint override, e.g. wss://host/path, for the rare broker
	// whose WS host/path differs from the WebTerminalURL derivation.
	WebEndpoint *string `json:"webEndpoint,omitzero"`
}

// TokenSessionStartParams connects with a session token instead of the broker password.
//
// The token names the account, so Broker / Server / Account are optional (sent, they must match it). A wrong
// or revoked token fails with 401 SESSION_TOKEN_INVALID; a stored password the broker refused fails with 401
// BROKER_AUTH_FAILED and APIError.CredentialRejected is true: connect once with the current password.
type TokenSessionStartParams struct {
	// The session token.
	SessionToken Secret `json:"sessionToken"`
	// The platform, if you want it checked against the token.
	Broker *BrokerName `json:"broker,omitzero"`
	// The server name, if you want it checked against the token.
	Server *string `json:"server,omitzero"`
	// The account number, if you want it checked against the token.
	Account AnyAccount `json:"account,omitzero"`
	// Which terminal type the connection uses.
	TerminalType *TerminalType `json:"terminalType,omitzero"`
	// Pin a stable device identity (see SessionStartParams.StableDevice).
	StableDevice *bool `json:"stableDevice,omitzero"`
}

// TokenReconnectParams reconnects the account a session token belongs to ([SessionsService.Reconnect]).
type TokenReconnectParams struct {
	// The session token.
	SessionToken Secret `json:"sessionToken"`
	// Pin a stable device identity (see SessionStartParams.StableDevice).
	StableDevice *bool `json:"stableDevice,omitzero"`
	// Which terminal type the connection uses.
	TerminalType *TerminalType `json:"terminalType,omitzero"`
	// The broker's web-terminal URL, for a Web connection.
	WebTerminalURL *string `json:"webTerminalUrl,omitzero"`
	// An explicit WebSocket endpoint override, for a Web connection.
	WebEndpoint *string `json:"webEndpoint,omitzero"`
}

// SessionStartResult is the answer to a session start or a reconnect.
type SessionStartResult struct {
	// The account's id: every other call takes it.
	AccountID string `json:"accountId"`
	// Whether it is a demo account, as the broker verified it. It says something only when IsDemoKnown is true.
	IsDemo bool `json:"isDemo"`
	// Whether the answer said if it is a demo account. A start does; a reconnect does not, and then IsDemo is false
	// without a meaning: read [AccountListing] or [AccountDetail] instead.
	IsDemoKnown bool `json:"isDemoKnown"`
	// Always connected.
	Status SessionStatus `json:"status"`
	// When the session expires (ISO-8601 UTC).
	ExpiresAt string `json:"expiresAt"`
	// A different password was sent for an account that was already connected: whether the account switched
	// to it or kept its own. When it was kept, nothing is stored: reconnect the account
	// ([AccountsService.Reconnect]) to switch. nil when no different password was sent. A switch that could
	// not be completed answers 503 PASSWORD_CHECK_UNAVAILABLE, and a refused password 401.
	PasswordUpdate *PasswordUpdate `json:"passwordUpdate"`
	// The session token, when the request set IssueToken: shown only in this answer. Store it like a
	// password.
	SessionToken Secret `json:"sessionToken"`
	// Set instead of SessionToken when the connect succeeded but no token was issued.
	SessionTokenError *SessionTokenError `json:"sessionTokenError"`
	// On a token connect: the platform of the account the token reached.
	Broker *BrokerName `json:"broker"`
	// On a token connect: the server of the account the token reached. On a reconnect: that of the account.
	Server *string `json:"server"`
	// On a token connect: the account number the token reached. On a reconnect: that of the account.
	Account *string `json:"account"`
}

func (r *SessionStartResult) read(value any) bool {
	fields, ok := value.(map[string]any)
	if !ok {
		return false
	}
	readFields(reflect.ValueOf(r).Elem(), fields)
	_, r.IsDemoKnown = fields["isDemo"].(bool)
	return true
}

// reconnected reads the answer of a reconnect. It has a list with the one account, and carries an address and a grant,
// which are left behind here. One that names no account is not readable.
type reconnected struct{ SessionStartResult }

func (r *reconnected) read(value any) bool {
	fields, _ := value.(map[string]any)
	if _, named := fields["accountId"]; named {
		return r.SessionStartResult.read(value)
	}
	accounts, _ := fields["accounts"].([]any)
	if len(accounts) == 0 || textField(accounts[0], "accountRef") == "" {
		return false
	}
	account := accounts[0].(map[string]any)
	return r.SessionStartResult.read(map[string]any{
		"accountId": account["accountRef"], "status": string(SessionStatusConnected), "expiresAt": fields["expiresAt"],
		"server": account["server"], "account": account["account"], "passwordUpdate": account["passwordUpdate"],
	})
}

// TokenRevocation is the answer to [SessionsService.RevokeToken].
type TokenRevocation struct {
	// The account the token belonged to.
	AccountID string `json:"accountId"`
	// false = the account had no token.
	Revoked bool `json:"revoked"`
}

// PendingRearmAccount is an always-hot account that currently has no live connection: it died (e.g. TickerAll
// restarted) and needs a credentials refresh. Returned by [SessionsService.PendingRearm].
type PendingRearmAccount struct {
	// The account's id.
	ID string `json:"id"`
	// The platform.
	Broker BrokerName `json:"broker"`
	// The broker's server name.
	Server string `json:"server"`
	// The broker login.
	AccountNumber string `json:"accountNumber"`
}

// RevokeTarget is what [SessionsService.RevokeToken] revokes: the token of an account, or a token itself. Set exactly
// one of the two.
type RevokeTarget struct {
	// The account whose token to revoke.
	AccountID string
	// The token to revoke.
	SessionToken Secret
}
