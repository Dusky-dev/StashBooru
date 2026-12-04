package api

import (
	"net/http/httptest"
	"testing"
)

func TestMoreLikeThisLimit(t *testing.T) {
	for query, want := range map[string]int{"": defaultMoreLikeThisLimit, "?limit=1": 1, "?limit=48": 48} {
		got, err := moreLikeThisLimit(httptest.NewRequest("GET", "/x"+query, nil))
		if err != nil || got != want {
			t.Fatalf("%q: got %d, %v; want %d", query, got, err, want)
		}
	}
	for _, query := range []string{"?limit=0", "?limit=49", "?limit=x", "?limit=-3"} {
		if _, err := moreLikeThisLimit(httptest.NewRequest("GET", "/x"+query, nil)); err == nil {
			t.Fatalf("%q: expected an error", query)
		}
	}
}
