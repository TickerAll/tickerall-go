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
	// But not sooner than this after it came: with a clock that is ahead, every grant looks expired.
	refreshPause = time.Minute
	// After an endpoint was lost: the first pause between two lookups, which doubles, and the longest.
	lookupPause, longestPause = 5 * time.Second, time.Minute
	// The life of a grant whose expiry cannot be read.
	defaultLife = time.Hour
)

// route is where to send a direct request, and its only authentication.
type route struct {
	restBase, wsBase string
	grant            Secret
	expires          time.Time
	// When to renew it.
	renewal time.Time
	// The accounts it serves, and whether it ever did. Guarded by direct.mu.
	served map[string]bool
	worked bool
}

func (r *route) due() bool     { return !time.Now().Before(r.renewal) }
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
	// The logins that came or changed since the last lookup that found a route.
	fresh   map[*login]bool
	current *route
	running *discovery
	// When the last lookup started, and how long the next one waits after an endpoint was lost.
	asked time.Time
	pause time.Duration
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
	return &direct{core: c, accounts: make(map[string]*login), fresh: make(map[*login]bool)}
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
	maps.DeleteFunc(d.fresh, func(other *login, _ bool) bool { return replaced(other) })
	d.fresh[kept] = true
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

// accepted: the server took a login, so it is up, and the next lookup does not wait. d.mu is held.
func (d *direct) accepted() { d.asked = time.Time{} }

// retain keeps the login of a connected account; connecting it again replaces it.
func (d *direct) retain(accountID string, kept *login) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.accepted()
	d.put(accountID, kept)
}

func (d *direct) holds(accountID string) bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.accounts[accountID] != nil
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
		delete(d.fresh, kept)
	}
	if d.current != nil {
		delete(d.current.served, accountID)
	}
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
	clear(d.fresh)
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
	d.accepted()
	if kept := d.accounts[accountID]; kept != nil {
		d.put(accountID, kept.with(password, sessionToken))
	}
}

// forCall returns the route that serves this account, or nil when the base URL has to. It waits for a lookup no longer
// than until.
func (d *direct) forCall(ctx context.Context, accountID string, until time.Time) *route {
	if d == nil || d.find(ctx, until, accountID) != routeFound {
		return nil
	}
	return d.serving(accountID)
}

// forStream returns the route that serves all these accounts, or nil when the base URL has to. Of no account at all, a
// login that is newer than the route stands for the ones that will follow.
func (d *direct) forStream(ctx context.Context, until time.Time, accountIDs ...string) *route {
	if d == nil {
		return nil
	}
	asked := accountIDs
	if len(asked) == 0 {
		d.mu.Lock()
		asked = slices.Collect(maps.Keys(d.accounts))
		d.mu.Unlock()
	}
	found := d.find(ctx, until, asked...)
	route := d.serving(accountIDs...)
	if found != routeFound && route != nil && route.expired() {
		// Without a new grant the current one does, while it is valid.
		return nil
	}
	return route
}

// find looks up a route where there is none, or where one of these accounts has a login that is newer than it, and renews
// a grant about to expire.
func (d *direct) find(ctx context.Context, until time.Time, accountIDs ...string) routing {
	// Twice: the lookup on its way may have been asked before the login came.
	for range 2 {
		d.mu.Lock()
		known, waits, needed := len(d.logins) > 0, false, true
		if d.current == nil {
			waits = time.Since(d.asked) < d.pause
		} else {
			needed = d.current.due() || slices.ContainsFunc(accountIDs, d.newer)
		}
		d.mu.Unlock()
		if !known || waits {
			return routeFailed
		}
		if !needed {
			break
		}
		if found := d.discover(ctx, until); found != routeFound {
			return found
		}
	}
	return routeFound
}

// newer tells whether the route could not name this account, whose login came later. d.mu is held.
func (d *direct) newer(accountID string) bool {
	return !d.current.served[accountID] && d.fresh[d.accounts[accountID]]
}

// serving returns the current route when it serves all these accounts. Of none, it has to serve any.
func (d *direct) serving(accountIDs ...string) *route {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.current == nil || !strings.HasPrefix(d.current.restBase, "http") || len(d.current.served) == 0 ||
		slices.ContainsFunc(accountIDs, func(id string) bool { return !d.current.served[id] }) {
		return nil
	}
	return d.current
}

// serves tells whether a route, the current one or an older, serves all these accounts.
func (d *direct) serves(r *route, accountIDs ...string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return !slices.ContainsFunc(accountIDs, func(id string) bool { return !r.served[id] })
}

// works: the endpoint of this route answered.
func (d *direct) works(r *route) {
	d.mu.Lock()
	defer d.mu.Unlock()
	r.worked = true
}

// without takes an account that its endpoint does not hold out of a route.
func (d *direct) without(r *route, accountID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	r.worked = true
	delete(r.served, accountID)
}

// leave forgets a route whose endpoint is gone, unless there is another one by now. The base URL serves its accounts,
// until a lookup finds where they are.
func (d *direct) leave(r *route) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.current != r {
		return
	}
	d.current = nil
	if r.worked || d.pause == 0 {
		d.pause = lookupPause
	} else {
		d.pause = min(2*d.pause, longestPause)
	}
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
	d.running, d.asked = started, time.Now()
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
	logins := slices.Clone(d.logins)
	var body discoverBody
	if !d.held {
		for _, kept := range logins {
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
	renewal := expires.Add(-refreshLead)
	if soonest := time.Now().Add(refreshPause); !renewal.After(time.Now()) {
		renewal = soonest
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, login := range logins {
		delete(d.fresh, login)
	}
	d.current = &route{
		restBase: withScheme(found.Edge, "http"),
		wsBase:   withScheme(found.Edge, "ws"),
		grant:    found.Grant,
		expires:  expires,
		renewal:  renewal,
		served:   served,
	}
	return routeFound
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
