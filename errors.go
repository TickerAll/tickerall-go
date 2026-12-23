package tickerall

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// The classes of an [APIError]. Tell them apart with [errors.Is]:
//
//	placed, err := client.Orders.Place(ctx, accountID, order)
//	var apiErr *tickerall.APIError
//	switch {
//	case errors.As(err, &apiErr) && apiErr.Outcome == tickerall.TradeOutcomeNotSent:
//		// nothing reached the broker: the same request can be made again
//	case errors.Is(err, tickerall.ErrServiceUnavailable),
//		apiErr != nil && (apiErr.OutcomeUnknown() || apiErr.Status >= 500),
//		errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded),
//		errors.Is(err, tickerall.ErrClosed):
//		// a timeout, a lost connection, an answer that does not say what happened, or stopped on its way:
//		// it may have run all the same, so look for it, and do not order again
//	case errors.Is(err, tickerall.ErrBroker):
//		// the broker, or the state of the broker connection, refused it
//	case err != nil:
//		// anything else: refused by the API, or by the SDK and never sent
//	}
//
// An APIError of no class is an API answer that fits no other (409, 429, 500, …) or a client-side failure,
// such as NO_KEPT_CREDENTIALS or an unreadable success body (PARSE_ERROR).
var (
	// ErrAuth is a 401: the API key, session token or credentials were refused.
	ErrAuth = errors.New("tickerall: authentication refused")
	// ErrForbidden is a 403: the key may not do this.
	ErrForbidden = errors.New("tickerall: forbidden")
	// ErrValidation is a 400 or 422: the request was refused as invalid.
	ErrValidation = errors.New("tickerall: invalid request")
	// ErrNotFound is a 404: no such resource.
	ErrNotFound = errors.New("tickerall: not found")
	// ErrBroker means that the broker, or the state of the broker connection, refused the request.
	ErrBroker = errors.New("tickerall: refused by the broker")
	// ErrTradeUnconfirmed is a 409 TRADE_UNCONFIRMED: the order, close, modify or cancel was SENT to the broker
	// but its answer did not arrive. The outcome is unknown: it may have executed. This is not a rejection.
	// [APIError.OutcomeUnknown] is true and [APIError.Transient] is false; the SDK never retries it, because
	// only a successful response is remembered under an Idempotency-Key and a replay could execute the trade a
	// second time. Look for the trade as [ErrServiceUnavailable] says, and do not send it again.
	ErrTradeUnconfirmed = errors.New("tickerall: trade unconfirmed")
	// ErrServiceUnavailable means that TickerAll was momentarily unreachable: a network blip, a deploy, or the
	// service restarting. This is NOT your fault and NOT a broker rejection. [APIError.Transient] is true, unless
	// the outcome is known to be unknown.
	//
	// It covers network failures, request timeouts, 502s and 503s. Unless [APIError.Outcome] is not_sent, a trade
	// may have reached the broker and only its answer did not reach you: after NETWORK_ERROR, after
	// REQUEST_TIMEOUT, and after a bare 5xx, one without an error of the API in it, which a proxy on the way
	// answers (in JSON, some of them) when it loses the API. Do NOT send the trade again: it can execute a second
	// time, under the same idempotency key too. Look at the positions, the pending orders and the history. A trade
	// that is there was placed. One that is not there is not known: the order may still be on its way, an offline
	// account shows nothing, and the history may still be loading. Look again later, and then decide.
	//
	// By default a trade fails fast with this error so you can re-decide with fresh prices; use
	// [WithQueueIfReconnecting] to instead queue the call and have the SDK replay it, where the API can tell a
	// repeat, once connectivity returns.
	ErrServiceUnavailable = errors.New("tickerall: service unavailable")
)

// ErrClosed is returned by a call on a client after [Client.Close], and by the calls that were still running then.
// A trade that had been sent may have executed.
var ErrClosed = errors.New("tickerall: the client is closed")

// CodeTradeUnconfirmed is the error code of a trade whose outcome is unknown: the order, close, modify or cancel was
// SENT to the broker but its answer did not arrive, so it may have executed. A single trade fails with it as
// [ErrTradeUnconfirmed] (HTTP 409, outcome "unknown"); batch results (close-all, cancel-all, bulk) carry it as
// an item's code.
const CodeTradeUnconfirmed = "TRADE_UNCONFIRMED"

// The codes the SDK gives an [APIError] itself. Every other one is the API's, or HTTP_<status>.
const (
	// CodeRequestTimeout means that the call took longer than its timeout ([WithTimeout]). A trade may have
	// executed.
	CodeRequestTimeout = "REQUEST_TIMEOUT"
	// CodeNetworkError means that there was no connection, or that it was lost before the answer came. A trade may
	// have executed.
	CodeNetworkError = "NETWORK_ERROR"
	// CodeQueueTimeout means that a queued call spent all of its time ([WithQueueMax]) behind other ones. It was
	// not sent.
	CodeQueueTimeout = "QUEUE_TIMEOUT"
	// CodeNoKeptCredentials means that [SessionsService.Rearm] was asked for an account that is not kept.
	CodeNoKeptCredentials = "NO_KEPT_CREDENTIALS"
	// CodeParseError means that an answer was not readable. With a 2xx status the request was accepted. For one that
	// changes something the Outcome is then unknown: look for the trade, and do not send it again.
	CodeParseError = "PARSE_ERROR"
)

const (
	codeNotHot    = "BROKER_ACCOUNT_NOT_HOT"
	reasonRefused = "CREDENTIAL_REJECTED"
)

// APIError is an error answer of the API, or a request that got none. Find it with [errors.As], and its class with
// [errors.Is]: see [ErrServiceUnavailable] and its siblings.
//
//	var apiErr *tickerall.APIError
//	if errors.As(err, &apiErr) {
//		log.Printf("%s (request %s)", apiErr.Code, apiErr.RequestID)
//	}
type APIError struct {
	// The HTTP status; 0 when there was no answer.
	Status int
	// The machine-readable code: the API's own (such as BROKER_REJECTED), HTTP_<status> when the answer names
	// none, or one of the SDK's: [CodeRequestTimeout], [CodeNetworkError], [CodeQueueTimeout],
	// [CodeNoKeptCredentials] and [CodeParseError].
	Code string
	// What went wrong, for people.
	Message string
	// The id of the request, for support; "" when the answer named none.
	RequestID string
	// The server's structured details, as JSON (the shape depends on Code): the same values, encoded anew. nil when
	// there are none.
	Details json.RawMessage
	// The reason in Details when the server sent one (e.g. "CREDENTIAL_REJECTED"), else "".
	Reason string
	// When the broker refused the remembered password (ISO-8601 UTC); "" unless [APIError.CredentialRejected].
	// It is the same value as the account's CredentialRejectedAt.
	CredentialRejectedAt string
	// Seconds the server asked you to wait before retrying (its Retry-After header), or nil when it sent none.
	// Sent with retryable answers such as 503 EDGE_UNREACHABLE (the broker connection is being re-established).
	RetryAfterSeconds *int64
	// What is known of a failed trade request: not_sent (the server says that nothing reached the broker, so the
	// same request can be made again) or unknown (it may have executed: sent without an answer from the broker,
	// or accepted with an answer that cannot be read, or the error answer to a write was cut off, or a proxy on the way
	// gave it: a 5xx without an error of the API in it). "" when nothing is said: a broker's own refusal, a lost
	// connection, a timeout, a proxy's 502 or 503 on the base URL, or any error that is not about a trade.
	Outcome TradeOutcome

	cause error
}

// CredentialRejected tells whether the broker refused the account's remembered password (Reason is
// "CREDENTIAL_REJECTED").
//
// Sent on 409 BROKER_ACCOUNT_NOT_HOT from account data calls, and on 401 BROKER_AUTH_FAILED from a connect that
// carried no password. Retrying cannot help: connect once with the current password. A 422
// BROKER_ACCOUNT_INVALID (the broker refused the account itself) never sets it.
func (e *APIError) CredentialRejected() bool { return e.Reason == reasonRefused }

// OutcomeUnknown is true for 409 TRADE_UNCONFIRMED and any error whose Outcome is unknown, such as a 504 from a proxy
// on the way: the request was sent but its outcome is unknown, so it may have executed. false does not mean that it did
// not: see [APIError.Transient].
//
// Never retried by the SDK. Do not send the trade again: look for it as [ErrServiceUnavailable] says.
func (e *APIError) OutcomeUnknown() bool {
	return e.Code == CodeTradeUnconfirmed || e.Outcome == TradeOutcomeUnknown
}

// Transient is true when the failure is a momentary connectivity issue (see [ErrServiceUnavailable]), false for
// application errors (auth, validation, broker rejection, …) that won't change on retry.
//
// It does not say that nothing happened: after NETWORK_ERROR, REQUEST_TIMEOUT or a bare 5xx a trade may have reached
// the broker. Only an Outcome of not_sent says that it did not, and allows the same request again. Otherwise look for
// the trade as [ErrServiceUnavailable] says.
func (e *APIError) Transient() bool { return e.class() == ErrServiceUnavailable && !e.OutcomeUnknown() }

// Error returns the message, the code and the HTTP status.
func (e *APIError) Error() string {
	if e.Status == 0 {
		return fmt.Sprintf("tickerall: %s (%s)", e.Message, e.Code)
	}
	return fmt.Sprintf("tickerall: %s (%s, HTTP %d)", e.Message, e.Code, e.Status)
}

// Is tells whether the error is of a class, such as [ErrBroker].
func (e *APIError) Is(target error) bool {
	class := e.class()
	return class != nil && class == target
}

// Unwrap returns the network error behind a NETWORK_ERROR (a *net.OpError, for example) when there is one that
// carries no secret, else nil.
func (e *APIError) Unwrap() error { return e.cause }

func (e *APIError) class() error {
	switch e.Code {
	case "POOL_SHUTTING_DOWN":
		// Transient.
		return ErrServiceUnavailable
	case CodeTradeUnconfirmed:
		return ErrTradeUnconfirmed
	case "BROKER_REJECTED", "BROKER_AUTH_FAILED", "BROKER_UNREACHABLE", codeNotHot,
		"BROKER_ACCOUNT_ALREADY_LINKED", "BROKER_ACCOUNT_HELD_BY_ANOTHER_KEY", "BROKER_ACCOUNT_NOT_FOUND",
		"TICKET_NOT_FOUND":
		return ErrBroker
	}
	switch e.Status {
	case 401:
		return ErrAuth
	case 403:
		return ErrForbidden
	case 404:
		return ErrNotFound
	case 400, 422:
		return ErrValidation
	case 502, 503:
		return ErrServiceUnavailable
	case 0:
		if e.Code == CodeRequestTimeout || e.Code == CodeNetworkError || e.Code == CodeQueueTimeout {
			return ErrServiceUnavailable
		}
	}
	return nil
}

// readBody fills in what the body of an error answer says.
func (e *APIError) readBody(body []byte) {
	if len(body) == 0 {
		return
	}
	value, err := parseJSON(body)
	if err != nil {
		e.Code = CodeParseError
		e.Message = strings.ToValidUTF8(string(body), "\uFFFD")
		return
	}
	fields, ok := value.(map[string]any)
	if !ok {
		return
	}
	if code, ok := fields["error"].(string); ok {
		e.Code = code
	}
	if message, ok := asText(fields["message"]); ok {
		e.Message = message
	}
	if outcome := TradeOutcome(textField(value, "outcome")); outcome == TradeOutcomeNotSent ||
		outcome == TradeOutcomeUnknown {
		e.Outcome = outcome
	}
	if details := fields["details"]; details != nil {
		e.Details, _ = rawJSON(details)
		e.Reason = textField(details, "reason")
		if e.CredentialRejected() {
			e.CredentialRejectedAt = textField(details, "credentialRejectedAt")
		}
	}
}

// ArgumentError is a misuse of the SDK, such as an empty account id or a number JSON cannot carry. It is returned
// before anything is sent.
type ArgumentError struct {
	// What is wrong.
	Message string
}

// Error returns the message.
func (e *ArgumentError) Error() string { return "tickerall: invalid argument: " + e.Message }

func argumentErrorf(format string, args ...any) error {
	return &ArgumentError{Message: fmt.Sprintf(format, args...)}
}

// The codes of a [StreamError].
const (
	// StreamConnectFailed means that the stream could not be opened.
	StreamConnectFailed = "STREAM_CONNECT_FAILED"
	// StreamTimeout means that a wait on the stream took too long.
	StreamTimeout = "STREAM_TIMEOUT"
	// StreamClosed means that the stream is closed for good.
	StreamClosed = "STREAM_CLOSED"
)

// StreamError is a failure of the live stream: it could not be opened, it is closed, or a wait on it timed out.
type StreamError struct {
	// [StreamConnectFailed], [StreamTimeout] or [StreamClosed].
	Code string
	// What went wrong, for people.
	Message string
	// The HTTP status of a refused handshake, else 0.
	Status int

	cause error
}

// Error returns the message and the code.
func (e *StreamError) Error() string { return fmt.Sprintf("tickerall: %s (%s)", e.Message, e.Code) }

// Unwrap returns the network error behind it when there is one that carries no secret, else nil.
func (e *StreamError) Unwrap() error { return e.cause }

// stopped is the error of a call whose context ended: the caller's own, or the client was closed.
func stopped(ctx context.Context, sent bool) error {
	note := ""
	if sent {
		note = "; the request may have reached the API"
	}
	if errors.Is(context.Cause(ctx), ErrClosed) {
		return fmt.Errorf("%w%s", ErrClosed, note)
	}
	if cause := context.Cause(ctx); cause != nil && !errors.Is(ctx.Err(), cause) {
		return fmt.Errorf("tickerall: the call was stopped by its context: %w: %w%s", ctx.Err(), cause, note)
	}
	return fmt.Errorf("tickerall: the call was stopped by its context: %w%s", ctx.Err(), note)
}
