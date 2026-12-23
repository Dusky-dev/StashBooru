package booru

import (
	"context"
	"testing"
	"time"
)

func enterFor(t *testing.T, gate *hostGate, interval time.Duration, yielding bool) time.Duration {
	t.Helper()
	started := time.Now()
	release, err := gate.enter(context.Background(), interval, make(chan struct{}, 4), yielding)
	if err != nil {
		t.Fatal(err)
	}
	release()
	return time.Since(started)
}

func TestSearchNeverWaitsForSuggestions(t *testing.T) {
	const interval = 200 * time.Millisecond
	gate := newHostGate()
	// A suggestion still running holds neither the search's place nor its turn.
	release, err := gate.enter(context.Background(), interval, make(chan struct{}, 4), true)
	if err != nil {
		t.Fatal(err)
	}
	if waited := enterFor(t, gate, interval, false); waited > interval/2 {
		t.Fatalf("search waited %s for a suggestion", waited)
	}
	release()
	// The next suggestion keeps its distance from the search, and so does the
	// next search.
	if waited := enterFor(t, gate, interval, true); waited < interval*3/4 {
		t.Fatalf("suggestion sent %s after a search", waited)
	}
	enterFor(t, gate, interval, false)
	if waited := enterFor(t, gate, interval, false); waited < interval*3/4 {
		t.Fatalf("searches only %s apart", waited)
	}
}

func TestPauseHoldsEverything(t *testing.T) {
	gate := newHostGate()
	gate.pause(time.Minute)
	for _, yielding := range []bool{true, false} {
		if _, err := gate.enter(context.Background(), 0, make(chan struct{}, 4), yielding); err == nil {
			t.Fatal("ignored the site's pause")
		}
	}
}

func TestE621SharesOneQueue(t *testing.T) {
	ctx := YieldToSearches(context.Background())
	if yieldsToSearches(ctx, Source{Engine: "e621"}) || !yieldsToSearches(ctx, Source{Engine: "gelbooru"}) || yieldsToSearches(context.Background(), Source{Engine: "gelbooru"}) {
		t.Fatal("wrong queue")
	}
}
