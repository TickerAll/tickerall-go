package tickerall

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// Version is the version of this SDK, as its User-Agent says it.
const Version = "0.19.1"

const (
	defaultBaseURL = "https://api.tickerall.com"
	defaultTimeout = 30 * time.Second
	seatHeader     = "X-Tickerall-User"
)

// Client is the TickerAll client. Make one with [New] and share it: it is safe for concurrent use, and it holds
// one connection set, one replay queue and one set of kept sessions.
//
// Every call takes a context first. Ending it ends the call, with an error for which errors.Is(err, ctx.Err()) is
// true; a request that had left by then may still run.
type Client struct {
	// Connect, reconnect and end broker sessions.
	Sessions *SessionsService
	// Read and manage the accounts of your roster.
	Accounts *AccountsService
	// Place, list, modify and cancel orders.
	Orders *OrdersService
	// One-cancels-other pairs.
	OCO *OCOService
	// Close and modify positions; schedule their expiration.
	Positions *PositionsService
	// Historical candles.
	Candles *CandlesService
	// Closed trades, orders, deals and balance operations.
	History *HistoryService
	// One call over many accounts.
	Bulk *BulkService
	// Copy trading.
	Copy *CopyService
	// Trade events delivered to your own server.
	OutboundWebhooks *OutboundWebhooksService
	// White-label seats.
	Seats *SeatsService
	// The live WebSocket stream.
	Stream *StreamService

	core *core
}

// New returns a client.
//
// apiKey is your TickerAll API key (cf_api_…), sent as "Authorization: Bearer <key>" on every REST request and the
// WebSocket handshake. It may be empty only when [WithHeaders] supplies the authentication.
//
// It fails with an [ArgumentError] when there is neither a key nor a header, or when a URL, a header or the timeout
// is not usable. Nothing is sent.
func New(apiKey string, opts ...Option) (*Client, error) {
	c := config{baseURL: defaultBaseURL, timeout: defaultTimeout, mesh: true}
	for _, option := range opts {
		if !isNil(option) {
			option.applyClient(&c)
		}
	}
	return newClient(apiKey, c, newTransport(c.client), nil)
}

func newClient(apiKey string, settings config, connections *transport, parent *lifetime) (*Client, error) {
	if apiKey == "" && len(settings.headers) == 0 {
		return nil, argumentErrorf("the API key is empty (or provide WithHeaders for a custom-auth integration)")
	}
	if err := checkDuration("a timeout", settings.timeout); err != nil {
		return nil, err
	}
	c := &core{&shared{
		config: settings, apiKey: apiKey, transport: connections, timeout: settings.timeout, life: newLifetime(parent),
		clocks: streamClocks,
		kept:   keptSessions{logins: make(map[string]*login), held: make(map[string]bool)},
	}}
	c.baseURL = strings.TrimRight(settings.baseURL, "/")
	if err := checkURL("base", c.baseURL, "http", "https"); err != nil {
		return nil, err
	}
	if strings.ContainsAny(c.baseURL, "?#") {
		return nil, argumentErrorf("the base URL must not carry a query or a fragment")
	}
	c.streamURL = settings.streamURL
	if c.streamURL == "" {
		scheme, rest, _ := strings.Cut(c.baseURL, "://")
		c.streamURL = "ws" + strings.TrimPrefix(strings.ToLower(scheme), "http") + "://" + rest + "/v1/stream"
	}
	if err := checkURL("stream", c.streamURL, "ws", "wss", "http", "https"); err != nil {
		return nil, err
	}

	agent := "tickerall-go/" + Version
	if settings.userAgent != "" {
		agent = settings.userAgent + " " + agent
	}
	if !validHeaderValue(agent) {
		return nil, argumentErrorf("the user agent is not a valid header value")
	}
	c.bare = http.Header{"User-Agent": {agent}}
	c.header = c.bare.Clone()
	for _, name := range slices.Sorted(maps.Keys(settings.headers)) {
		if !validHeaderName(name) {
			return nil, argumentErrorf("%q is not a header name", name)
		}
		if strings.EqualFold(name, "Accept-Encoding") {
			// net/http leaves the answer compressed when it is asked for by hand: an order would seem to fail.
			return nil, argumentErrorf("the header Accept-Encoding cannot be set: compression is handled already")
		}
		if !validHeaderValue(settings.headers[name]) {
			return nil, argumentErrorf("the value of header %q is not valid", name)
		}
		setHeader(c.header, name, settings.headers[name])
	}
	if apiKey != "" {
		if !validHeaderValue(apiKey) {
			return nil, argumentErrorf("the API key is not a valid header value")
		}
		c.header.Set("Authorization", "Bearer "+apiKey)
	}
	if settings.mesh {
		c.direct = newDirect(c)
	}
	return &Client{
		Sessions: &SessionsService{c}, Accounts: &AccountsService{c}, Orders: &OrdersService{c}, OCO: &OCOService{c},
		Positions: &PositionsService{c}, Candles: &CandlesService{c}, History: &HistoryService{c},
		Bulk: &BulkService{c}, Copy: &CopyService{c}, OutboundWebhooks: &OutboundWebhooksService{c},
		Seats: &SeatsService{c}, Stream: &StreamService{c},
		core: c,
	}, nil
}

// checkURL never repeats the address: it may hold a password.
func checkURL(name, address string, schemes ...string) error {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() == "" || !slices.Contains(schemes, parsed.Scheme) {
		return argumentErrorf("the %s URL must be an absolute URL starting with %s://", name, strings.Join(schemes, ":// or "))
	}
	if parsed.User != nil {
		return argumentErrorf("the %s URL must not carry a user name or password", name)
	}
	return nil
}

// Close ends the client. Calls that are still running return [ErrClosed], as every later one does; its streams and
// those of its seats are closed; the broker logins it holds are forgotten, and those its seats hold; its idle
// connections are dropped (those of your own [WithHTTPClient] are left alone).
//
// It waits for the streams, a few seconds at most, and always returns nil. Closing again does nothing.
//
// A client you keep for the life of the program needs no Close.
func (c *Client) Close() error {
	life := c.core.life
	life.mu.Lock()
	life.end()
	streams, seats := slices.Collect(maps.Keys(life.streams)), slices.Collect(maps.Keys(life.seats))
	life.mu.Unlock()
	var all sync.WaitGroup
	for _, stream := range streams {
		all.Go(stream.Close)
	}
	all.Wait()
	c.core.forgetAll()
	for _, seat := range seats {
		if held := seat.Value(); held != nil {
			(&core{held}).forgetAll()
		}
	}
	if own := c.core.transport.own; own != nil && life.parent == nil {
		own.CloseIdleConnections()
	}
	return nil
}

// AsSeat acts AS one of your seats (white-label, Enterprise opt-in).
//
// It returns a new client that is identical to this one but sends "X-Tickerall-User: <externalID>" on every REST
// call and the WebSocket handshake, so your owner (environment/management) key provisions and operates that seat's
// connections under its own namespace. The seat sees ONLY its own accounts/data.
//
// Use the returned client's Sessions / Accounts / Orders / Positions / Stream exactly as usual. Seat MANAGEMENT
// (Seats) stays on the plain owner client: a seat context cannot manage seats. The seat must exist (or be
// auto-created on first connect, if you enabled that); seats must be enabled on your key first.
//
// The seat client starts with no kept sessions and an empty queue of its own. It shares the connections of this
// one, and closing this one closes it too. It fails only when the id is not usable: empty, blank, a dot segment or
// not printable ASCII, which a header cannot carry safely.
func (c *Client) AsSeat(externalID string) (*Client, error) {
	// A blank id names no seat.
	unprintable := func(r rune) bool { return r < ' ' || r > '~' }
	if !usableID(strings.TrimSpace(externalID)) || strings.ContainsFunc(externalID, unprintable) {
		return nil, argumentErrorf("%q is not a seat id", externalID)
	}
	settings := c.core.config
	settings.headers = maps.Clone(settings.headers)
	maps.DeleteFunc(settings.headers, func(name, _ string) bool { return strings.EqualFold(name, seatHeader) })
	WithHeaders(map[string]string{seatHeader: externalID}).applyClient(&settings)
	return newClient(c.core.apiKey, settings, c.core.transport, c.core.life)
}

// GetRateLimits returns your current rate-limit snapshot: the per-class request limit for your plan's tier, how many
// requests are remaining in the current window, and the seconds until each class's window resets.
//
// The API meters requests in four classes, each in its own window: connect (opening/reconnecting sessions), order
// (placing/modifying/cancelling orders), candle (candle fetches) and read (every other account, position and history
// read). Every API response also carries RateLimit-Limit, RateLimit-Remaining and RateLimit-Reset headers for the
// class that request fell into; a 429 adds a Retry-After header.
func (c *Client) GetRateLimits(ctx context.Context, opts ...CallOption) (*RateLimitSnapshot, error) {
	return call[RateLimitSnapshot](ctx, c.core, get("/v1/rate-limits"), opts)
}

// SearchBrokers searches the public MT5 broker directory for a broker's server names, before connecting.
//
// query is the START of the broker's company name, 3–64 characters, case-insensitive ("funded" finds FundedNext's
// servers); server names are not searched. Pass a returned server name to [SessionsService.Start]. Discovery
// "failed" means the directory could not be asked just now (not "nothing found"); retry in a few minutes. Answers are
// cached for up to 6 hours (an empty answer for 1 hour); 10 searches a minute and 200 a day per customer (429 beyond
// that).
func (c *Client) SearchBrokers(ctx context.Context, query string, opts ...CallOption) (*BrokerSearchResult, error) {
	return call[BrokerSearchResult](ctx, c.core, get("/v1/brokers/search").add("q", query), opts)
}

// GetMachine returns your dedicated machine's measured health: online, uptime, version, accounts on it against its
// capacity, data rates, trade latency, per broker the last login, and per account the connected-since and reconnects
// (per-broker login counts, failures and connect latency are nil until measured).
//
// Every value is measured; one that is not is nil, and 0 is a real 0. Without a dedicated machine this fails with
// [ErrNotFound] (404 MACHINE_NOT_FOUND).
func (c *Client) GetMachine(ctx context.Context, opts ...CallOption) (*MachineHealth, error) {
	return call[MachineHealth](ctx, c.core, get("/v1/machine"), opts)
}

// MachineUptimeParams says which report [Client.GetMachineUptime] returns.
type MachineUptimeParams struct {
	// The UTC month, such as "2026-12". Left out: this month, up to now.
	Month *string
}

// GetMachineUptime returns your dedicated machine's monthly uptime report: for a UTC month the time it answered the
// health check, the time it did not and the time nobody measured, each stretch listed.
//
// A malformed or future month fails with [ErrValidation]; without a dedicated machine, [ErrNotFound].
func (c *Client) GetMachineUptime(ctx context.Context, params MachineUptimeParams, opts ...CallOption) (*MachineUptimeReport, error) {
	req := get("/v1/machine/uptime")
	if params.Month != nil {
		req.add("month", *params.Month)
	}
	return call[MachineUptimeReport](ctx, c.core, req, opts)
}
