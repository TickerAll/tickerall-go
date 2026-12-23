package tickerall

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

// request is one API request, ready to be sent any number of times. The first problem found while it is put
// together sticks, and the call returns it before anything is sent.
type request struct {
	method string
	// Path and query, already encoded.
	path, query string
	// What follows the next {} of the path.
	rest []string
	// nil = no body, and no Content-Type.
	body []byte
	key  string
	// The account to re-arm when it went cold.
	account string
	// The account whose direct endpoint may serve this call.
	direct string
	err    error
}

// newRequest fills the ids into the {}s of a path. An id that is empty or a dot segment would address another
// resource.
func newRequest(method, path string, ids ...string) *request {
	parts := strings.Split(path, "{}")
	r := &request{method: method, path: parts[0], rest: parts[1:]}
	for _, id := range ids {
		if !usableID(id) {
			r.fail(argumentErrorf("%q is not an id", id))
		}
		r.fill(id)
	}
	return r
}

func (r *request) fill(id string) {
	r.path += escape(id) + r.rest[0]
	r.rest = r.rest[1:]
}

// ticket fills a ticket into the next {}.
func (r *request) ticket(ticket AnyTicket) *request {
	text, err := ticketText("the ticket", ticket)
	r.fill(text)
	return r.fail(err)
}

func get(path string, ids ...string) *request   { return newRequest(http.MethodGet, path, ids...) }
func post(path string, ids ...string) *request  { return newRequest(http.MethodPost, path, ids...) }
func patch(path string, ids ...string) *request { return newRequest(http.MethodPatch, path, ids...) }
func del(path string, ids ...string) *request   { return newRequest(http.MethodDelete, path, ids...) }

func (r *request) fail(err error) *request {
	if r.err == nil && err != nil {
		r.err = err
	}
	return r
}

// json sets the body.
func (r *request) json(body any) *request {
	content, err := marshal(body)
	r.body = content
	return r.fail(err)
}

// forAccount re-arms this account when it went cold.
func (r *request) forAccount(accountID string) *request {
	r.account = accountID
	return r
}

// directly lets the account's direct endpoint serve the call.
func (r *request) directly(accountID string) *request {
	r.direct = accountID
	return r
}

// add appends a query parameter.
func (r *request) add(name, value string) *request {
	if !utf8.ValidString(value) {
		return r.fail(argumentErrorf("%s is not valid UTF-8", name))
	}
	return r.addEncoded(name, escape(value))
}

// addText appends a text, unless it is unset or empty.
func (r *request) addText(name string, value *string) *request {
	if value == nil || *value == "" {
		return r
	}
	return r.add(name, *value)
}

func (r *request) addInt(name string, value *int64) *request {
	if value == nil {
		return r
	}
	return r.add(name, strconv.FormatInt(*value, 10))
}

// addList appends the values with commas between them, unless there are none.
func (r *request) addList(name string, values []string) *request {
	if len(values) == 0 {
		return r
	}
	encoded := make([]string, len(values))
	for i, value := range values {
		if !utf8.ValidString(value) {
			return r.fail(argumentErrorf("%s is not valid UTF-8", name))
		}
		encoded[i] = escape(value)
	}
	return r.addEncoded(name, strings.Join(encoded, ","))
}

func (r *request) addEncoded(name, value string) *request {
	separator := "&"
	if r.query == "" {
		separator = "?"
	}
	r.query += separator + name + "=" + value
	return r
}

// addTime appends a time, unless there is none.
func (r *request) addTime(name string, at AnyTime) *request {
	if isNil(at) {
		return r
	}
	text, err := at.timeText()
	if err != nil {
		return r.fail(err)
	}
	return r.add(name, text)
}

// setKey sets the idempotency key; without one a random UUID v4.
func (r *request) setKey(key *string) *request {
	switch {
	case key == nil:
		r.key = newKey()
	case strings.TrimSpace(*key) == "":
		// No key would mean no protection against running twice.
		return r.fail(argumentErrorf("the idempotency key is empty"))
	case !validHeaderValue(*key):
		return r.fail(argumentErrorf("the idempotency key is not a valid header value"))
	default:
		r.key = *key
	}
	return r
}

// A filter that narrows what a call acts on. A blank one is refused.
type filter struct {
	name  string
	value *string
}

func (r *request) narrowed(filters ...filter) *request {
	for _, filter := range filters {
		if filter.value != nil && strings.TrimSpace(*filter.value) == "" {
			return r.fail(argumentErrorf(
				"%s is blank; to act on everything, leave it out", filter.name))
		}
	}
	return r
}

// usableID: an id that is empty, "." or ".." names nothing.
func usableID(id string) bool {
	return id != "" && id != "." && id != ".." && utf8.ValidString(id)
}

// escape is encodeURIComponent, for path segments and query values.
func escape(text string) string {
	var b strings.Builder
	for i := range len(text) {
		c := text[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// newKey returns a random UUID v4.
func newKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // it never fails
	b[6] = b[6]&0x0F | 0x40
	b[8] = b[8]&0x3F | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// validHeaderValue refuses control characters, which net/http would only refuse once it sends.
func validHeaderValue(value string) bool {
	return strings.IndexFunc(value, func(r rune) bool { return r < ' ' && r != '\t' || r == 0x7F }) < 0
}

func validHeaderName(name string) bool {
	return name != "" && strings.IndexFunc(name, func(r rune) bool {
		return !(r < 0x80 && ('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' ||
			strings.ContainsRune("!#$%&'*+-.^_`|~", r)))
	}) < 0
}
