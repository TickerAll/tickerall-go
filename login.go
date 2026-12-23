package tickerall

import (
	"maps"
	"strings"
)

// login is a broker login held in memory, for kept sessions and direct routing. It is never persisted and never
// logged. It can be sent again: a full one, or a session token with the account it reached.
type login struct {
	Broker         BrokerName    `json:"broker,omitzero"`
	Server         string        `json:"server,omitzero"`
	Account        AnyAccount    `json:"account,omitzero"`
	Password       Secret        `json:"password,omitzero"`
	SessionToken   Secret        `json:"sessionToken,omitzero"`
	TerminalType   *TerminalType `json:"terminalType,omitzero"`
	StableDevice   *bool         `json:"stableDevice,omitzero"`
	WebTerminalURL *string       `json:"webTerminalUrl,omitzero"`
	WebEndpoint    *string       `json:"webEndpoint,omitzero"`
}

// key identifies the account, however it is spelled.
func (l *login) key() string {
	account := ""
	if l.Account != nil {
		account = l.Account.String()
	}
	parts := []string{string(l.Broker), l.Server, account}
	for i, part := range parts {
		parts[i] = strings.ToLower(strings.TrimSpace(part))
	}
	return strings.Join(parts, "::")
}

// with returns the login with the credential that was just accepted for its account; without one, the remembered
// password worked, and the login stands.
func (l *login) with(password, sessionToken Secret) *login {
	accepted := *l
	if !password.IsZero() {
		accepted.Password, accepted.SessionToken = password, Secret{}
	} else if !sessionToken.IsZero() {
		accepted.Password, accepted.SessionToken = Secret{}, sessionToken
	}
	return &accepted
}

// SessionStart is what [SessionsService.Start] and [SessionsService.KeepAlive] connect with: a
// [SessionStartParams] or a [TokenSessionStartParams].
type SessionStart interface {
	// retained is what to keep of an accepted connect: the account named (a token connect learns it from the
	// answer), never IssueToken (a re-arm must not replace the token the caller just stored), and the issued
	// token instead of the password once one came back. It shares no memory with the params.
	retained(result *SessionStartResult) *login
}

func (p SessionStartParams) retained(result *SessionStartResult) *login {
	kept := &login{
		Broker: p.Broker, Server: p.Server, Account: copiedAccount(p.Account),
		Password: p.Password, SessionToken: p.SessionToken,
		TerminalType: copied(p.TerminalType), StableDevice: copied(p.StableDevice),
		WebTerminalURL: copied(p.WebTerminalURL), WebEndpoint: copied(p.WebEndpoint),
	}
	if p.SessionToken.IsZero() && !result.SessionToken.IsZero() {
		kept.Password, kept.SessionToken = Secret{}, result.SessionToken
	}
	return kept
}

func (p TokenSessionStartParams) retained(result *SessionStartResult) *login {
	kept := &login{
		Account: copiedAccount(p.Account), SessionToken: p.SessionToken,
		TerminalType: copied(p.TerminalType), StableDevice: copied(p.StableDevice),
	}
	if kept.Account == nil && result.Account != nil {
		kept.Account = AccountText(*result.Account)
	}
	if broker := cmpOr(p.Broker, result.Broker); broker != nil {
		kept.Broker = *broker
	}
	if server := cmpOr(p.Server, result.Server); server != nil {
		kept.Server = *server
	}
	return kept
}

func copied[T any](value *T) *T {
	if value == nil {
		return nil
	}
	return new(*value)
}

func copiedAccount(account AnyAccount) AnyAccount {
	switch pointer := account.(type) {
	case *AccountNumber:
		if pointer != nil {
			return *pointer
		}
		return nil
	case *AccountText:
		if pointer != nil {
			return *pointer
		}
		return nil
	}
	return account
}

func cmpOr[T any](first, second *T) *T {
	if first != nil {
		return first
	}
	return second
}

// keptSessions are the logins of [SessionsService.KeepAlive]. Guarded by core.mu.
type keptSessions struct {
	// Keeping an account again puts another pointer here, also for an equal login: a verdict on the old one, still
	// on its way, is then told apart.
	logins map[string]*login
	// Accounts whose remembered password the broker refused: not re-armed automatically until new credentials are
	// supplied or a manual re-arm succeeds.
	held map[string]bool
}

func (c *core) keptLogin(accountID string) *login {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.kept.logins[accountID]
}

// holdsLogin tells whether a login of this account is held, for a re-arm or for direct routing.
func (c *core) holdsLogin(accountID string) bool {
	return c.keptLogin(accountID) != nil || c.direct.holds(accountID)
}

func (c *core) keep(accountID string, kept *login) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.mayHold() {
		return
	}
	c.kept.logins[accountID] = kept
	delete(c.kept.held, accountID)
}

// accepted: the server took a reconnect with this credential, so direct routing and a kept session go on with it.
func (c *core) accepted(accountID string, password, sessionToken Secret) {
	c.direct.connectAccepted(accountID, password, sessionToken)
	c.acceptedKept(accountID, password, sessionToken)
}

func (c *core) acceptedKept(accountID string, password, sessionToken Secret) {
	if password.IsZero() && sessionToken.IsZero() {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if kept := c.kept.logins[accountID]; kept != nil && c.mayHold() {
		c.kept.logins[accountID] = kept.with(password, sessionToken)
		delete(c.kept.held, accountID)
	}
}

// forgetLogin drops what is held for an account that ended.
func (c *core) forgetLogin(accountID string) {
	c.forgetKept(accountID)
	c.direct.forget(accountID)
}

func (c *core) forgetKept(accountID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.kept.logins, accountID)
	delete(c.kept.held, accountID)
}

// forgetAll drops every login the client holds.
func (c *core) forgetAll() {
	c.mu.Lock()
	clear(c.kept.logins)
	clear(c.kept.held)
	c.mu.Unlock()
	c.direct.forgetAll()
}

// hold stops the automatic re-arm of an account whose login was refused, unless another one is kept by now.
func (c *core) hold(accountID string, refused *login) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if refused != nil && c.kept.logins[accountID] == refused {
		c.kept.held[accountID] = true
	}
}

// release ends a hold, and tells whether the login is still the kept one.
func (c *core) release(accountID string, accepted *login) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.kept.logins[accountID] != accepted {
		return false
	}
	delete(c.kept.held, accountID)
	return true
}

// keptIDs returns the accounts that are kept, without those on hold unless asked for.
func (c *core) keptIDs(held bool) map[string]bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	ids := make(map[string]bool, len(c.kept.logins))
	for id := range maps.Keys(c.kept.logins) {
		if held || !c.kept.held[id] {
			ids[id] = true
		}
	}
	return ids
}
