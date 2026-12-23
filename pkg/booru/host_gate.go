package booru

import (
	"context"
	"sync"
	"time"
)

// hostGate spaces requests to one site. Searches start at most once per
// interval. Tag suggestions and tag type lookups yield: they wait until the
// interval has passed since any other request, but a search never waits for
// them. A site can so get two requests in one interval, not more on average.
type hostGate struct {
	busy     chan struct{} // one search at a time
	yielding chan struct{} // one suggestion or tag type lookup at a time

	mu          sync.Mutex
	lastSearch  time.Time
	lastRequest time.Time
	retryUntil  time.Time
}

func newHostGate() *hostGate {
	return &hostGate{busy: make(chan struct{}, 1), yielding: make(chan struct{}, 1)}
}

type yieldKey struct{}

// YieldToSearches marks requests that must not hold up a search on the same
// site.
func YieldToSearches(ctx context.Context) context.Context {
	return context.WithValue(ctx, yieldKey{}, true)
}

// yieldsToSearches is false for e621 and e926, whose rules ask for one request
// per second overall: everything shares one queue there.
func yieldsToSearches(ctx context.Context, source Source) bool {
	return ctx.Value(yieldKey{}) != nil && source.Engine != "e621"
}

func (g *hostGate) pause(d time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if until := time.Now().Add(d); until.After(g.retryUntil) {
		g.retryUntil = until
	}
}

// start records a request, or returns how long to wait first.
func (g *hostGate) start(interval time.Duration, yielding bool) (time.Duration, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	if remaining := g.retryUntil.Sub(now); remaining > 0 {
		return 0, &Error{Code: "rate-limited", Message: "Provider requested a pause before retrying.", RetryAfter: int(remaining.Seconds()) + 1}
	}
	last := g.lastSearch
	if yielding {
		last = g.lastRequest
	}
	if wait := last.Add(interval).Sub(now); wait > 0 {
		return wait, nil
	}
	g.lastRequest = now
	if !yielding {
		g.lastSearch = now
	}
	return 0, nil
}

// enter waits for the request's turn and a slot among all sites. The caller must release it.
func (g *hostGate) enter(ctx context.Context, interval time.Duration, slots chan struct{}, yielding bool) (func(), error) {
	queue := g.busy
	if yielding {
		queue = g.yielding
	}
	select {
	case queue <- struct{}{}:
	case <-ctx.Done():
		return nil, requestError(ctx)
	}
	entered := false
	defer func() {
		if !entered {
			<-queue
		}
	}()
	for {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return nil, requestError(ctx)
		}
		wait, err := g.start(interval, yielding)
		if err == nil && wait <= 0 {
			entered = true
			return func() { <-slots; <-queue }, nil
		}
		<-slots
		if err != nil {
			return nil, err
		}
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return nil, requestError(ctx)
		}
	}
}
