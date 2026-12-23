package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/stashapp/stash/pkg/booru"
)

func fillFixture(page, limit int) booru.Result {
	posts := make([]booru.Post, 0, limit)
	start := (page - 1) * limit
	for i := start; i < start+limit && i < 400; i++ {
		tags := []booru.Tag{{Name: "safe_tag"}}
		if i%5 == 0 {
			tags = []booru.Tag{{Name: "hidden_tag"}}
		} else if i%7 == 0 {
			tags = []booru.Tag{{Name: "ai_generated"}}
		}
		format := "png"
		if i%3 == 0 {
			format = "webm"
		}
		posts = append(posts, booru.Post{
			ID: strconv.Itoa(i + 1), Format: format, Tags: tags,
		})
	}
	return booru.Result{Page: page, Limit: limit, Posts: posts, HasMore: page*limit < 400}
}

func TestFilledBooruPagesDoNotRepeatBorrowedPosts(t *testing.T) {
	source := booru.Defaults()[0]
	source.BlacklistTags = []string{"hidden_tag"}
	calls := 0
	load := func(_ context.Context, page, limit int) (booru.Result, error) {
		calls++
		if limit != booru.MaxLimit {
			t.Errorf("provider received oversized limit %d", limit)
		}
		return fillFixture(page, limit), nil
	}
	filters := booruPageFilters{hideBlocked: true, media: "images", hideAI: true}
	first, err := fillBooruPage(context.Background(), source, 1, 60, filters, load)
	if err != nil || len(first.Posts) != 60 || !first.HasMore || first.BlacklistedCount == 0 {
		t.Fatalf("first filled page: %+v %v", first, err)
	}
	second, err := fillBooruPage(context.Background(), source, 2, 60, filters, load)
	if err != nil || len(second.Posts) != 60 || !second.HasMore {
		t.Fatalf("second filled page: %+v %v", second, err)
	}
	expected := make([]string, 0, 120)
	for i := 0; i < 400 && len(expected) < 120; i++ {
		if i%5 != 0 && i%7 != 0 && i%3 != 0 {
			expected = append(expected, strconv.Itoa(i+1))
		}
	}
	got := make([]string, 0, 120)
	for _, post := range append(first.Posts, second.Posts...) {
		got = append(got, post.ID)
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("filled pages are not consecutive, unique visible posts: got %v, want %v", got, expected)
	}
	if calls < 4 {
		t.Fatal("filtered page was not filled from subsequent provider pages")
	}
}

func TestFilledBooruPageSize250AndDirectJump(t *testing.T) {
	source := booru.Defaults()[0]
	var pages []int
	load := func(_ context.Context, page, limit int) (booru.Result, error) {
		pages = append(pages, page)
		return fillFixture(page, limit), nil
	}
	first, err := fillBooruPage(context.Background(), source, 1, 250, booruPageFilters{}, load)
	if err != nil || len(first.Posts) != 250 || first.Posts[0].ID != "1" || first.Posts[249].ID != "250" {
		t.Fatalf("250-item page: %+v %v", first, err)
	}
	if !reflect.DeepEqual(pages, []int{1, 2, 3, 4, 5}) {
		t.Fatalf("requested incorrect provider batches: %v", pages)
	}
	pages = nil
	next, err := fillBooruPage(context.Background(), source, 2, 120, booruPageFilters{}, load)
	if err != nil || len(next.Posts) != 120 || next.Posts[0].ID != "121" {
		t.Fatalf("unfiltered direct jump: %+v %v", next, err)
	}
	if !reflect.DeepEqual(pages, []int{3, 4, 5}) {
		t.Fatalf("jump did not use direct provider offset: %v", pages)
	}
}

func TestFilledBooruExhaustedAndValidation(t *testing.T) {
	source := booru.Defaults()[0]
	load := func(_ context.Context, page, limit int) (booru.Result, error) {
		return fillFixture(page, limit), nil
	}
	last, err := fillBooruPage(context.Background(), source, 2, 250, booruPageFilters{}, load)
	if err != nil || len(last.Posts) != 150 || last.HasMore {
		t.Fatalf("last page must be partial with no Next: %+v %v", last, err)
	}
	for _, size := range []int{0, 251} {
		if _, err := fillBooruPage(context.Background(), source, 1, size, booruPageFilters{}, load); err == nil {
			t.Fatalf("accepted invalid display size %d", size)
		}
	}
}

type filledRouteClient struct{ booruBrowserClient }

func (filledRouteClient) Search(_ context.Context, source booru.Source, _ string, page, limit int) (booru.Result, error) {
	out := fillFixture(page, limit)
	out.SourceID = source.ID
	return out, nil
}

func TestBooruFilledRouteAndFilters(t *testing.T) {
	rs := booruBrowserRoutes{configPath: t.TempDir(), client: filledRouteClient{}}
	for _, invalid := range []string{"&limit=251", "&media=unknown", "&ai=yes", "&fill=2", "&fill=1&fill=1"} {
		w := httptest.NewRecorder()
		rs.Search(w, httptest.NewRequest("GET", "/?source=danbooru&q=cat&page=1&limit=60&fill=1"+invalid, nil))
		if w.Code != 400 {
			t.Fatalf("invalid filled request accepted (%s): %d", invalid, w.Code)
		}
	}
	w := httptest.NewRecorder()
	rs.Search(w, httptest.NewRequest("GET", "/?source=danbooru&q=cat&page=1&limit=60&fill=1&media=images&ai=hide", nil))
	if w.Code != 200 {
		t.Fatalf("filled route: %d %s", w.Code, w.Body.String())
	}
	var result booru.Result
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Posts) != 60 || !result.HasMore {
		t.Fatalf("route did not fill filtered posts: %+v", result)
	}
	for _, post := range result.Posts {
		if post.Format != "png" || strings.Contains(strings.ToLower(post.Tags[0].Name), "ai_generated") {
			t.Fatalf("hidden media/AI post leaked: %+v", post)
		}
	}
}

// sparseBooruClient has 100 site pages of 50 posts; every fourth is a video.
type sparseBooruClient struct {
	booruBrowserClient
	pages    []int
	failPage int
}

func (c *sparseBooruClient) result(page, limit int) (booru.Result, error) {
	c.pages = append(c.pages, page)
	if page == c.failPage {
		return booru.Result{}, &booru.Error{Code: "rate-limited", Message: "slow down", RetryAfter: 5}
	}
	result := booru.Result{Page: page, Limit: limit, HasMore: page < 100}
	for i := (page - 1) * limit; i < page*limit; i++ {
		format := "png"
		if i%4 == 0 {
			format = "webm"
		}
		result.Posts = append(result.Posts, booru.Post{ID: strconv.Itoa(i + 1), Format: format})
	}
	return result, nil
}

func (c *sparseBooruClient) Search(_ context.Context, _ booru.Source, _ string, page, limit int) (booru.Result, error) {
	return c.result(page, limit)
}

func (c *sparseBooruClient) AccountFavorites(_ context.Context, _ booru.Source, page, limit int) (booru.Result, error) {
	return c.result(page, limit)
}

func TestDeepFilteredBooruPageContinues(t *testing.T) {
	for name, route := range map[string]func(booruBrowserRoutes) http.HandlerFunc{
		"search":    func(rs booruBrowserRoutes) http.HandlerFunc { return rs.Search },
		"favorites": func(rs booruBrowserRoutes) http.HandlerFunc { return rs.AccountFavorites },
	} {
		t.Run(name, func(t *testing.T) {
			client := &sparseBooruClient{}
			rs := booruBrowserRoutes{configPath: t.TempDir(), client: client, searches: newBooruSearchCache()}
			get := func(params string) (booru.Result, int) {
				t.Helper()
				w := httptest.NewRecorder()
				instance := booru.Defaults()[0].Instance()
				route(rs)(w, httptest.NewRequest("GET", "/?source=danbooru&instance="+url.QueryEscape(instance)+"&fill=1&limit=250&media=images"+params, nil))
				var result booru.Result
				if w.Code == 200 {
					if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
						t.Fatal(err)
					}
				}
				return result, w.Code
			}
			// Page 5 holds kept posts 1001-1250, on site pages 27-34.
			first, code := get("&page=5")
			if code != 200 || first.Scan == nil || first.Scan.Page != 33 || first.Scan.Asked != 32 || !first.HasMore {
				t.Fatalf("first round: %d %+v", code, first.Scan)
			}
			cursor := func(scan *booru.Scan) string { return fmt.Sprintf("&scan=%d.%d", scan.Page, scan.Eligible) }
			second, code := get("&page=5" + cursor(first.Scan))
			if code != 200 || second.Scan != nil || !second.HasMore {
				t.Fatalf("second round: %d %+v", code, second.Scan)
			}
			posts := append(first.Posts, second.Posts...)
			var want, got []string
			for i, kept := 0, 0; kept < 1250; i++ {
				if i%4 != 0 {
					if kept++; kept > 1000 {
						want = append(want, strconv.Itoa(i+1))
					}
				}
			}
			for _, post := range posts {
				got = append(got, post.ID)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("page 5 has %d posts, want %d: %v", len(got), len(want), got)
			}
			if len(client.pages) != 34 || client.pages[33] != 34 {
				t.Fatalf("site pages were read twice: %v", client.pages)
			}
			for _, invalid := range []string{"1.0", "751.0", "33.1601", "33.-1", "33", "33.01", "33.1250"} {
				if _, code := get("&page=5&scan=" + invalid); code != 400 {
					t.Errorf("accepted cursor %s: %d", invalid, code)
				}
			}
		})
	}
}

func TestFilledBooruPageKeepsPostsBeforeAnError(t *testing.T) {
	client := &sparseBooruClient{failPage: 3}
	filters := booruPageFilters{media: "videos"}
	load := func(ctx context.Context, page, limit int) (booru.Result, error) { return client.result(page, limit) }
	source := booru.Defaults()[0]
	got, err := fillBooruPage(context.Background(), source, 1, 60, filters, load)
	if err != nil || len(got.Posts) != 25 || got.Scan == nil || got.Scan.Page != 3 || got.Scan.Eligible != 25 {
		t.Fatalf("posts before the error were lost: %d %+v %v", len(got.Posts), got.Scan, err)
	}
	filters.resume = got.Scan
	if _, err = fillBooruPage(context.Background(), source, 1, 60, filters, load); err == nil {
		t.Fatal("the site's error was hidden")
	}
	client.failPage = 0
	if got, err = fillBooruPage(context.Background(), source, 1, 60, filters, load); err != nil || len(got.Posts) != 35 || got.Scan != nil {
		t.Fatalf("retry did not continue: %d %+v %v", len(got.Posts), got.Scan, err)
	}
}

func TestFilledBooruPageEndsAtLastSitePage(t *testing.T) {
	load := func(_ context.Context, page, limit int) (booru.Result, error) {
		return booru.Result{HasMore: true, Posts: []booru.Post{{ID: strconv.Itoa(page), Format: "png"}}}, nil
	}
	filters := booruPageFilters{media: "videos", resume: &booru.Scan{Page: booru.MaxPage - 1}}
	got, err := fillBooruPage(context.Background(), booru.Defaults()[0], 1, 24, filters, load)
	if err != nil || got.HasMore || got.Scan != nil {
		t.Fatalf("search did not end: %+v %v", got, err)
	}
}
