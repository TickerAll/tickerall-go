package tickerall

import (
	"net/http"
	"time"
)

// Option configures a [Client] in [New].
type Option interface{ applyClient(*config) }

// CallOption is an option every call takes: [WithTimeout].
type CallOption interface {
	IdempotentOption
	applyCall(*callConfig)
}

// IdempotentOption is an option of a state-changing call, one that carries an Idempotency-Key: every
// [CallOption], and also [WithIdempotencyKey], [WithQueueIfReconnecting] and [WithQueueMax].
type IdempotentOption interface{ applyIdempotent(*callConfig) }

type config struct {
	baseURL   string
	streamURL string
	timeout   time.Duration
	userAgent string
	headers   map[string]string
	onRearm   func(accountID string)
	mesh      bool
	client    *http.Client
}

type callConfig struct {
	timeout  *time.Duration
	key      *string
	queue    bool
	queueMax *time.Duration
}

type clientOption func(*config)

func (o clientOption) applyClient(c *config) { o(c) }

type idempotentOption func(*callConfig)

func (o idempotentOption) applyIdempotent(c *callConfig) { o(c) }

// WithBaseURL sets the API's base URL, without a query or a fragment. Default "https://api.tickerall.com".
func WithBaseURL(baseURL string) Option {
	return clientOption(func(c *config) { c.baseURL = baseURL })
}

// WithStreamURL sets the WebSocket stream URL. Default: derived from the base URL.
func WithStreamURL(streamURL string) Option {
	return clientOption(func(c *config) { c.streamURL = streamURL })
}

// WithUserAgent sets your application's name, which is put in front of the SDK's own User-Agent.
func WithUserAgent(userAgent string) Option {
	return clientOption(func(c *config) { c.userAgent = userAgent })
}

// WithHeaders adds HTTP headers to every REST request AND the WebSocket handshake. Only the base URL and the stream
// URL get them: not a direct endpoint (see [WithMesh]), nor another server that a redirect leads to.
//
// For advanced / server-to-server integrations that authenticate with custom headers instead of (or in addition
// to) an API key. When the API key is empty, these headers are the sole authentication: at least one of the two
// must be provided. Accept-Encoding cannot be set: answers are compressed and unpacked without it.
func WithHeaders(headers map[string]string) Option {
	return clientOption(func(c *config) {
		if c.headers == nil {
			c.headers = make(map[string]string, len(headers))
		}
		for name, value := range headers {
			c.headers[name] = value
		}
	})
}

// WithOnRearm sets a function that is called with the account id when the client transparently re-arms a kept
// session (re-supplies broker credentials because the account went cold, e.g. after a TickerAll restart).
//
// Observability only: the re-arm and the retry happen automatically, and a panic in it is recovered and dropped,
// because a broken log line must not break the trade that waits for it. It must not block: it runs inside the
// call that found the account cold. It can be called by several goroutines at once. Do not make a call with
// [WithQueueIfReconnecting] in it: when the call that found the account cold is a queued one, the new one waits
// behind it, and it waits for this function.
func WithOnRearm(callback func(accountID string)) Option {
	return clientOption(func(c *config) { c.onRearm = callback })
}

// WithMesh switches direct routing. It is ON by default: pass false to route every REST call and the stream
// through the base URL (authenticated with your API key).
//
// On: after you connect an account with [SessionsService.Start] the client discovers the endpoint that serves
// that account and routes its per-account data + trade calls AND its tick stream straight there, authenticated by
// a short-lived token, so the hot path no longer goes through the base URL (lower latency). The discovery and its
// renewals are the only calls that use the base URL; everything account-scoped then routes directly.
//
// Fully transparent and safe: Start still returns the same [SessionStartResult] (including the broker-verified
// IsDemo), and if the backend does not support direct routing, discovery fails, an account isn't eligible, or the
// endpoint stops answering, the client silently falls back to the base URL. A trade whose answer was lost there is not
// sent again. The login of a connected account is held in RAM only (never persisted) so that the token can be renewed,
// until [SessionsService.End], [AccountsService.Remove], [AccountsService.Disconnect] or [Client.Close].
func WithMesh(enabled bool) Option {
	return clientOption(func(c *config) { c.mesh = enabled })
}

// WithHTTPClient brings your own HTTP client (a proxy, extra root certificates, …). It is used for REST calls and
// for opening the stream, and it is never changed: the SDK works on a copy.
//
// The API may answer a read with a redirect. The SDK follows it itself, for a GET only, and sends neither your API key
// nor your headers to another server, so the CheckRedirect of your client is not used.
//
// A trade is still sent only once per attempt when its Transport is a [http.Transport], on HTTP/1.1 and HTTP/2
// alike. The SDK cannot promise that for a Transport of yours that repeats requests in a way net/http/httptrace
// does not report: do not put retries there, nor anything that follows redirects.
func WithHTTPClient(client *http.Client) Option {
	return clientOption(func(c *config) { c.client = client })
}

// TimeoutOption is what [WithTimeout] returns: an option of a client and of any call.
type TimeoutOption struct{ timeout time.Duration }

// WithTimeout sets how long one attempt of a call may take, the routing lookup, the whole body and the re-arm of a
// kept session included. Given to [New] it is the default of every call; without it that is 30 s.
//
// The context of a call works beside it: whichever ends first ends the call. A timeout set here fails with an
// [APIError] of code REQUEST_TIMEOUT, a context with an error that wraps its own.
func WithTimeout(timeout time.Duration) TimeoutOption { return TimeoutOption{timeout} }

func (o TimeoutOption) applyClient(c *config)         { c.timeout = o.timeout }
func (o TimeoutOption) applyCall(c *callConfig)       { c.timeout = &o.timeout }
func (o TimeoutOption) applyIdempotent(c *callConfig) { c.timeout = &o.timeout }

// WithIdempotencyKey sets the Idempotency-Key to send, not empty. Default: a random UUID v4 for every call. Every
// replay by the SDK carries the same key; a call you make again yourself gets a new one unless you set the same
// key on both.
//
// The key does not make it safe to send a trade again after a timeout, a lost connection or a bare 5xx: it can execute a
// second time. Look for the trade first: see [ErrServiceUnavailable].
func WithIdempotencyKey(key string) IdempotentOption {
	return idempotentOption(func(c *callConfig) { c.key = &key })
}

// WithQueueIfReconnecting opts the call into queue-and-replay. By default a call that hits a transient connectivity
// failure (TickerAll momentarily unreachable) fails fast with an error of class [ErrServiceUnavailable] so you can
// re-decide with fresh prices.
//
// With it, the call is instead held in an in-order queue and replayed, with the same Idempotency-Key, until it
// succeeds or [WithQueueMax] elapses. Use this for orders that aren't price-sensitive (e.g. pending orders,
// stop-loss / take-profit edits); avoid it for market orders, where a delayed fill at a moved price is usually
// worse than a fast failure.
//
// It does not survive every lost answer. A TRADE_UNCONFIRMED (sent to the broker, outcome unknown) is never
// replayed. Nor is a call sent over direct routing whose answer was lost: to a timeout, to a dropped connection, or in
// a proxy that then answers a 5xx of its own. It fails with that REQUEST_TIMEOUT, NETWORK_ERROR or 5xx, because it may
// have executed. Look for the trade, and do not send it again: see [ErrServiceUnavailable].
//
// Sent to the base URL, such a call is replayed, except after a proxy's 5xx other than 502 and 503: the API knows the
// key of an attempt that succeeded, but not of one that was cut off while the trade was still running or that never got
// the broker's answer, so in rare cases a replay executes the trade again. From then on its replays go to the base URL
// only.
//
// Once any attempt lost its answer, a call that gives up fails with that error too, whatever a later attempt was
// told: "not sent" would only be true of the later one.
//
// A client has ONE queue, and queued calls run one at a time in the order they were made. A call blocks until it is
// done, so calls made by several goroutines take the order in which the scheduler gets to them. Ending a call's
// context takes it out of the queue; the calls behind it move up.
func WithQueueIfReconnecting() IdempotentOption {
	return idempotentOption(func(c *callConfig) { c.queue = true })
}

// WithQueueMax sets the most a [WithQueueIfReconnecting] call waits, for its turn and across replays, before giving up
// and failing with the transient error. Default 60 s. It changes nothing unless the call is queued. When it ends before
// the next replay is due, also one that a Retry-After put off, the last replay goes out at its end.
func WithQueueMax(limit time.Duration) IdempotentOption {
	return idempotentOption(func(c *callConfig) { c.queueMax = &limit })
}
