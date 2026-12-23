package tickerall

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// A grant is renewed this long before it expires, so no request races the expiry.
	refreshLead = 90 * time.Second
	// The life of a grant whose expiry cannot be read.
	defaultLife = time.Hour
)

// route is where to send a direct request, and its only authentication.
type route struct {
	restBase, wsBase string
	grant            Secret
	expires          time.Time
}

func (r *route) due() bool     { return time.Until(r.expires) <= refreshLead }
func (r *route) expired() bool { return !time.Now().Before(r.expires) }

type routing uint8

const (
	routeFound routing = iota
	// The discover was refused or failed.
	routeFailed
	// No answer in the time the caller had for it. It is still on its way.
	routeLate
)

// direct finds the endpoint that serves the connected accounts and the short-lived grant it takes, so that
// per-account calls and the stream skip the base URL. All its methods do nothing on nil.
type direct struct {
	core *core

	mu sync.Mutex
	// The full set is sent on every discover, so all accounts share one grant. In the order they came.
	logins []*login
	// Account id → login.
	accounts map[string]*login
	// The accounts the current endpoint serves.
	served  map[string]bool
	current *route
	running *discovery
	// Set when a discover was refused for a credential: repeating it would only repeat the refused login, so
	// nothing is discovered until the logins change.
	held bool
	// Counts changes to the logins.
	generation uint64
}

// discovery is the one discover on its way, shared by everyone who asks meanwhile.
type discovery struct {
	done   chan struct{}
	result routing
	stop   context.CancelFunc
	// How many wait for it. When the last one is cancelled it is stopped, unless one went on without it, whose
	// next call uses what it finds.
	waiting int
	wanted  bool
}

func newDirect(c *core) *direct {
	return &direct{core: c, accounts: make(map[string]*login), served: make(map[string]bool)}
}

// put keeps a login, in the place of the one there was for this account: the account id tells it, and so does the
// login itself, since an account that was removed and added again has another id. d.mu is held.
func (d *direct) put(accountID string, kept *login) {
	if !d.core.mayHold() {
		return
	}
	key, last := kept.key(), d.accounts[accountID]
	replaced := func(other *login) bool { return other == last || other.key() == key }
	for id, other := range d.accounts {
		if replaced(other) {
			d.accounts[id] = kept
		}
	}
	d.accounts[accountID] = kept
	if at := slices.IndexFunc(d.logins, replaced); at < 0 {
		d.logins = append(d.logins, kept)
	} else {
		d.logins = slices.DeleteFunc(d.logins, replaced)
		d.logins = slices.Insert(d.logins, at, kept)
	}
	d.changed()
}

func (d *direct) changed() {
	d.held = false
	d.generation++
}

// retain keeps the login of a connected account; connecting it again replaces it.
func (d *direct) retain(accountID string, kept *login) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.put(accountID, kept)
}

// forget drops an account's login, so no password lingers once its session ended.
func (d *direct) forget(accountID string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if kept := d.accounts[accountID]; kept != nil {
		d.logins = slices.DeleteFunc(d.logins, func(other *login) bool { return other == kept })
		maps.DeleteFunc(d.accounts, func(_ string, other *login) bool { return other == kept })
	}
	delete(d.served, accountID)
	d.changed()
}

// forgetAll drops every login.
func (d *direct) forgetAll() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.logins = nil
	clear(d.accounts)
	d.changed()
}

// connectAccepted: the server accepted a connect. For a known account the credential that worked replaces the kept
// one and a hold ends; any other account changes nothing, so an unrelated success never re-sends a refused login.
func (d *direct) connectAccepted(accountID string, password, sessionToken Secret) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	kept := d.accounts[accountID]
	if kept == nil {
		return
	}
	if password.IsZero() && sessionToken.IsZero() {
		// The remembered password worked: the kept login stands.
		d.changed()
		return
	}
	if !password.IsZero() {
		sessionToken = Secret{}
	}
	accepted := *kept
	accepted.Password, accepted.SessionToken = password, sessionToken
	d.put(accountID, &accepted)
}

// ready discovers once, later renews a grant about to expire; it waits for that no longer than until. It tells
// whether this account can be served directly now; "" asks for a stream, which any account will do for.
func (d *direct) ready(ctx context.Context, accountID string, until time.Time) bool {
	serves := func() bool {
		if accountID != "" {
			return d.routeFor(accountID) != nil
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		return len(d.served) > 0
	}
	d.mu.Lock()
	known, first := len(d.logins) > 0, d.current == nil
	d.mu.Unlock()
	if !known {
		return false
	}
	if first && (d.discover(ctx, until) != routeFound || !serves()) {
		return false
	}
	if d.renew(ctx, until) != routeFound {
		// A call goes to the base URL; a stream opens on the current grant while it is valid.
		current := d.route()
		return accountID == "" && current != nil && !current.expired() && serves()
	}
	return serves()
}

// renew renews the grant when it is about to expire.
func (d *direct) renew(ctx context.Context, until time.Time) routing {
	d.mu.Lock()
	due := d.current != nil && d.current.due()
	d.mu.Unlock()
	if !due {
		return routeFound
	}
	return d.discover(ctx, until)
}

// discover asks for a route, or joins the discover that is on its way, and waits for it until the given time.
func (d *direct) discover(ctx context.Context, until time.Time) routing {
	d.mu.Lock()
	found := d.running
	if found == nil {
		found = d.start()
	}
	found.waiting++
	d.mu.Unlock()

	timer := time.NewTimer(time.Until(until))
	defer timer.Stop()
	select {
	case <-found.done:
		return found.result
	case <-timer.C:
	case <-ctx.Done():
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	found.waiting--
	if ctx.Err() == nil {
		found.wanted = true
	} else if found.waiting == 0 && !found.wanted {
		found.stop()
		d.finish(found)
	}
	return routeLate
}

// start runs a discover on a goroutine of its own: no single caller can end it for the others. d.mu is held.
func (d *direct) start() *discovery {
	ctx, release := d.core.scope(context.Background())
	ctx, stop := context.WithCancel(ctx)
	started := &discovery{done: make(chan struct{}), stop: stop}
	d.running = started
	go func() {
		defer release()
		defer stop()
		started.result = d.ask(ctx)
		// Over before anyone hears of it, so that whoever asks next starts a new one.
		d.mu.Lock()
		d.finish(started)
		d.mu.Unlock()
		close(started.done)
	}()
	return started
}

// finish lets the next one start. d.mu is held.
func (d *direct) finish(over *discovery) {
	if d.running == over {
		d.running = nil
	}
}

type discoverBody struct {
	Accounts []login `json:"accounts"`
}

type discovered struct {
	Edge      string `json:"edge"`
	Grant     Secret `json:"grant"`
	ExpiresAt string `json:"expiresAt"`
	Accounts  []struct {
		AccountRef string `json:"accountRef"`
	} `json:"accounts"`
}

func (d *direct) ask(ctx context.Context) routing {
	d.mu.Lock()
	generation := d.generation
	var body discoverBody
	if !d.held {
		for _, kept := range d.logins {
			// A password or a token, never both.
			one := *kept
			if !one.Password.IsZero() {
				one.SessionToken = Secret{}
			}
			body.Accounts = append(body.Accounts, one)
		}
	}
	d.mu.Unlock()
	if len(body.Accounts) == 0 {
		return routeFailed
	}
	req := post("/v1/discover").json(body)
	if req.err != nil {
		return routeFailed
	}
	c := d.core
	a, f := c.transport.exchange(ctx, c.baseURL, req, c.header, after(c.timeout), lostOnBase)
	if f != nil {
		return routeFailed
	}
	if !a.ok() {
		d.mu.Lock()
		defer d.mu.Unlock()
		// Logins that changed meanwhile were not the refused ones.
		if d.generation == generation && refusedCredential(a.status, a.err()) {
			d.held = true
		}
		return routeFailed
	}
	found, err := result[discovered](a)
	if err != nil {
		found = new(discovered)
	}
	expires, err := time.Parse(time.RFC3339, found.ExpiresAt)
	if err != nil {
		expires = time.Now().Add(defaultLife)
	}
	served := make(map[string]bool, len(found.Accounts))
	for _, account := range found.Accounts {
		served[account.AccountRef] = true
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.served = served
	d.current = &route{
		restBase: withScheme(found.Edge, "http"),
		wsBase:   withScheme(found.Edge, "ws"),
		grant:    found.Grant,
		expires:  expires,
	}
	return routeFound
}

// routeFor returns the current route when it serves this account.
func (d *direct) routeFor(accountID string) *route {
	d.mu.Lock()
	served := d.served[accountID]
	d.mu.Unlock()
	if !served {
		return nil
	}
	return d.route()
}

// route returns the current route, whatever it serves.
func (d *direct) route() *route {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.current == nil || !strings.HasPrefix(d.current.restBase, "http") {
		return nil
	}
	return d.current
}

// withScheme rewrites a ws(s) or http(s) address to the wanted family, without trailing slashes. A path in the
// address stays.
func withScheme(address, family string) string {
	address = strings.TrimRight(address, "/")
	for _, scheme := range [...]struct{ prefix, secure string }{
		{"wss://", "s"}, {"https://", "s"}, {"ws://", ""}, {"http://", ""},
	} {
		if rest, ok := strings.CutPrefix(address, scheme.prefix); ok {
			return family + scheme.secure + "://" + rest
		}
	}
	return address
}

// refusedCredential: a login the broker accepted whose account was not ready is not a refused one.
func refusedCredential(status int, refused *APIError) bool {
	if status != http.StatusUnauthorized && status != http.StatusForbidden || refused.Reason == "ACCOUNT_NOT_READY" {
		return false
	}
	switch refused.Code {
	case "BROKER_AUTH_FAILED", "BROKER_ACCOUNT_INVALID", "SESSION_TOKEN_INVALID", "SESSION_TOKEN_REQUIRES_PRO",
		"SESSION_TOKEN_REQUIRED":
		return true
	}
	return false
}
