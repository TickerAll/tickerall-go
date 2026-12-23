package tickerall

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"
	"weak"
)

// core is what a client, its namespaces and its streams share.
//
// The second pointer keeps it out of logs: asked for %s, fmt follows one pointer that it would print as an address
// for %v, also in an unexported field, where it calls no method.
type core struct{ *shared }

type shared struct {
	config    config
	apiKey    string
	transport *transport
	baseURL   string
	streamURL string
	timeout   time.Duration
	// Authentication, custom headers and User-Agent, for the base URL and its stream.
	header http.Header
	// User-Agent only: a direct endpoint takes nothing but the grant.
	bare   http.Header
	line   line
	direct *direct // nil when switched off
	life   *lifetime
	clocks clocks

	mu   sync.Mutex
	kept keptSessions
}

// lifetime ends with Client.Close, and with that of the client a seat came from. A client that is only dropped
// leaves nothing behind.
type lifetime struct {
	ctx     context.Context
	end     context.CancelFunc
	parent  *lifetime
	mu      sync.Mutex
	streams map[*Stream]struct{}
	// The clients of seats, and of their seats, that hold a login.
	seats map[weak.Pointer[shared]]struct{}
}

func newLifetime(parent *lifetime) *lifetime {
	l := &lifetime{
		parent: parent, streams: make(map[*Stream]struct{}), seats: make(map[weak.Pointer[shared]]struct{}),
	}
	l.ctx, l.end = context.WithCancel(context.Background())
	return l
}

// mayHold tells whether the client may hold a login: not once it is closed, or a client it came from. These drop
// it when they are closed, and know this client by a weak pointer only: one that is just dropped must not stay in
// memory with its passwords.
func (c *core) mayHold() bool {
	if c.life.ctx.Err() != nil {
		return false
	}
	self := weak.Make(c.shared)
	for l := c.life.parent; l != nil; l = l.parent {
		if !l.know(self, c.shared) {
			return false
		}
	}
	return true
}

func (l *lifetime) know(seat weak.Pointer[shared], held *shared) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ctx.Err() != nil {
		return false
	}
	if _, known := l.seats[seat]; !known {
		l.seats[seat] = struct{}{}
		runtime.AddCleanup(held, l.forgetSeat, seat)
	}
	return true
}

func (l *lifetime) forgetSeat(seat weak.Pointer[shared]) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.seats, seat)
}

// scope returns a context that also ends when the client is closed. The caller releases it.
func (c *core) scope(ctx context.Context) (scoped context.Context, release func()) {
	scoped, cancel := context.WithCancelCause(ctx)
	var stops []func() bool
	for l := c.life; l != nil; l = l.parent {
		if l.ctx.Err() != nil {
			// At once: AfterFunc runs on a goroutine of its own.
			cancel(ErrClosed)
		}
		stops = append(stops, context.AfterFunc(l.ctx, func() { cancel(ErrClosed) }))
	}
	return scoped, func() {
		for _, stop := range stops {
			stop()
		}
		cancel(nil)
	}
}

// isClosed tells at once whether the client is closed. A context of scope hears of it a moment later.
func (c *core) isClosed() bool {
	for l := c.life; l != nil; l = l.parent {
		if l.ctx.Err() != nil {
			return true
		}
	}
	return false
}

// call runs a request and reads its result.
func call[T any](ctx context.Context, c *core, req *request, opts []CallOption) (*T, error) {
	a, err := c.plain(ctx, req, opts)
	if err != nil {
		return nil, err
	}
	return result[T](a)
}

// idempotent runs a state-changing request and reads its result.
func idempotent[T any](ctx context.Context, c *core, req *request, opts []IdempotentOption) (*T, error) {
	a, err := c.keyed(ctx, req, opts)
	if err != nil {
		return nil, err
	}
	return result[T](a)
}

// plain runs a request without an idempotency key.
func (c *core) plain(ctx context.Context, req *request, opts []CallOption) (*answer, error) {
	timeout, err := c.callTimeout(opts)
	if err != nil {
		return nil, err
	}
	if req.err != nil {
		return nil, req.err
	}
	ctx, release := c.scope(ctx)
	defer release()
	a, f := c.request(ctx, req, timeout)
	if f != nil {
		return nil, f.err
	}
	return a, nil
}

// keyed runs a request under one idempotency key, queued when asked to.
//
// The key is fixed once: the server answers a retry of an attempt that already succeeded from its stored
// response. Only a success is stored, which is why an unknown outcome is never replayed, nor a write whose
// answer from a direct endpoint was lost.
func (c *core) keyed(ctx context.Context, req *request, opts []IdempotentOption) (*answer, error) {
	var options callConfig
	for _, option := range opts {
		if !isNil(option) {
			option.applyIdempotent(&options)
		}
	}
	timeout, err := c.timeoutOr(options.timeout)
	if err != nil {
		return nil, err
	}
	limit := defaultQueueMax
	if options.queueMax != nil {
		limit = *options.queueMax
		if err := checkDuration("a queue time", limit); err != nil {
			return nil, err
		}
	}
	if req.setKey(options.key).err != nil {
		return nil, req.err
	}
	ctx, release := c.scope(ctx)
	defer release()
	if options.queue {
		return c.queued(ctx, req, timeout, limit)
	}
	a, f := c.request(ctx, req, timeout)
	if f != nil {
		return nil, f.err
	}
	return a, nil
}

func (c *core) callTimeout(opts []CallOption) (time.Duration, error) {
	var options callConfig
	for _, option := range opts {
		if !isNil(option) {
			option.applyCall(&options)
		}
	}
	return c.timeoutOr(options.timeout)
}

func (c *core) timeoutOr(timeout *time.Duration) (time.Duration, error) {
	if timeout == nil {
		return c.timeout, nil
	}
	return *timeout, checkDuration("a timeout", *timeout)
}

// checkDuration refuses what cannot be meant, such as WithTimeout(30), which is 30 nanoseconds.
func checkDuration(name string, value time.Duration) error {
	if value < time.Millisecond {
		return argumentErrorf("%s of %v is too short: write it as 5*time.Second", name, value)
	}
	return nil
}

// request runs a request; when a kept session went cold, it re-arms it and runs the request once more. The
// timeout covers all of that.
func (c *core) request(ctx context.Context, req *request, timeout time.Duration) (*answer, *failure) {
	until := after(timeout)
	// Asked now: it may be replaced while the request is on its way.
	kept := c.keptLogin(req.account)
	a, f := c.attempt(ctx, req, until)
	if f == nil {
		return a, nil
	}
	failed, ok := f.err.(*APIError)
	if !ok || req.account == "" || failed.Code != codeNotHot || c.keptLogin(req.account) == nil {
		return nil, f
	}
	// The broker refused the remembered password: a re-arm cannot fix that.
	if failed.CredentialRejected() {
		c.hold(req.account, kept)
		return nil, f
	}
	err := c.rearm(ctx, req.account, until)
	if ctx.Err() != nil {
		return nil, &failure{err: stopped(ctx, false)}
	}
	// Out of time, or nobody knows how the login went. The request was refused, as the first answer says: an unknown
	// outcome, or a login that was accepted, would read as the request's own.
	var login *APIError
	if until.passed() || errors.As(err, &login) &&
		(login.Code == CodeRequestTimeout || login.OutcomeUnknown() || login.Status/100 == 2) {
		return nil, f
	}
	if err != nil {
		return nil, &failure{err: err}
	}
	return c.attempt(ctx, req, until)
}

// attempt is the routing lookup and every exchange it takes. An error answer is a failure too.
func (c *core) attempt(ctx context.Context, req *request, until deadline) (*answer, *failure) {
	a, f := c.attemptDirect(ctx, req, until)
	if a == nil && f == nil {
		a, f = c.transport.exchange(ctx, c.baseURL, req, c.header, until, lostOnBase)
	}
	if f != nil {
		return nil, f
	}
	if !a.ok() {
		return nil, &failure{err: a.err(), lost: a.lost}
	}
	return a, nil
}

// attemptDirect serves a request from the account's direct endpoint. It returns nothing at all when the base URL
// has to: there is no route, its endpoint is gone, or the account is not there. What went wrong there is then settled:
// the request did not run, or it is a read.
//
// A 401 (expired or rotated grant) is refused before the handler runs, so one retry with the same idempotency key
// keeps a trade exactly-once.
func (c *core) attemptDirect(ctx context.Context, req *request, until deadline) (*answer, *failure) {
	if c.direct == nil || req.direct == "" {
		return nil, nil
	}
	route := c.direct.forCall(ctx, req.direct, until.half(ctx))
	if route == nil || ctx.Err() != nil || until.passed() {
		return nil, nil
	}
	a, f := c.exchangeDirect(ctx, route, req, until)
	if f == nil && a.status == http.StatusUnauthorized && !a.cut() &&
		c.direct.discover(ctx, until.half(ctx)) == routeFound {
		if renewed := c.direct.serving(req.direct); renewed != nil {
			route = renewed
			a, f = c.exchangeDirect(ctx, route, req, until)
		}
	}
	switch learned(ctx, req, a, f) {
	case endpointWorks:
		c.direct.works(route)
		return a, f
	case accountElsewhere:
		c.direct.without(route, req.direct)
	case endpointGone:
		c.direct.leave(route)
	case endpointSuspect:
		c.direct.leave(route)
		return a, f
	case nothing:
		return a, f
	}
	if ctx.Err() != nil || until.passed() {
		return a, f
	}
	return nil, nil
}

// lesson is what an exchange with a direct endpoint says about it.
type lesson uint8

const (
	nothing lesson = iota
	// It answered, whatever the answer.
	endpointWorks
	// It does not hold the account, and refused the request before anything ran.
	accountElsewhere
	// It is gone: the request did not run, or it is a read.
	endpointGone
	// The same, but the request may have run, or took all of its time.
	endpointSuspect
)

func learned(ctx context.Context, req *request, a *answer, f *failure) lesson {
	read := req.method == http.MethodGet
	if f != nil {
		failed, _ := f.err.(*APIError)
		switch {
		case ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded):
			// The caller changed their mind.
			return nothing
		case f.unreached:
			return endpointGone
		case read && failed != nil && failed.Code == CodeNetworkError:
			return endpointGone
		}
		return endpointSuspect
	}
	if a.cut() || a.foreign {
		return endpointSuspect
	}
	switch a.status {
	case http.StatusUnauthorized, http.StatusMisdirectedRequest:
		return endpointGone
	case http.StatusConflict, http.StatusNotFound:
		said := a.err()
		if a.status == http.StatusConflict && said.Code == codeNotHot ||
			a.status == http.StatusNotFound && said.Code == "NOT_FOUND" &&
				(said.Message == "Broker account not found" || strings.HasPrefix(said.Message, "No such route")) {
			return accountElsewhere
		}
	}
	if a.broken || a.theirs() {
		return endpointGone
	}
	return endpointWorks
}

// exchangeDirect sends a request to a direct endpoint, with nothing but the grant.
func (c *core) exchangeDirect(ctx context.Context, route *route, req *request, until deadline) (*answer, *failure) {
	header := c.bare.Clone()
	header.Set("Authorization", "Bearer "+route.grant.Expose())
	return c.transport.exchange(ctx, route.restBase, req, header, until, lostOnDirect)
}

// rearm connects a kept account again with its kept login.
func (c *core) rearm(ctx context.Context, accountID string, until deadline) error {
	kept := c.keptLogin(accountID)
	if kept == nil {
		return &APIError{
			Code:    CodeNoKeptCredentials,
			Message: "No kept credentials for account " + accountID + "; call Sessions.KeepAlive first.",
		}
	}
	c.told(accountID)
	req := post("/v1/sessions").json(kept).setKey(nil)
	if req.err != nil {
		return req.err
	}
	a, f := c.attempt(ctx, req, until)
	var err error
	if f != nil {
		err = f.err
	} else {
		_, err = result[SessionStartResult](a)
	}
	if err != nil {
		var refused *APIError
		if errors.As(err, &refused) && refused.CredentialRejected() {
			c.hold(accountID, kept)
		}
		return err
	}
	// One that was replaced meanwhile must not come back.
	if c.release(accountID, kept) {
		c.direct.connectAccepted(accountID, kept.Password, kept.SessionToken)
	}
	return nil
}

// told runs the caller's callback. It must not break the request, whatever it does.
func (c *core) told(accountID string) {
	if c.config.onRearm == nil {
		return
	}
	defer func() { _ = recover() }()
	c.config.onRearm(accountID)
}

// rearmAll re-arms every kept account that is not held, best effort: one failure does not stop the others. It returns
// these accounts at once, and each one again when its login has ended, well or badly.
func (c *core) rearmAll(ctx context.Context) (accountIDs map[string]bool, ended <-chan string) {
	accountIDs = c.keptIDs(false)
	done := make(chan string, len(accountIDs))
	for accountID := range accountIDs {
		go func() {
			defer func() { done <- accountID }()
			_ = c.rearm(ctx, accountID, after(c.timeout))
		}()
	}
	return accountIDs, done
}
