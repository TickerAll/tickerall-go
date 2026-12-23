package tickerall

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// keyHeader is spelled in lower case on purpose. net/http repeats a request by itself, body or not, when its
// header map has a canonical "Idempotency-Key"; HTTP itself does not care about the case.
var keyHeader = strings.ToLower("Idempotency-Key")

// locationHeader is where net/http does not look for it either.
var locationHeader = strings.ToLower("Location")

// setHeader sets a header of the caller, without waking net/http's own repeats.
func setHeader(header http.Header, name, value string) {
	switch canonical := http.CanonicalHeaderKey(name); canonical {
	case "Idempotency-Key", "X-Idempotency-Key":
		header[strings.ToLower(canonical)] = []string{value}
	default:
		header.Set(name, value)
	}
}

// deadline is when an attempt has to be over: the routing lookup, the exchange and the whole body, and the
// re-arm of a cold account with the retry after it.
type deadline struct {
	at      time.Time
	timeout time.Duration
}

func after(timeout time.Duration) deadline {
	return deadline{at: time.Now().Add(timeout), timeout: timeout}
}

func (d deadline) passed() bool { return !time.Now().Before(d.at) }

// half is when a detour, such as the routing lookup, has to be over: it takes at most half of what is left until this
// deadline or the caller's own, whichever comes first.
func (d deadline) half(ctx context.Context) time.Time {
	end := d.at
	if own, ok := ctx.Deadline(); ok && own.Before(end) {
		end = own
	}
	return time.Now().Add(time.Until(end) / 2)
}

func (d deadline) err() *APIError {
	return &APIError{Code: CodeRequestTimeout, Message: "Request timed out after " + millis(d.timeout)}
}

func millis(d time.Duration) string { return strconv.FormatInt(d.Milliseconds(), 10) + "ms" }

// failure is a request that did not succeed, and whether it may have run all the same.
type failure struct {
	err  error
	lost lost
	// It is certain that no connection was made.
	unreached bool
}

type lost uint8

const (
	// There was an answer, or the request never left.
	lostNot lost = iota
	// Lost at the base URL: may be replayed there.
	lostOnBase
	// Lost at a direct endpoint: never replayed.
	lostOnDirect
)

// answer is any HTTP answer.
type answer struct {
	status     int
	requestID  string
	retryAfter *int64
	body       []byte
	// The answer to a write.
	write bool
	// An error answer whose body was cut off: what it said is not known.
	broken bool
	// An error answer to a write that a proxy gave in place of the API, which may have run it: see judge.
	foreign bool
	// The same, but it can be replayed.
	lost lost
	// Where a redirect leads. It may hold a grant.
	location string
}

func (a *answer) ok() bool { return a.status >= 200 && a.status < 300 }

// cut: it may have said that a trade was sent without an answer.
func (a *answer) cut() bool { return a.write && a.broken }

// theirs tells whether a 5xx is of a proxy on the way: an error of the API is a JSON object with a text error. A proxy,
// whose own may be JSON too, could not reach the server, or lost it while the request ran.
func (a *answer) theirs() bool {
	if a.status < 500 || a.broken {
		return false
	}
	body, _ := parseJSON(a.body)
	fields, _ := body.(map[string]any)
	_, own := fields["error"].(string)
	return !own
}

// judge looks at who gave the answer to a write.
func (a *answer) judge(kind lost) {
	if !a.theirs() {
		return
	}
	if kind == lostOnBase && (a.status == http.StatusBadGateway || a.status == http.StatusServiceUnavailable) {
		a.lost = kind
	} else {
		a.foreign = true
	}
}

func (a *answer) redirects() bool {
	switch a.status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

// next returns the address a redirect leads to, or nil when there is none that can be used.
func (a *answer) next(from *url.URL) *url.URL {
	if !a.redirects() || a.location == "" {
		return nil
	}
	to, err := from.Parse(a.location)
	if err != nil || to.Hostname() == "" || to.User != nil || to.Scheme != "http" && to.Scheme != "https" {
		return nil
	}
	return to
}

func (a *answer) err() *APIError {
	err := &APIError{
		Status:            a.status,
		Code:              "HTTP_" + strconv.Itoa(a.status),
		Message:           http.StatusText(a.status),
		RequestID:         a.requestID,
		RetryAfterSeconds: a.retryAfter,
	}
	if err.Message == "" {
		err.Message = "Request failed"
	}
	if a.redirects() {
		// Its body may repeat the address.
		err.Message = "The server answered with a redirect that was not followed: is the base URL right?"
	} else {
		err.readBody(a.body)
	}
	if a.cut() {
		// A replay could double the trade.
		err.Outcome = TradeOutcomeUnknown
		err.Message += ": the answer was cut off, so the outcome is unknown"
	}
	if a.foreign {
		err.Outcome = TradeOutcomeUnknown
	}
	return err
}

// result reads a success body. Nothing at all is not a result.
func result[T any](a *answer) (*T, error) {
	// The body itself may hold a secret: say what is wrong, not what it says.
	unusable := func(what string) error {
		err := &APIError{
			Status: a.status, Code: CodeParseError, RequestID: a.requestID,
			Message: "The server answered " + strconv.Itoa(a.status) + " with " + what + ".",
		}
		if a.write {
			err.Outcome = TradeOutcomeUnknown
			err.Message = "The request was accepted, but the server answered with " + what +
				": check the account before you retry."
		}
		return err
	}
	if a.status == http.StatusNoContent || len(bytes.TrimSpace(a.body)) == 0 {
		return nil, unusable("no result")
	}
	value, err := parseJSON(a.body)
	if err != nil {
		return nil, unusable("a body that is not JSON")
	}
	if value == nil {
		return nil, unusable("no result")
	}
	body := new(T)
	if !read(reflect.ValueOf(body).Elem(), value) {
		return nil, unusable("a body that is not of the expected shape")
	}
	return body, nil
}

// transport runs exchanges. It never sends a write twice: see send.
type transport struct {
	client *http.Client
	// The connections, when they are the SDK's own.
	own *http.Transport
}

// newTransport takes the caller's client, or makes one.
//
// The SDK's own connections speak HTTP/1.1 only: an HTTP/2 connection repeats a request by itself when the
// server says it did not run it.
func newTransport(theirs *http.Client) *transport {
	t := &transport{}
	if theirs != nil {
		// Theirs is not touched: this is a copy.
		client := *theirs
		t.client = &client
	} else {
		protocols := new(http.Protocols)
		protocols.SetHTTP1(true)
		t.own = &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			Protocols:           protocols,
			MaxIdleConnsPerHost: 100,
			IdleConnTimeout:     90 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second,
		}
		t.client = &http.Client{Transport: t.own}
	}
	t.client.Transport = staying{t.client.Transport}
	return t
}

// staying hides from http.Client where a redirect leads. Followed there, it would repeat a trade or turn it into a
// GET, and an address that cannot be read would stand in the error, grant and all. For a read, exchange follows it.
type staying struct{ next http.RoundTripper }

func (s staying) RoundTrip(r *http.Request) (*http.Response, error) {
	next := s.next
	if next == nil {
		next = http.DefaultTransport
	}
	response, err := next.RoundTrip(r)
	if err != nil || response == nil || response.StatusCode/100 != 3 {
		return response, err
	}
	// A copy: the caller's transport may keep what it returns.
	hidden := *response
	hidden.Header = response.Header.Clone()
	delete(hidden.Header, "Location")
	if location := response.Header.Get("Location"); location != "" {
		hidden.Header[locationHeader] = []string{location}
	}
	return &hidden, nil
}

var (
	errTimeout = errors.New("timed out")
	errRepeat  = errors.New("not repeated")
)

const maxRedirects = 20

// exchange sends a request and reads the answer. It fails when there is none: a timeout, a network failure or the
// end of ctx. Any HTTP status is an answer.
//
// A read follows redirects: the base URL sends it to the server that holds the account. That address brings its own
// grant, so another origin gets nothing of ours. A write is sent once, whatever the answer.
func (t *transport) exchange(
	ctx context.Context, base string, req *request, header http.Header, until deadline, kind lost,
) (*answer, *failure) {
	address, err := url.Parse(base + req.path + req.query)
	if err != nil {
		return nil, &failure{err: argumentErrorf("the request address is not usable"), unreached: true}
	}
	for followed := 0; ; followed++ {
		a, f := t.send(ctx, address, req, header, until, kind)
		if f != nil {
			return nil, f
		}
		if req.method != http.MethodGet {
			a.judge(kind)
			return a, nil
		}
		next := a.next(address)
		if next == nil {
			return a, nil
		}
		if followed == maxRedirects {
			return nil, &failure{err: &APIError{Code: CodeNetworkError, Message: "Too many redirects"}}
		}
		if origin(next) != origin(address) {
			header = harmless(header)
		}
		address = next
	}
}

// origin is scheme, host and port.
func origin(address *url.URL) string {
	port := address.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[address.Scheme]
	}
	return address.Scheme + "://" + strings.ToLower(address.Hostname()) + ":" + port
}

// harmless returns the headers that any server may see: the caller's own can be credentials.
func harmless(header http.Header) http.Header {
	kept := make(http.Header)
	for _, name := range [...]string{"User-Agent", "Accept"} {
		if values, ok := header[name]; ok {
			kept[name] = values
		}
	}
	return kept
}

// grantsIn returns the grant in an address, as it stands there and decoded.
func grantsIn(address *url.URL) []string {
	var grants []string
	for pair := range strings.SplitSeq(address.RawQuery, "&") {
		if raw, ok := strings.CutPrefix(pair, "grant="); ok {
			grants = append(grants, raw)
			if plain, err := url.QueryUnescape(raw); err == nil {
				grants = append(grants, plain)
			}
		}
	}
	return telling(grants)
}

// telling leaves out what is too short to be a secret, and would hide half of a message.
func telling(secrets []string) []string {
	return slices.DeleteFunc(secrets, func(secret string) bool { return len(secret) < 4 })
}

// send sends a request once and reads the answer.
//
// net/http repeats a request by itself when a connection turns out to be dead. For a write that must not
// happen, unless not a single byte of it was sent:
//   - the idempotency key is not where net/http looks for it, which would make it repeat a write whose answer
//     was lost;
//   - on the SDK's own connections (HTTP/1.1) what is left is the safe case, nothing written at all;
//   - on a caller's client, HTTP/2 could repeat it after a GOAWAY or a REFUSED_STREAM: there the body cannot be
//     read a second time, and the tracer stops a second try before it is written.
func (t *transport) send(
	ctx context.Context, address *url.URL, req *request, header http.Header, until deadline, kind lost,
) (*answer, *failure) {
	if ctx.Err() != nil {
		return nil, &failure{err: stopped(ctx, false)}
	}
	if until.passed() {
		return nil, &failure{err: until.err()}
	}
	timed, cancelTimer := context.WithDeadlineCause(ctx, until.at, errTimeout)
	defer cancelTimer()
	attempt, stop := context.WithCancelCause(timed)
	defer stop(nil)
	write := req.method != http.MethodGet
	trace := &tracer{once: write && t.own == nil, stop: stop}
	sent, err := http.NewRequestWithContext(
		httptrace.WithClientTrace(attempt, trace.hooks()), req.method, address.String(), nil)
	if err != nil {
		return nil, &failure{err: argumentErrorf("the request address is not usable"), unreached: true}
	}
	sent.Header = header.Clone()
	if host := header.Get("Host"); host != "" {
		sent.Host = host
	}
	if sent.Header.Get("Accept") == "" {
		sent.Header.Set("Accept", "application/json")
	}
	if req.body != nil {
		sent.Header.Set("Content-Type", "application/json")
		sent.ContentLength = int64(len(req.body))
		sent.Body = io.NopCloser(bytes.NewReader(req.body))
		if t.own != nil {
			sent.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(req.body)), nil }
		}
	}
	if req.key != "" {
		sent.Header[keyHeader] = []string{req.key}
	}

	fail := func(err error) *failure {
		f := &failure{unreached: trace.neverSent()}
		if write && !f.unreached {
			f.lost = kind
		}
		switch {
		case ctx.Err() != nil:
			f.err = stopped(ctx, f.lost != lostNot)
		case errors.Is(context.Cause(attempt), errTimeout):
			f.err = until.err()
		case errors.Is(context.Cause(attempt), errRepeat):
			f.err = &APIError{Code: CodeNetworkError, Message: "The connection was lost before the answer came"}
		default:
			f.err = networkError(err, append(secretsOf(header), grantsIn(sent.URL)...))
		}
		return f
	}
	response, err := t.client.Do(sent)
	if err != nil {
		if t.own != nil && errors.Is(context.Cause(ctx), ErrClosed) {
			// A connection that was being made is kept for later, also when Close has just dropped the idle ones.
			t.own.CloseIdleConnections()
		}
		return nil, fail(err)
	}
	defer response.Body.Close()
	a := &answer{
		write:      write,
		status:     response.StatusCode,
		requestID:  strings.ToValidUTF8(response.Header.Get("X-Request-Id"), "\uFFFD"),
		retryAfter: retryAfter(response.Header.Get("Retry-After")),
	}
	if location := response.Header[locationHeader]; len(location) > 0 {
		a.location = location[0]
	}
	a.body, err = io.ReadAll(response.Body)
	if err == nil {
		if !a.ok() {
			// An error page may repeat the address.
			for _, grant := range grantsIn(sent.URL) {
				a.body = bytes.ReplaceAll(a.body, []byte(grant), []byte(redacted))
			}
		}
		return a, nil
	}
	f := fail(err)
	var apiErr *APIError
	if !a.ok() && ctx.Err() == nil && errors.As(f.err, &apiErr) && (write || apiErr.Code == CodeNetworkError) {
		// The status says enough without its body, except whether a write may have executed.
		a.body, a.broken = nil, true
		return a, nil
	}
	return nil, f
}

// tracer watches one exchange.
type tracer struct {
	once              bool
	stop              context.CancelCauseFunc
	asked, got, wrote atomic.Bool
}

func (t *tracer) hooks() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		GetConn: func(string) { t.asked.Store(true) },
		GotConn: func(info httptrace.GotConnInfo) {
			t.got.Store(true)
			if !t.once || !t.wrote.Load() {
				return
			}
			// The first try may have reached the server: whatever repeats it, this one must not go out.
			t.stop(errRepeat)
			secure, ok := info.Conn.(*tls.Conn)
			if !ok || secure.ConnectionState().NegotiatedProtocol != "h2" {
				_ = info.Conn.Close()
			}
		},
		WroteHeaderField: func(string, []string) { t.wrote.Store(true) },
		WroteHeaders:     func() { t.wrote.Store(true) },
	}
}

// neverSent is true when it is certain that nothing left: there never was a connection (refused, DNS, TLS).
func (t *tracer) neverSent() bool { return t.asked.Load() && !t.got.Load() }

// networkError describes an exchange that broke, without the address and without a secret.
func networkError(err error, secrets []string) *APIError {
	message, cause := describe(err, secrets)
	var timeout interface{ Timeout() bool }
	if errors.As(err, &timeout) && timeout.Timeout() {
		// The caller may have set a timeout on their own HTTP client. It is no cause: a caller who asks for
		// context.DeadlineExceeded wants to know of their own context.
		return &APIError{Code: CodeRequestTimeout, Message: message}
	}
	return &APIError{Code: CodeNetworkError, Message: message, cause: cause}
}

// secretsOf returns the header values that must not show up anywhere.
func secretsOf(header http.Header) []string {
	var secrets []string
	for name, values := range header {
		if name == "User-Agent" || name == "Accept" {
			continue
		}
		for _, value := range values {
			secrets = append(secrets, value, strings.TrimPrefix(value, "Bearer "))
		}
	}
	// The longest first: one may be a part of another.
	slices.SortFunc(secrets, func(a, b string) int { return len(b) - len(a) })
	return telling(secrets)
}

// describe returns the message of a network error, and the part of it that is fit to be shown: a *url.Error
// carries the address, and an error of the caller's own transport can carry anything.
func describe(err error, secrets []string) (string, error) {
	var addressed *url.Error
	for errors.As(err, &addressed) {
		err = addressed.Err
	}
	message := err.Error()
	for _, secret := range secrets {
		message = strings.ReplaceAll(message, secret, redacted)
	}
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		if presentable(cause, secrets) {
			return message, cause
		}
	}
	return message, nil
}

// presentable tells whether an error and all it wraps come from the standard library and name no secret.
func presentable(err error, secrets []string) bool {
	kind := reflect.TypeOf(err)
	if kind.Kind() == reflect.Pointer {
		kind = kind.Elem()
	}
	switch root, _, _ := strings.Cut(kind.PkgPath(), "/"); root {
	case "bufio", "compress", "context", "crypto", "errors", "fmt", "internal", "io", "net", "os", "syscall":
	default:
		return false
	}
	if kind == reflect.TypeFor[url.Error]() {
		return false
	}
	text := err.Error()
	if slices.ContainsFunc(secrets, func(secret string) bool { return strings.Contains(text, secret) }) {
		return false
	}
	switch wrapper := err.(type) {
	case interface{ Unwrap() error }:
		inner := wrapper.Unwrap()
		return inner == nil || presentable(inner, secrets)
	case interface{ Unwrap() []error }:
		return !slices.ContainsFunc(wrapper.Unwrap(), func(inner error) bool { return !presentable(inner, secrets) })
	}
	return true
}

// retryAfter reads delay-seconds, the only form the API sends.
func retryAfter(raw string) *int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.Trim(raw, "0123456789") != "" {
		return nil
	}
	// Out of range reads as the largest number.
	seconds, _ := strconv.ParseInt(raw, 10, 64)
	return &seconds
}
