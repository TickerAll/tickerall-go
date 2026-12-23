package tickerall

import (
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"time"
)

// Secret is a text that stays out of logs: a broker password, a session token, a webhook signing key.
//
// Make one with [NewSecret] and read it with [Secret.Expose]. Everything that prints or serializes it, such as
// fmt, log/slog and encoding/json, shows "[redacted]"; only the SDK writes the text itself, into the request
// it belongs to. The zero Secret means "not set".
//
// Two Secrets are not comparable with ==: compare what Expose returns.
type Secret struct {
	_ [0]func() // not comparable
	// A pointer: fmt then prints an address, not the text, even through an unexported field.
	text *string
}

const redacted = "[redacted]"

// NewSecret wraps a text. An empty text is a secret that is set, but empty.
func NewSecret(text string) Secret { return Secret{text: &text} }

// Expose returns the text; "" when the secret is not set.
func (s Secret) Expose() string {
	if s.text == nil {
		return ""
	}
	return *s.text
}

// IsZero tells whether the secret is not set.
func (s Secret) IsZero() bool { return s.text == nil }

// String returns "[redacted]", or "" when the secret is not set.
func (s Secret) String() string {
	if s.text == nil {
		return ""
	}
	return redacted
}

// Format writes what [Secret.String] returns, whatever the verb.
func (s Secret) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, s.String()) }

// MarshalJSON writes "[redacted]", or null when the secret is not set.
func (s Secret) MarshalJSON() ([]byte, error) {
	if s.text == nil {
		return []byte("null"), nil
	}
	return []byte(`"` + redacted + `"`), nil
}

// Patch is a field with three states: left out of the request (the zero value), an explicit null, or a value.
//
// [Set] makes a value and [Null] a null:
//
//	tickerall.UpdateSeatParams{
//		Label:     tickerall.Set("desk 7"),    // change it
//		RateLimit: tickerall.Null[int64](),    // clear it
//		// RateLimits is not named: it stays as it is
//	}
//
// The type of a whole number has to be named: Set[int64](600).
type Patch[T any] struct {
	state patchState
	value T
}

type patchState uint8

const (
	patchUnset patchState = iota
	patchNull
	patchSet
)

// Set returns a [Patch] that sends this value.
func Set[T any](value T) Patch[T] { return Patch[T]{state: patchSet, value: value} }

// Null returns a [Patch] that sends an explicit null, which clears the field.
func Null[T any]() Patch[T] { return Patch[T]{state: patchNull} }

// IsZero tells whether the field is left out of the request.
func (p Patch[T]) IsZero() bool { return p.state == patchUnset }

// IsNull tells whether the field is sent as null.
func (p Patch[T]) IsNull() bool { return p.state == patchNull }

// Get returns the value, and false when the field is left out or null.
func (p Patch[T]) Get() (T, bool) { return p.value, p.state == patchSet }

// String returns the value as text, "null" or "unset". A [Secret] stays hidden.
func (p Patch[T]) String() string {
	switch p.state {
	case patchSet:
		return fmt.Sprint(p.value)
	case patchNull:
		return "null"
	default:
		return "unset"
	}
}

// MarshalJSON writes the value, or null when there is none. A [Secret] stays hidden.
func (p Patch[T]) MarshalJSON() ([]byte, error) { return json.Marshal(p.content()) }

func (p Patch[T]) content() any {
	if p.state == patchSet {
		return p.value
	}
	return nil
}

// AnyTicket is a ticket as a [Ticket] (a number) or a [TicketText]. Order and position tickets in the answers
// have one of the two types, so you can hand them on as they are.
type AnyTicket interface {
	fmt.Stringer
	ticket() (string, bool)
}

// Ticket is an order or position ticket as a number.
type Ticket int64

// TicketText is an order or position ticket as text.
type TicketText string

// String returns the ticket's digits.
func (t Ticket) String() string { return strconv.FormatInt(int64(t), 10) }

// String returns the ticket as it is.
func (t TicketText) String() string { return string(t) }

func (t Ticket) ticket() (string, bool)     { return t.String(), true }
func (t TicketText) ticket() (string, bool) { return string(t), usableID(string(t)) }

// ticketText checks a ticket and returns its text.
func ticketText(name string, ticket AnyTicket) (string, error) {
	if isNil(ticket) {
		return "", argumentErrorf("%s is missing", name)
	}
	text, ok := ticket.ticket()
	if !ok {
		return "", argumentErrorf("%s %q is not a ticket", name, text)
	}
	return text, nil
}

// isNil tells whether an interface holds nothing, or a nil pointer.
func isNil(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// AnyAccount is a broker login as an [AccountNumber] or an [AccountText]; it is sent in the type you give it.
type AnyAccount interface {
	fmt.Stringer
	account()
}

// AccountNumber is a broker login as a number.
type AccountNumber int64

// AccountText is a broker login as text.
type AccountText string

// String returns the login's digits.
func (a AccountNumber) String() string { return strconv.FormatInt(int64(a), 10) }

// String returns the login as it is.
func (a AccountText) String() string { return string(a) }

func (AccountNumber) account() {}
func (AccountText) account()   {}

// AnyTime is a point in time as a [Time], a [TimeText] or a [UnixTime].
type AnyTime interface {
	fmt.Stringer
	timeText() (string, error)
}

// Time is a native time, sent as ISO-8601 UTC with milliseconds: tickerall.Time(time.Now()).
type Time time.Time

// TimeText is a time already written the way the API takes it, sent as it is.
type TimeText string

// UnixTime is a Unix time, sent as the number it is. Where the API reads one, a number below 10^12 is in
// seconds and any other in milliseconds.
type UnixTime int64

const isoMillis = "2006-01-02T15:04:05.000Z"

// String returns the time in ISO-8601 UTC, with milliseconds.
func (t Time) String() string { return time.Time(t).UTC().Format(isoMillis) }

// String returns the text as it is.
func (t TimeText) String() string { return string(t) }

// String returns the number.
func (t UnixTime) String() string { return strconv.FormatInt(int64(t), 10) }

func (t Time) timeText() (string, error) {
	if year := time.Time(t).UTC().Year(); year < 0 || year > 9999 {
		return "", argumentErrorf("the year %d cannot be written as ISO-8601", year)
	}
	return t.String(), nil
}
func (t TimeText) timeText() (string, error) { return string(t), nil }
func (t UnixTime) timeText() (string, error) { return t.String(), nil }

// MarshalJSON writes the time as [Time.String] does.
func (t Time) MarshalJSON() ([]byte, error) {
	text, err := t.timeText()
	if err != nil {
		return nil, err
	}
	return []byte(`"` + text + `"`), nil
}
