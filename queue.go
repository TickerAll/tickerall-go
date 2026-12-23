package tickerall

import (
	"context"
	"sync"
	"time"
)

// Bounded on purpose: a queued trade that finally fires minutes late is rarely what was wanted.
const defaultQueueMax = 60 * time.Second

var replayDelays = [...]time.Duration{
	500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second,
}

// line lets one queued call run at a time, in the order they came.
type line struct {
	mu   sync.Mutex
	busy bool
	// One channel per waiting call, closed when it is its turn.
	waiting []chan struct{}
}

// enter takes a place at once and waits for the turn. It returns the end of ctx when that comes first, and the
// place is then free again.
func (l *line) enter(ctx context.Context) error {
	l.mu.Lock()
	if !l.busy {
		l.busy = true
		l.mu.Unlock()
		return nil
	}
	turn := make(chan struct{})
	l.waiting = append(l.waiting, turn)
	l.mu.Unlock()
	select {
	case <-turn:
		return nil
	case <-ctx.Done():
	}
	l.mu.Lock()
	for i, other := range l.waiting {
		if other == turn {
			l.waiting = append(l.waiting[:i], l.waiting[i+1:]...)
			l.mu.Unlock()
			return ctx.Err()
		}
	}
	l.mu.Unlock()
	// The turn came at the same moment: hand it on.
	l.leave()
	return ctx.Err()
}

func (l *line) leave() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.waiting) == 0 {
		l.busy = false
		return
	}
	close(l.waiting[0])
	l.waiting = l.waiting[1:]
}

// queued waits for its turn, then retries transient failures until success or the end of its time.
func (c *core) queued(ctx context.Context, req *request, timeout, limit time.Duration) (*answer, error) {
	end := time.Now().Add(limit)
	expired := func() error {
		return &APIError{
			Code:    CodeQueueTimeout,
			Message: "The call was not sent: the queued calls before it took all of its " + millis(limit),
		}
	}
	waiting, cancel := context.WithDeadline(ctx, end)
	defer cancel()
	if err := c.line.enter(waiting); err != nil {
		if ctx.Err() != nil {
			return nil, stopped(ctx, false)
		}
		return nil, expired()
	}
	defer c.line.leave()
	if !time.Now().Before(end) {
		return nil, expired()
	}
	var unanswered error
	for try := 0; ; try++ {
		if c.isClosed() {
			// Closing ended the call before this one, which made it our turn: nothing is sent any more.
			<-ctx.Done()
			return nil, stopped(ctx, unanswered != nil)
		}
		a, f := c.request(ctx, req, timeout)
		if f == nil {
			return a, nil
		}
		failed, _ := f.err.(*APIError)
		if ctx.Err() != nil {
			unknown := failed != nil && failed.OutcomeUnknown()
			return nil, stopped(ctx, unknown || f.lost != lostNot || unanswered != nil)
		}
		if f.lost != lostNot {
			unanswered = f.err
			// A replay stays on the base URL.
			req.direct = ""
		}
		remaining := time.Until(end)
		if failed == nil || !failed.Transient() || f.lost == lostOnDirect || remaining <= 0 {
			// An answer speaks for its own attempt: "not sent" or "refused" would hide that an earlier one may
			// have run.
			if unanswered != nil && (failed == nil || !failed.OutcomeUnknown()) {
				return nil, unanswered
			}
			return nil, f.err
		}
		wait := replayDelays[min(try, len(replayDelays)-1)]
		// Never sooner than the server's Retry-After.
		if failed.RetryAfterSeconds != nil {
			wait = max(wait, time.Duration(min(*failed.RetryAfterSeconds, 1<<30))*time.Second)
		}
		if !sleep(ctx, min(wait, remaining)) {
			return nil, stopped(ctx, unanswered != nil)
		}
	}
}

// sleep tells whether it slept to the end.
func sleep(ctx context.Context, pause time.Duration) bool {
	timer := time.NewTimer(pause)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}
