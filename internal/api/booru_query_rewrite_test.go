package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/stashapp/stash/pkg/booru"
)

// rewriteRouteClient returns posts only for the queries in found and
// records every query it was asked.
type rewriteRouteClient struct {
	booruBrowserClient
	found   map[string]bool
	fail    map[string]bool
	queries *[]string
}

func (c rewriteRouteClient) Search(_ context.Context, source booru.Source, query string, page, limit int) (booru.Result, error) {
	*c.queries = append(*c.queries, query)
	if c.fail[query] {
		return booru.Result{}, &booru.Error{Code: "rate-limited", Message: "slow down"}
	}
	out := booru.Result{SourceID: source.ID, Page: page, Limit: limit, Posts: []booru.Post{}}
	if c.found[query] {
		out.Posts = []booru.Post{{ID: "1", Format: "png", Tags: []booru.Tag{{Name: "safe_tag"}}}}
	}
	return out, nil
}

func searchRewrite(t *testing.T, client rewriteRouteClient, params string) booru.Result {
	t.Helper()
	rs := booruBrowserRoutes{configPath: t.TempDir(), client: client}
	w := httptest.NewRecorder()
	rs.Search(w, httptest.NewRequest("GET", "/?source=danbooru&limit=24&fill=1&"+params, nil))
	if w.Code != 200 {
		t.Fatalf("search %s: %d %s", params, w.Code, w.Body.String())
	}
	var result booru.Result
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestBooruSearchRetriesEmptySpacedQuery(t *testing.T) {
	var queries []string
	client := rewriteRouteClient{found: map[string]bool{"shinomiya_kaguya black_shirt": true}, queries: &queries}
	result := searchRewrite(t, client, "page=1&q="+url.QueryEscape("kaguya shinomiya, black_shirt"))
	want := []string{"kaguya shinomiya, black_shirt", "kaguya_shinomiya black_shirt", "shinomiya_kaguya black_shirt"}
	if !reflect.DeepEqual(queries, want) {
		t.Fatalf("queries = %q, want %q", queries, want)
	}
	if len(result.Posts) != 1 || result.RewrittenQuery != "shinomiya_kaguya black_shirt" ||
		!strings.Contains(result.SearchNotice, "shinomiya_kaguya black_shirt") {
		t.Fatalf("result = %+v", result)
	}
}

func TestBooruSearchRewriteLimits(t *testing.T) {
	for name, tc := range map[string]struct {
		params string
		found  map[string]bool
		fail   map[string]bool
		want   []string
	}{
		"later pages are not retried": {params: "page=2&q=kaguya+shinomiya", want: []string{"kaguya shinomiya"}},
		"opt out":                     {params: "page=1&rewrite=0&q=kaguya+shinomiya", want: []string{"kaguya shinomiya"}},
		"results found":               {params: "page=1&q=kaguya+shinomiya", found: map[string]bool{"kaguya shinomiya": true}, want: []string{"kaguya shinomiya"}},
		"nothing to rewrite":          {params: "page=1&q=kaguya_shinomiya", want: []string{"kaguya_shinomiya"}},
		"stops at an error":           {params: "page=1&q=kaguya+shinomiya", fail: map[string]bool{"kaguya_shinomiya": true}, want: []string{"kaguya shinomiya", "kaguya_shinomiya"}},
		"no match keeps empty result": {params: "page=1&q=kaguya+shinomiya", want: []string{"kaguya shinomiya", "kaguya_shinomiya", "shinomiya_kaguya"}},
	} {
		var queries []string
		client := rewriteRouteClient{found: tc.found, fail: tc.fail, queries: &queries}
		result := searchRewrite(t, client, tc.params)
		if !reflect.DeepEqual(queries, tc.want) {
			t.Errorf("%s: queries = %q, want %q", name, queries, tc.want)
		}
		if tc.found == nil && (result.RewrittenQuery != "" || len(result.Posts) != 0) {
			t.Errorf("%s: unexpected rewrite %+v", name, result)
		}
	}
}

func TestBooruSearchDoesNotRewriteWhenFiltersHidePosts(t *testing.T) {
	var queries []string
	client := rewriteRouteClient{found: map[string]bool{"kaguya shinomiya": true}, queries: &queries}
	// The only post is a PNG; hiding everything but videos empties the page
	// though the provider found something, so the query is not rewritten.
	result := searchRewrite(t, client, "page=1&media=videos&q=kaguya+shinomiya")
	if len(queries) != 1 || result.RewrittenQuery != "" {
		t.Fatalf("queries = %q, result = %+v", queries, result)
	}
}

func TestBooruSearchDoesNotRewriteKeywordSources(t *testing.T) {
	var queries []string
	client := rewriteRouteClient{queries: &queries}
	rs := booruBrowserRoutes{configPath: t.TempDir(), client: client}
	for _, source := range booru.Defaults() {
		if source.SupportsQueryRewrite() {
			continue
		}
		queries = nil
		rs.Search(httptest.NewRecorder(), httptest.NewRequest("GET", "/?source="+source.ID+"&page=1&limit=24&fill=1&q=kaguya+shinomiya", nil))
		if len(queries) > 1 {
			t.Fatalf("%s (%s) rewrote a keyword search: %q", source.ID, source.Engine, queries)
		}
	}
}
