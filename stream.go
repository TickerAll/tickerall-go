package tickerall

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"math/rand/v2"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

const (
	defaultWaitConnected = 30 * time.Second
	defaultWaitTick      = 5 * time.Second
	// How long the closing handshake may take before the connection is dropped.
	closingTime = 5 * time.Second
	maxMessage  = 100 << 20
	// Events kept for a first Events call.
	maxBacklog = 4096

	codeLost   = 1006
	codeNoCode = int(websocket.StatusNoStatusRcvd)
	// The stream itself left the connection for another address.
	codeMoved = int(websocket.StatusNormalClosure)
	// A direct endpoint closes with these: the grant is not good there, or it is the wrong endpoint.
	codeBadGrant, codeWrongEndpoint = 4001, 4002

	// Between two batches of restored subscriptions: the server takes 20 messages a second.
	batchPause = 250 * time.Millisecond
)

// clocks are the times of a stream; only tests change them.
type clocks struct {
	heartbeat, heartbeatTimeout time.Duration
	backoff                     []time.Duration
}

var streamClocks = clocks{
	heartbeat: 25 * time.Second, heartbeatTimeout: 10 * time.Second,
	backoff: []time.Duration{
		time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second,
	},
}

// StreamService opens live streams.
type StreamService struct{ core *core }

// Connect opens a live WebSocket stream.
//
// Every call opens a connection of its own; one carries any number of accounts and subscriptions. ctx and the timeout
// (the client's, unless [WithTimeout] says otherwise) bound this first connection only, not the life of the stream. A
// direct endpoint that does not open within half of that is left for the base URL. A first connection that fails there
// too is a [*StreamError] with code [StreamConnectFailed] (its Status is the HTTP status when the server refused it) and
// nothing is retried behind it: call Connect again. Once open, the stream reconnects by itself.
//
// Close the stream when you are done with it: one that is only dropped stays connected, until [Client.Close].
func (s *StreamService) Connect(ctx context.Context, opts ...CallOption) (*Stream, error) {
	c := s.core
	timeout, err := c.callTimeout(opts)
	if err != nil {
		return nil, err
	}
	ctx, release := c.scope(ctx)
	defer release()
	if ctx.Err() != nil {
		return nil, stopped(ctx, false)
	}
	until := after(timeout)
	stream := &Stream{&streamData{
		core: c, clocks: c.clocks, state: StreamStateOpen, prices: make(map[string]*price),
		queued: make(chan struct{}, 1), done: make(chan struct{}), keeping: true,
	}}
	conn, err := stream.connect(ctx, until)
	if err != nil {
		return nil, err
	}
	var free func()
	stream.live, free = c.scope(context.Background())
	stream.live, stream.stop = context.WithCancel(stream.live)
	stream.hard, stream.abort = context.WithCancel(context.Background())
	end := func() {
		stream.stop()
		stream.abort()
		free()
	}
	if !c.life.add(stream) {
		end()
		_ = conn.CloseNow()
		return nil, ErrClosed
	}
	go func() {
		defer close(stream.done)
		defer c.life.remove(stream)
		defer end()
		defer stream.finish()
		stream.run(conn)
	}()
	return stream, nil
}

// add registers a stream with the client and with that of its owner; false when one of them is closed.
func (l *lifetime) add(s *Stream) bool {
	for at := l; at != nil; at = at.parent {
		at.mu.Lock()
		closed := at.ctx.Err() != nil
		if !closed {
			at.streams[s] = struct{}{}
		}
		at.mu.Unlock()
		if closed {
			l.remove(s)
			return false
		}
	}
	return true
}

func (l *lifetime) remove(s *Stream) {
	for ; l != nil; l = l.parent {
		l.mu.Lock()
		delete(l.streams, s)
		l.mu.Unlock()
	}
}

// Stream is a live stream ([StreamService.Connect]). It is safe for concurrent use.
//
// It keeps itself connected: a lost link is re-established with growing pauses (1 s to 30 s), kept sessions are
// re-armed and every subscription is restored, those of an account as soon as its own re-arm has ended. Close it when
// you are done.
//
// A direct endpoint (see [WithMesh]) may not serve an account you subscribe to later. The stream then moves at once to
// one that serves them all: a [*StreamCloseEvent] with code 1000, a [*StreamReconnectEvent] and a [*StreamOpenEvent]. What
// was sent in between is missed, as in any outage.
//
//	stream, err := client.Stream.Connect(ctx)
//	if err != nil {
//		return err
//	}
//	defer stream.Close()
//	if err := stream.SubscribeTicks(accountID, "EURUSD"); err != nil {
//		return err
//	}
//	for event := range stream.Events(ctx) {
//		if tick, ok := event.(*tickerall.TickEvent); ok {
//			fmt.Println(tick.Symbol, tick.Bid, tick.Ask)
//		}
//	}
type Stream struct{ *streamData }

// streamData is behind a pointer of its own for the same reason as [shared].
type streamData struct {
	core   *core
	clocks clocks
	// How many attempts to reconnect were made since something was last received. Only run uses it.
	attempts int
	// Counts what arrives, of any kind: a sign of life.
	heard atomic.Uint64
	// live ends when the stream is closed; hard ends the connection itself, a moment later at most.
	live, hard  context.Context
	stop, abort context.CancelFunc
	done        chan struct{}
	// Told when there is something in the outbox.
	queued chan struct{}

	mu    sync.Mutex
	state StreamState
	// The route of the current connection; nil at the base URL.
	route *route
	// The current connection does not serve every account subscribed: another one has to.
	misplaced bool
	// Counts the connections, from the loss of the last one.
	connection uint64
	// Closed at the next tick or change of state, for whoever waits for one; nil when nobody does.
	changed chan struct{}
	// In the order they were first made.
	subscriptions []*channel
	outbox        [][]byte
	// By symbol.
	prices    map[string]*price
	consumers []*consumer
	// What was reported before anybody asked for it.
	backlog []StreamEvent
	keeping bool
	over    bool
}

// price is what was seen of a symbol: the last tick of each account, and which of them is the newest.
type price struct {
	byAccount map[string]seen
	newest    seen
}

// seen is a tick, with its number among those of the symbol and that of the connection it came on.
type seen struct {
	tick               TickEvent
	number, connection uint64
}

// consumer is the queue of one Events call.
type consumer struct {
	events []StreamEvent
	ready  chan struct{}
	over   bool
}

func (c *consumer) wake() {
	select {
	case c.ready <- struct{}{}:
	default:
	}
}

const (
	ticks          = "ticks"
	positionEvents = "position_events"
)

// channel is a subscription, as it is sent.
type channel struct {
	Kind      string                  `json:"kind"`
	AccountID string                  `json:"accountId"`
	Symbols   []string                `json:"symbols,omitzero"`
	Events    []PositionLifecycleKind `json:"events,omitzero"`
}

type subscribeFrame struct {
	Type     string    `json:"type"`
	Channels []channel `json:"channels"`
}

// The server refuses a whole message that goes beyond these, or that has an empty symbol or account id in it.
const (
	maxSymbols  = 50  // in a channel
	maxChannels = 100 // in a message
)

// frames encodes the messages that say this about the channels, each within the limits.
func frames(kind string, channels ...channel) ([][]byte, error) {
	var parts []channel
	for _, one := range channels {
		if one.Kind != ticks {
			parts = append(parts, one)
			continue
		}
		for symbols := range slices.Chunk(one.Symbols, maxSymbols) {
			parts = append(parts, channel{Kind: ticks, AccountID: one.AccountID, Symbols: symbols})
		}
	}
	var messages [][]byte
	for some := range slices.Chunk(parts, maxChannels) {
		message, err := marshal(subscribeFrame{kind, some})
		if err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, nil
}

// ── What a caller sees ──

// Events returns everything the stream reports, in order:
//
//	for event := range stream.Events(ctx) {
//		switch event := event.(type) {
//		case *tickerall.TickEvent:
//			fmt.Println(event.Symbol, event.Bid, event.Ask)
//		case *tickerall.PositionCloseEvent:
//			fmt.Println("closed", event.Position.Ticket)
//		}
//	}
//
// The loop ends when ctx ends, or after the last event once the stream is closed. It receives from the moment Events
// is called, not from the start of the loop. The first call, unless its ctx has ended already, also gets what came
// before it, so that subscribing first loses nothing (the latest 4096 events; call Events early if you subscribe to a
// lot).
//
// Every call is a consumer of its own that gets every event. Nothing is ever dropped: a loop slower than the market
// makes its queue grow in memory, without a limit. It never holds up the heartbeats, the other consumers or the
// stream. If only the current price matters, read [Stream.LatestTick] instead. Range over it once, and do not leave
// one unread: its queue grows until ctx or the stream ends.
//
// The body of the loop runs on your goroutine, one event at a time: a panic in it is yours, as in any loop. If it
// starts goroutines, these run in any order: an older price may then be handled after a newer one. Hand the events
// to one goroutine per account or symbol when the order matters. The events are shared between consumers: do not
// change them.
func (s *Stream) Events(ctx context.Context) iter.Seq[StreamEvent] {
	if ctx.Err() != nil {
		// What came before stays for a call that reads it.
		return func(func(StreamEvent) bool) {}
	}
	c := &consumer{ready: make(chan struct{}, 1)}
	s.mu.Lock()
	c.events, s.backlog, s.keeping = s.backlog, nil, false
	if c.over = s.over; !c.over {
		s.consumers = append(s.consumers, c)
	}
	s.mu.Unlock()
	leave := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		c.events, c.over = nil, true
		s.consumers = slices.DeleteFunc(s.consumers, func(other *consumer) bool { return other == c })
	}
	// Also when it is never ranged over.
	unwatch := context.AfterFunc(ctx, leave)
	return func(yield func(StreamEvent) bool) {
		defer leave()
		defer unwatch()
		for {
			s.mu.Lock()
			events, over := c.events, c.over
			c.events = nil
			s.mu.Unlock()
			for i, event := range events {
				// A long queue is freed as it is read.
				events[i] = nil
				if ctx.Err() != nil || !yield(event) {
					return
				}
			}
			if len(events) > 0 {
				continue
			}
			if over {
				return
			}
			select {
			case <-c.ready:
			case <-ctx.Done():
				return
			}
		}
	}
}

// State returns the current connection state. [StreamStateOpen] means live; [StreamStateReconnecting] means that the
// SDK is silently re-establishing the link (idle apps need do nothing).
func (s *Stream) State() StreamState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// IsConnected is true only when the stream is live and ready to receive.
func (s *Stream) IsConnected() bool { return s.State() == StreamStateOpen }

// String names the stream and its state.
func (s *Stream) String() string { return "tickerall.Stream(" + string(s.State()) + ")" }

// Format writes what [Stream.String] returns, whatever the verb.
func (s *Stream) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, s.String()) }

// WaitUntilConnected waits until the stream is live. It returns at once if it already is, and fails with a
// [*StreamError] of code [StreamTimeout] after the timeout ([WithTimeout], 30 s by default) or [StreamClosed] once it
// is closed. Handy to gate logic on a confirmed connection without polling.
func (s *Stream) WaitUntilConnected(ctx context.Context, opts ...CallOption) error {
	return s.wait(ctx, opts, defaultWaitConnected, "WaitUntilConnected: timed out after %s", func() bool {
		return s.state == StreamStateOpen
	})
}

// LatestTick returns the most recent tick seen for a symbol; false if none has arrived yet.
//
// Updated in real time from the stream, so this is a memory read with no network. You must have subscribed to the
// symbol's ticks. With the symbol streamed on several accounts it is the latest of any of them.
//
// It is the last tick SEEN, however old: it stays through an outage, until you unsubscribe. Before you trade on it, check
// [Stream.IsConnected], the tick's Timestamp and its Stale flag (true = a last-known quote, e.g. of a closed market).
func (s *Stream) LatestTick(symbol string) (TickEvent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if known := s.prices[symbol]; known != nil {
		return known.newest.tick, true
	}
	return TickEvent{}, false
}

// WaitForTick returns the latest tick for a symbol, waiting for the first one to arrive ([WithTimeout], 5 s by
// default).
//
// With an AccountID it is the latest tick of that account, and the symbol is subscribed first (a no-op if already
// subscribed): handy for a one-shot "what's the price now?" read. Without one it is the latest of any account. Fails with
// a [*StreamError] of code [StreamTimeout] if no tick arrives in time (e.g. a closed market with no last-known price).
//
// Once a tick was seen on the current connection it returns at once. A tick from before an outage does not count: it then
// waits for a new one. The first tick can be a last-known quote: check Timestamp and Stale before you trade on it.
func (s *Stream) WaitForTick(ctx context.Context, symbol string, params WaitForTickParams, opts ...CallOption) (TickEvent, error) {
	var tick TickEvent
	// s.mu is held.
	arrived := func() bool {
		known := s.prices[symbol]
		if known == nil {
			return false
		}
		last := known.newest
		if params.AccountID != "" {
			last = known.byAccount[params.AccountID]
		}
		tick = last.tick
		return last.number > 0 && last.connection == s.connection
	}
	if params.AccountID != "" {
		s.mu.Lock()
		known := s.find(ticks, params.AccountID)
		subscribed := known != nil && slices.Contains(known.Symbols, symbol)
		s.mu.Unlock()
		if !subscribed {
			if err := s.SubscribeTicks(params.AccountID, symbol); err != nil {
				return TickEvent{}, err
			}
		}
	}
	err := s.wait(ctx, opts, defaultWaitTick,
		"No tick for '"+strings.ReplaceAll(symbol, "%", "%%")+"' within %s (no recent tick: the market may be closed).",
		arrived)
	if err != nil {
		return TickEvent{}, err
	}
	return tick, nil
}

// wait blocks until ready says so; ready runs with s.mu held.
func (s *Stream) wait(ctx context.Context, opts []CallOption, usual time.Duration, late string, ready func() bool) error {
	var options callConfig
	for _, option := range opts {
		if !isNil(option) {
			option.applyCall(&options)
		}
	}
	timeout := usual
	if options.timeout != nil {
		timeout = *options.timeout
		if err := checkDuration("a timeout", timeout); err != nil {
			return err
		}
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		s.mu.Lock()
		if ready() {
			s.mu.Unlock()
			return nil
		}
		if s.state == StreamStateClosed {
			s.mu.Unlock()
			return &StreamError{Code: StreamClosed, Message: "Stream is closed"}
		}
		if s.changed == nil {
			s.changed = make(chan struct{})
		}
		changed := s.changed
		s.mu.Unlock()
		select {
		case <-changed:
		case <-ctx.Done():
			return stopped(ctx, false)
		case <-timer.C:
			return &StreamError{Code: StreamTimeout, Message: fmt.Sprintf(late, millis(timeout))}
		}
	}
}

// SubscribeTicks streams live prices of symbols on an account, as [*TickEvent]. Symbols add up over calls.
//
// Like every subscription it returns at once and is restored after an outage; it fails only with an [ArgumentError]:
// no symbol, a blank one, or an account id that is not usable. On a closed stream it does nothing.
//
// A refusal by the server arrives as a [*StreamErrorEvent], also after an outage: nothing arrives for it then.
func (s *Stream) SubscribeTicks(accountID string, symbols ...string) error {
	wanted := channel{Kind: ticks, AccountID: accountID, Symbols: symbols}
	return s.change("subscribe", wanted, func() {
		current := s.find(ticks, accountID)
		if current == nil {
			current = &channel{Kind: ticks, AccountID: accountID}
			s.subscriptions = append(s.subscriptions, current)
		}
		known := make(map[string]bool, len(current.Symbols))
		for _, symbol := range current.Symbols {
			known[symbol] = true
		}
		for _, symbol := range symbols {
			if !known[symbol] {
				known[symbol] = true
				current.Symbols = append(current.Symbols, symbol)
			}
		}
	})
}

// UnsubscribeTicks stops the prices of these symbols, and forgets the last ones of this account.
func (s *Stream) UnsubscribeTicks(accountID string, symbols ...string) error {
	unwanted := channel{Kind: ticks, AccountID: accountID, Symbols: symbols}
	return s.change("unsubscribe", unwanted, func() {
		for _, symbol := range symbols {
			s.dropPrice(symbol, accountID)
		}
		current := s.find(ticks, accountID)
		if current == nil {
			return
		}
		gone := make(map[string]bool, len(symbols))
		for _, symbol := range symbols {
			gone[symbol] = true
		}
		current.Symbols = slices.DeleteFunc(current.Symbols, func(symbol string) bool { return gone[symbol] })
		if len(current.Symbols) == 0 {
			s.forget(ticks, accountID)
		}
	})
}

// SubscribePositions streams the account's positions, as [*PositionEvent]: opened, closed and every change, profit
// moves included.
func (s *Stream) SubscribePositions(accountID string) error {
	return s.subscribe(channel{Kind: "positions", AccountID: accountID})
}

// SubscribeAccount streams the account's group and balance, as [*AccountEvent], on every balance change (deposits and
// withdrawals included).
func (s *Stream) SubscribeAccount(accountID string) error {
	return s.subscribe(channel{Kind: "account", AccountID: accountID})
}

// SubscribeOrders streams the account's resting pending orders (limit / stop), as [*OrderEvent].
//
// On subscribe and on every change the server pushes the FULL current pending book: replace your list each time (it's a
// snapshot, not a delta). An empty list means nothing is resting.
func (s *Stream) SubscribeOrders(accountID string) error {
	return s.subscribe(channel{Kind: "orders", AccountID: accountID})
}

// SubscribePositionEvents streams position lifecycle events only, as [PositionLifecycleEvent]: open, close (full or
// partial) and modify (a stop-loss / take-profit change), never a profit tick.
//
// kinds narrows them (none = all three). Nothing is sent on subscribe and nothing is replayed on reconnect: read the
// open positions with [AccountsService.Get] first. Subscribing again replaces the kinds.
func (s *Stream) SubscribePositionEvents(accountID string, kinds ...PositionLifecycleKind) error {
	wanted := channel{Kind: positionEvents, AccountID: accountID}
	if len(kinds) > 0 {
		wanted.Events = slices.Clone(kinds)
	}
	return s.subscribe(wanted)
}

// UnsubscribePositionEvents stops the position lifecycle events of an account.
func (s *Stream) UnsubscribePositionEvents(accountID string) error {
	return s.change("unsubscribe", channel{Kind: positionEvents, AccountID: accountID}, func() {
		s.forget(positionEvents, accountID)
	})
}

// Close closes the stream for good and waits for the closing handshake (5 seconds at most). The loops over its events
// get what is left and end. Closing it again does nothing.
func (s *Stream) Close() {
	s.setState(StreamStateClosed)
	s.stop()
	<-s.done
}

// ── Subscriptions ──

// find returns the subscription of this kind on an account, or nil. s.mu is held.
func (s *Stream) find(kind, accountID string) *channel {
	for _, current := range s.subscriptions {
		if current.Kind == kind && current.AccountID == accountID {
			return current
		}
	}
	return nil
}

// forget drops a subscription. s.mu is held.
func (s *Stream) forget(kind, accountID string) {
	s.subscriptions = slices.DeleteFunc(s.subscriptions, func(current *channel) bool {
		return current.Kind == kind && current.AccountID == accountID
	})
}

func (s *Stream) subscribe(wanted channel) error {
	return s.change("subscribe", wanted, func() {
		if current := s.find(wanted.Kind, wanted.AccountID); current != nil {
			*current = wanted
		} else {
			s.subscriptions = append(s.subscriptions, &wanted)
		}
	})
}

// change records what a reconnect restores, and sends the messages when the stream is live. What the server would
// refuse is refused here, and not recorded: it would take the other subscriptions down with it after a reconnect.
func (s *Stream) change(kind string, wanted channel, record func()) error {
	if !usableID(strings.TrimSpace(wanted.AccountID)) {
		return argumentErrorf("%q is not an id", wanted.AccountID)
	}
	if wanted.Kind == ticks {
		if len(wanted.Symbols) == 0 {
			return argumentErrorf("there is no symbol to %s", kind)
		}
		if slices.ContainsFunc(wanted.Symbols, func(symbol string) bool { return strings.TrimSpace(symbol) == "" }) {
			return argumentErrorf("a symbol to %s is blank", kind)
		}
	}
	messages, err := frames(kind, wanted)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record()
	if s.state != StreamStateOpen {
		return nil
	}
	if kind == "subscribe" && s.route != nil && !s.core.direct.serves(s.route, wanted.AccountID) {
		// Sent on the next connection, with all the others.
		s.misplaced = true
	} else {
		s.outbox = append(s.outbox, messages...)
	}
	s.nudge()
	return nil
}

// nudge has the connection look at what changed.
func (s *Stream) nudge() {
	select {
	case s.queued <- struct{}{}:
	default:
	}
}

// accountIDs returns the accounts that are subscribed. s.mu is held.
func (s *Stream) accountIDs() []string {
	ids := make(map[string]bool)
	for _, current := range s.subscriptions {
		ids[current.AccountID] = true
	}
	return slices.Collect(maps.Keys(ids))
}

// ── Prices ──

// setPrice keeps a tick. s.mu is held.
func (s *Stream) setPrice(tick TickEvent) {
	known := s.prices[tick.Symbol]
	if known == nil {
		known = &price{byAccount: make(map[string]seen)}
		s.prices[tick.Symbol] = known
	}
	known.newest = seen{tick: tick, number: known.newest.number + 1, connection: s.connection}
	known.byAccount[tick.AccountID] = known.newest
}

// dropPrice forgets the last tick of a symbol on an account. s.mu is held.
func (s *Stream) dropPrice(symbol, accountID string) {
	known := s.prices[symbol]
	if known == nil {
		return
	}
	delete(known.byAccount, accountID)
	if len(known.byAccount) == 0 {
		delete(s.prices, symbol)
		return
	}
	known.newest = seen{}
	for _, last := range known.byAccount {
		if last.number > known.newest.number {
			known.newest = last
		}
	}
}

// ── Reporting ──

// tell wakes whoever waits. s.mu is held.
func (s *Stream) tell() {
	if s.changed != nil {
		close(s.changed)
		s.changed = nil
	}
}

// setState changes the state; closed is final.
func (s *Stream) setState(next StreamState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != StreamStateClosed && s.state != next {
		s.state = next
		if next == StreamStateReconnecting {
			s.connection++
		}
		s.tell()
	}
}

func (s *Stream) emit(event StreamEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == StreamStateClosed {
		// Only the last word.
		if _, last := event.(*StreamCloseEvent); !last {
			return
		}
	}
	if tick, ok := event.(*TickEvent); ok {
		// First, so that a consumer that reads LatestTick sees this tick or a newer one.
		s.setPrice(*tick)
		s.tell()
	}
	if s.keeping {
		if len(s.backlog) == maxBacklog {
			s.backlog[0] = nil
			s.backlog = s.backlog[1:]
		}
		s.backlog = append(s.backlog, event)
	}
	for _, c := range s.consumers {
		c.events = append(c.events, event)
		c.wake()
	}
}

func (s *Stream) report(message string, cause error) {
	s.emit(&StreamErrorEvent{Message: message, Err: cause})
}

// finish ends the loops over the events, once they have read what is left.
func (s *Stream) finish() {
	s.setState(StreamStateClosed)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.over = true
	for _, c := range s.consumers {
		c.over = true
		c.wake()
	}
	s.consumers = nil
}

// ── The connection ──

// connect opens a connection, within the deadline: at the direct endpoint when that serves every account subscribed, and
// at the base URL when it does not, or does not open.
func (s *Stream) connect(ctx context.Context, until deadline) (*socket, error) {
	s.mu.Lock()
	accountIDs := s.accountIDs()
	s.mu.Unlock()
	route := s.core.direct.forStream(ctx, until.half(ctx), accountIDs...)
	if route != nil {
		// Half of the time: the base URL has to have some left.
		conn, err := s.dial(ctx, deadline{at: until.half(ctx), timeout: until.timeout}, route)
		if err == nil {
			s.use(route)
			return conn, nil
		}
		if !errors.Is(ctx.Err(), context.Canceled) {
			s.core.direct.leave(route)
		}
		if ctx.Err() != nil {
			return nil, err
		}
	}
	s.use(nil)
	return s.dial(ctx, until, nil)
}

// socket is an open connection.
type socket struct {
	*websocket.Conn
	// raw is what it runs on. Closing that is the only way out of a closing handshake that began in the middle of a
	// message whose rest never comes: the library waits for it without a limit.
	raw io.Closer
}

// opener notes the connection that a handshake opens.
type opener struct {
	next http.RoundTripper
	raw  io.Closer
}

func (o *opener) RoundTrip(request *http.Request) (*http.Response, error) {
	next := o.next
	if next == nil {
		next = http.DefaultTransport
	}
	response, err := next.RoundTrip(request)
	if err == nil && response.StatusCode == http.StatusSwitchingProtocols {
		o.raw = response.Body
	}
	return response, err
}

// use notes the route of the next connection.
func (s *Stream) use(route *route) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.route = route
}

// dial opens a connection at a direct endpoint, or at the base URL when route is nil.
func (s *Stream) dial(ctx context.Context, until deadline, route *route) (*socket, error) {
	address, header := s.core.streamURL, s.core.header
	secrets := secretsOf(header)
	if route != nil {
		// A direct stream sends nothing but its grant, in the address.
		grant := route.grant.Expose()
		address, header = route.wsBase+"/v1/stream?grant="+escape(grant), s.core.bare
		secrets = []string{escape(grant), grant}
	}
	header = header.Clone()
	// These are the handshake's own.
	maps.DeleteFunc(header, func(name string, _ []string) bool { return strings.HasPrefix(name, "Sec-Websocket-") })
	timed, cancel := context.WithDeadlineCause(ctx, until.at, errTimeout)
	defer cancel()
	client := *s.core.transport.client
	opened := &opener{next: client.Transport}
	client.Transport = opened
	conn, response, err := websocket.Dial(timed, address, &websocket.DialOptions{
		HTTPClient: &client,
		HTTPHeader: header,
		Host:       header.Get("Host"),
		OnPingReceived: func(context.Context, []byte) bool {
			s.heard.Add(1)
			return true
		},
		OnPongReceived: func(context.Context, []byte) { s.heard.Add(1) },
	})
	if err == nil {
		conn.SetReadLimit(maxMessage)
		return &socket{conn, opened.raw}, nil
	}
	if ctx.Err() != nil {
		return nil, stopped(ctx, false)
	}
	failed := &StreamError{Code: StreamConnectFailed}
	switch {
	case response != nil && response.StatusCode != http.StatusSwitchingProtocols:
		failed.Status = response.StatusCode
		failed.Message = fmt.Sprintf("Unexpected server response: %d", response.StatusCode)
	case errors.Is(context.Cause(timed), errTimeout):
		failed.Message = "The stream did not open within " + millis(until.timeout)
	default:
		failed.Message, failed.cause = describe(err, secrets)
	}
	return nil, failed
}

// run serves one connection after the other until the stream is closed.
func (s *Stream) run(conn *socket) {
	// A closed stream lets go of its connection soon, even when it is stuck.
	limited := make(chan struct{})
	defer close(limited)
	context.AfterFunc(s.live, func() {
		timer := time.NewTimer(closingTime)
		defer timer.Stop()
		select {
		case <-timer.C:
			s.abort()
		case <-limited:
		}
	})
	var back *recovery
	defer func() { back.end() }()
	for {
		closed := s.serve(conn, back)
		// First, so that nobody told of the close still reads open.
		s.setState(StreamStateReconnecting)
		if closed == nil {
			// Only to another address: nothing was lost, so nobody has to log in again.
			s.emit(&StreamCloseEvent{Code: codeMoved})
			if conn = s.redial(1); conn != nil {
				if back == nil {
					back = new(recovery)
				}
				continue
			}
		} else {
			s.emit(closed)
		}
		back.end()
		if conn = s.reconnect(); conn == nil {
			return
		}
		// TickerAll may have restarted: an account has to be live again before its subscriptions are. The first
		// connection has none to restore.
		back = s.newRecovery()
	}
}

// recovery is the re-arm of the kept sessions after an outage. It goes on when the stream moves to another address.
type recovery struct {
	// The accounts whose login has not ended yet. The others have theirs in ended.
	waiting map[string]bool
	ended   <-chan string
	stop    context.CancelFunc
}

func (s *Stream) newRecovery() *recovery {
	ctx, stop := context.WithCancel(s.live)
	// Nothing waits for these logins to end: they run the caller's OnRearm, which may close the stream.
	waiting, ended := s.core.rearmAll(ctx)
	return &recovery{waiting: waiting, ended: ended, stop: stop}
}

func (r *recovery) end() {
	if r != nil && r.stop != nil {
		r.stop()
	}
}

// serve runs one connection until it ends, and returns how it ended; nil when the stream has to move to another address.
// Nothing of it is left then. back tells what to restore; nil on the first connection.
func (s *Stream) serve(conn *socket, back *recovery) *StreamCloseEvent {
	s.mu.Lock()
	if s.state != StreamStateClosed {
		s.state = StreamStateOpen
		s.tell()
	}
	if back != nil {
		// Whatever was asked for before is restored below.
		s.outbox = nil
	}
	// Something may have been subscribed while the connection was being made.
	s.misplaced = s.route != nil && !s.core.direct.serves(s.route, s.accountIDs()...)
	misplaced, route := s.misplaced, s.route
	s.mu.Unlock()

	var work sync.WaitGroup
	defer func() {
		_ = conn.CloseNow()
		work.Wait()
	}()
	defer context.AfterFunc(s.hard, func() { _ = conn.raw.Close() })()
	if misplaced {
		return nil
	}
	before := s.heard.Load()
	defer func() {
		if s.heard.Load() != before {
			s.attempts = 0
		}
	}()
	ended := make(chan *StreamCloseEvent, 1)
	work.Go(func() { ended <- s.read(conn, route) })

	// An account is subscribed again once its own login has ended, so that a slow one holds up no other.
	var loggedIn <-chan string
	var batch <-chan time.Time
	var last time.Time
	ready := make(map[string]bool)
	restore := func(due func(accountID string) bool) {
		last = time.Now()
		s.resubscribe(conn, due)
		if len(back.waiting) == 0 {
			s.emit(new(StreamOpenEvent))
		}
	}
	if back != nil {
		loggedIn = back.ended
		restore(func(accountID string) bool { return !back.waiting[accountID] })
	}

	beat := time.NewTicker(s.clocks.heartbeat)
	defer beat.Stop()
	// Not due before it is set.
	silence := time.NewTimer(time.Hour)
	defer silence.Stop()
	silence.Stop()
	var heard uint64
	for {
		select {
		case <-s.live.Done():
			s.flush(conn)
			return s.hangUp(conn, ended)
		case closed := <-ended:
			if route != nil && (closed.Code == codeBadGrant || closed.Code == codeWrongEndpoint) {
				s.core.direct.leave(route)
			}
			return closed
		case <-s.queued:
			s.mu.Lock()
			misplaced := s.misplaced
			s.mu.Unlock()
			if misplaced {
				return nil
			}
			s.flush(conn)
		case <-beat.C:
			// Whatever arrives from now on shows that the connection lives, not only a pong.
			heard = s.heard.Load()
			silence.Reset(s.clocks.heartbeatTimeout)
			s.write(conn, []byte(`{"type":"ping"}`))
			work.Go(func() {
				ctx, cancel := context.WithTimeout(s.hard, s.clocks.heartbeatTimeout)
				defer cancel()
				_ = conn.Ping(ctx)
			})
		case <-silence.C:
			if s.heard.Load() == heard {
				return &StreamCloseEvent{Code: codeLost}
			}
		case accountID := <-loggedIn:
			delete(back.waiting, accountID)
			ready[accountID] = true
			if batch == nil {
				batch = time.After(time.Until(last.Add(batchPause)))
			}
		case <-batch:
			batch = nil
			restore(func(accountID string) bool { return ready[accountID] })
			clear(ready)
		}
	}
}

// read handles what arrives until the connection ends.
func (s *Stream) read(conn *socket, route *route) *StreamCloseEvent {
	for first := true; ; first = false {
		_, frame, err := conn.Read(s.hard)
		if err == nil {
			s.heard.Add(1)
			if first && route != nil {
				s.core.direct.works(route)
			}
			s.receive(frame)
			continue
		}
		var closed websocket.CloseError
		if errors.As(err, &closed) {
			return closeEvent(closed)
		}
		if !merelyLost(err) {
			message, cause := describe(err, nil)
			s.report(message, &StreamError{Code: StreamClosed, Message: message, cause: cause})
		}
		return &StreamCloseEvent{Code: codeLost}
	}
}

func closeEvent(closed websocket.CloseError) *StreamCloseEvent {
	return &StreamCloseEvent{Code: int(closed.Code), Reason: closed.Reason}
}

// merelyLost: the connection is gone, which the close event says. Anything else is worth a report.
func merelyLost(err error) bool {
	var network net.Error
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) ||
		errors.Is(err, context.Canceled) || errors.As(err, &network)
}

// hangUp is the closing handshake the caller asked for.
func (s *Stream) hangUp(conn *socket, ended <-chan *StreamCloseEvent) *StreamCloseEvent {
	s.setState(StreamStateClosed)
	err := conn.Close(websocket.StatusNoStatusRcvd, "")
	var closed websocket.CloseError
	switch {
	case errors.As(err, &closed):
		return closeEvent(closed)
	case err == nil:
		return &StreamCloseEvent{Code: codeNoCode}
	}
	return <-ended
}

// reconnect dials until it works, with growing pauses. It returns nil once the stream is closed.
func (s *Stream) reconnect() *socket {
	for {
		s.attempts++
		pause := s.clocks.backoff[min(s.attempts, len(s.clocks.backoff))-1]
		if !sleep(s.live, pause+rand.N(min(pause, time.Second))) {
			return nil
		}
		if conn := s.redial(s.attempts); conn != nil || s.live.Err() != nil {
			return conn
		}
	}
}

// redial tries once, and reports how it goes.
func (s *Stream) redial(attempt int) *socket {
	s.emit(&StreamReconnectEvent{Attempt: attempt})
	conn, err := s.connect(s.live, after(s.core.timeout))
	if err == nil {
		return conn
	}
	if s.live.Err() != nil {
		return nil
	}
	message := err.Error()
	var failed *StreamError
	if errors.As(err, &failed) {
		message = failed.Message
	}
	s.report(message, err)
	s.emit(&StreamCloseEvent{Code: codeLost})
	s.report("Reconnect failed", err)
	return nil
}

// flush writes what was asked for.
func (s *Stream) flush(conn *socket) {
	s.mu.Lock()
	frames := s.outbox
	s.outbox = nil
	s.mu.Unlock()
	for _, frame := range frames {
		if !s.write(conn, frame) {
			return
		}
	}
}

// write sends a frame. A failure is reported, and the reader ends the connection.
func (s *Stream) write(conn *socket, frame []byte) bool {
	ctx, cancel := context.WithTimeout(s.hard, s.clocks.heartbeatTimeout)
	defer cancel()
	err := conn.Write(ctx, websocket.MessageText, frame)
	if err != nil {
		message, cause := describe(err, nil)
		s.report("Failed to send frame", &StreamError{Code: StreamClosed, Message: message, cause: cause})
	}
	return err == nil
}

// resubscribe sends the subscriptions of the accounts that are due.
func (s *Stream) resubscribe(conn *socket, due func(accountID string) bool) {
	var most, events []channel
	s.mu.Lock()
	for _, current := range s.subscriptions {
		if !due(current.AccountID) {
			continue
		}
		one := *current
		one.Symbols = slices.Clone(one.Symbols)
		if one.Kind == positionEvents {
			// In messages of their own: a server that does not know the channel refuses the whole message it is in.
			events = append(events, one)
		} else {
			most = append(most, one)
		}
	}
	s.mu.Unlock()
	for _, channels := range [...][]channel{most, events} {
		// All of it was encoded before, when it was asked for.
		messages, _ := frames("subscribe", channels...)
		for _, message := range messages {
			if !s.write(conn, message) {
				return
			}
		}
	}
}

// receive reports a frame of the server.
func (s *Stream) receive(frame []byte) {
	value, err := parseJSON(frame)
	if err != nil || value == nil {
		// Not what it says: it may be anything.
		s.report("Failed to parse server frame", nil)
		return
	}
	fields, ok := value.(map[string]any)
	if !ok {
		return
	}
	switch fields["type"] {
	case "tick":
		// The numbering counts only as numbers; anything else is no numbering.
		for _, name := range [...]string{"seq", "seqEpoch", "ts"} {
			if _, ok := asFloat(fields[name]); !ok || isText(fields[name]) {
				delete(fields, name)
			}
		}
		emitted(s, new(TickEvent), fields)
	case "position_update":
		event := new(PositionEvent)
		phase := PositionEventTypePositionUpdated
		switch fields["event"] {
		case "opened":
			phase = PositionEventTypePositionOpened
		case "closed":
			phase = PositionEventTypePositionClosed
		}
		fields["event"] = string(phase)
		emitted(s, event, fields)
	case "position_event":
		switch PositionLifecycleKind(textField(value, "event")) {
		case PositionLifecycleKindOpen:
			emitted(s, new(PositionOpenEvent), fields)
		case PositionLifecycleKindClose:
			emitted(s, new(PositionCloseEvent), fields)
		case PositionLifecycleKindModify:
			emitted(s, new(PositionModifyEvent), fields)
		default:
			emitted(s, new(PositionOtherEvent), fields)
		}
	case "order_update":
		emitted(s, new(OrderEvent), fields)
	case "account_update":
		emitted(s, new(AccountEvent), fields)
	case "event":
		emitted(s, new(SystemEvent), fields["event"])
	case "subscribed":
		rejected, _ := fields["rejected"].([]any)
		var list []string
		for _, row := range rejected {
			if !s.elsewhere(row) {
				list = append(list, textField(row, "code")+" ("+textField(row, "reason")+")")
			}
		}
		if len(list) > 0 {
			s.report("Subscribe rejected: "+strings.Join(list, ", "), nil)
		}
	case "error":
		s.report(textField(value, "code")+": "+textField(value, "message"), nil)
	}
}

// elsewhere tells whether a rejected subscription says that the direct endpoint does not hold its account. Another
// connection serves that then. At the base URL it is an answer like any other.
func (s *Stream) elsewhere(rejected any) bool {
	fields, _ := rejected.(map[string]any)
	code, accountID := textField(rejected, "code"), textField(fields["channel"], "accountId")
	if code != "FORBIDDEN" && code != "NOT_HOT" || accountID == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.route == nil {
		return false
	}
	s.core.direct.without(s.route, accountID)
	s.misplaced = true
	s.nudge()
	return true
}

// emitted reads an event and reports it.
func emitted[T any, P interface {
	*T
	StreamEvent
}](s *Stream, event P, value any) {
	read(reflect.ValueOf(event).Elem(), value)
	s.emit(event)
}

func isText(value any) bool {
	_, ok := value.(string)
	return ok
}
