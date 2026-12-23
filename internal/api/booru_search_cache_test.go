package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stashapp/stash/pkg/booru"
)

type countingBooruClient struct {
	pages []int
	first int
	fail  bool
}

func (c *countingBooruClient) Search(_ context.Context, source booru.Source, _ string, page, limit int) (booru.Result, error) {
	c.pages = append(c.pages, page)
	if c.fail {
		return booru.Result{}, &booru.Error{Code: "unavailable", Message: "down"}
	}
	result := booru.Result{SourceID: source.ID, Page: page, Limit: limit, HasMore: page < 20}
	for i := 0; i < limit; i++ {
		id := c.first + (page-1)*limit + i + 1
		tag := booru.Tag{Name: "plain", Category: "general"}
		if i%10 == 0 {
			tag.Name = "ai_generated"
		}
		result.Posts = append(result.Posts, booru.Post{
			ID: strconv.Itoa(id), Format: "png", Tags: []booru.Tag{tag},
			PreviewURL:  source.URL + "/preview/" + strconv.Itoa(id) + ".png",
			OriginalURL: source.URL + "/full/" + strconv.Itoa(id) + ".png",
		})
	}
	return result, nil
}

func (*countingBooruClient) FetchMedia(_ context.Context, _ booru.Source, _ booru.MediaRequest, out io.Writer) (booru.MediaInfo, error) {
	_, err := io.WriteString(out, "\x89PNG\r\n\x1a\n")
	return booru.MediaInfo{ContentType: "image/png"}, err
}

func searchBooruFixture(t *testing.T, rs booruBrowserRoutes, params string) booru.Result {
	t.Helper()
	w := httptest.NewRecorder()
	rs.Search(w, httptest.NewRequest("GET", "/booru-browser/search?source=danbooru&q=cat&fill=1&limit=24"+params, nil))
	if w.Code != 200 {
		t.Fatalf("search %s: %d %s", params, w.Code, w.Body)
	}
	var result booru.Result
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestBooruSearchReusesProviderPages(t *testing.T) {
	client := &countingBooruClient{}
	rs := booruBrowserRoutes{configPath: t.TempDir(), client: client, searches: newBooruSearchCache()}
	for page := 1; page <= 4; page++ {
		searchBooruFixture(t, rs, "&ai=hide&page="+strconv.Itoa(page))
	}
	// 4 pages of 24 with a tenth hidden read 107 posts: three provider pages.
	if len(client.pages) != 3 {
		t.Fatalf("filtered pages rescanned the site: %v", client.pages)
	}
	first := searchBooruFixture(t, rs, "&page=1")
	again := searchBooruFixture(t, rs, "&page=1")
	if len(client.pages) != 3 {
		t.Fatalf("another local filter asked the site again: %v", client.pages)
	}
	if first.Posts[0].MediaKey == "" || first.Posts[0].MediaKey != again.Posts[0].MediaKey {
		t.Fatal("thumbnail address changed for the same post")
	}
	if first.Posts[0].Tags[0].Name != "ai_generated" {
		t.Fatal("unfiltered search lost a post")
	}
	client.first = 1000
	if got := searchBooruFixture(t, rs, "&page=1&refresh=1"); got.Posts[0].ID != "1001" {
		t.Fatalf("refresh returned remembered posts: %s", got.Posts[0].ID)
	}
	if got := searchBooruFixture(t, rs, "&page=1"); got.Posts[0].ID != "1001" || len(client.pages) != 4 {
		t.Fatalf("refresh was not remembered: %v", client.pages)
	}
	// Different sort and saved credentials are different searches.
	key := func(source booru.Source, sort string) string {
		return booruSearchKey(source, "cat", booru.SearchOptions{Sort: sort})
	}
	source := booru.Defaults()[0]
	signedIn := source
	signedIn.Login, signedIn.APIKey = "me", "secret-key"
	if key(source, "") == key(signedIn, "") || key(source, "") == key(source, "popular") || strings.Contains(key(signedIn, ""), "secret-key") {
		t.Fatal("search key ignores or exposes settings")
	}
	withCookies := source
	withCookies.Cookies = "session=secret-cookie"
	if key(source, "") == key(withCookies, "") || strings.Contains(key(withCookies, ""), "secret-cookie") {
		t.Fatal("search key ignores or exposes cookies")
	}
	blacklisted := source
	blacklisted.BlacklistTags = []string{"x"}
	if key(source, "") != key(blacklisted, "") {
		t.Fatal("blacklist changes should reuse provider pages")
	}
}

func TestBooruRefillKeepsOlderFirstPage(t *testing.T) {
	client := &countingBooruClient{}
	rs := booruBrowserRoutes{configPath: t.TempDir(), client: client, searches: newBooruSearchCache()}
	searchBooruFixture(t, rs, "&page=1")
	for _, group := range rs.searches.groups {
		group.created = group.created.Add(-5 * time.Minute)
	}
	if searchBooruFixture(t, rs, "&page=1&keep=1"); len(client.pages) != 1 {
		t.Fatalf("a refill asked the site again: %v", client.pages)
	}
	if searchBooruFixture(t, rs, "&page=1"); len(client.pages) != 2 {
		t.Fatalf("an old first page was not renewed: %v", client.pages)
	}
}

func TestBooruSearchDoesNotRememberErrors(t *testing.T) {
	client := &countingBooruClient{fail: true}
	rs := booruBrowserRoutes{configPath: t.TempDir(), client: client, searches: newBooruSearchCache()}
	w := httptest.NewRecorder()
	rs.Search(w, httptest.NewRequest("GET", "/booru-browser/search?source=danbooru&q=cat&fill=1", nil))
	client.fail = false
	if w.Code == 200 || len(searchBooruFixture(t, rs, "").Posts) != 24 {
		t.Fatalf("error remembered: %d", w.Code)
	}
}

func TestBooruSearchCacheExpiryAndBounds(t *testing.T) {
	cache := newBooruSearchCache()
	now := time.Now()
	result := booru.Result{Posts: []booru.Post{{ID: "1", Tags: []booru.Tag{{Name: "a"}}, Attachments: []booru.Post{{ID: "2", Tags: []booru.Tag{{Name: "b"}}}}}}}
	cache.put("q", "1/50", now.Add(-5*time.Minute), result)
	cache.put("q", "2/50", now, result)
	got, ok := cache.get("q", "1/50", now, booruSearchKeepFor)
	if !ok {
		t.Fatal("later page lost earlier provider pages")
	}
	got.Posts[0].Tags[0].Name, got.Posts[0].Attachments[0].Tags[0].Name = "changed", "changed"
	if again, _ := cache.get("q", "1/50", now, booruSearchKeepFor); again.Posts[0].Tags[0].Name != "a" || again.Posts[0].Attachments[0].Tags[0].Name != "b" {
		t.Fatal("caller changed a remembered post")
	}
	if _, ok := cache.get("q", "2/50", now, booruSearchFreshFor); ok {
		t.Fatal("first page reused an old search")
	}
	if len(cache.groups) != 0 || cache.bytes != 0 {
		t.Fatal("expired search kept its other pages")
	}
	// Reading on keeps a search past 15 minutes, up to an hour.
	for _, age := range []struct {
		created, used time.Duration
		kept          bool
	}{{40 * time.Minute, 5 * time.Minute, true}, {40 * time.Minute, 20 * time.Minute, false}, {70 * time.Minute, time.Minute, false}} {
		cache.put("old", "1/50", now, result)
		cache.groups["old"].created, cache.groups["old"].used = now.Add(-age.created), now.Add(-age.used)
		if _, ok := cache.get("old", "1/50", now, booruSearchMaxAge); ok != age.kept {
			t.Fatalf("search made %s ago, used %s ago: kept %v", age.created, age.used, ok)
		}
		cache.drop("old")
	}
	size := booruSearchGroupBytes + 1 + booruPostsSize(result.Posts)
	cache.max = size * 4
	for i := 0; i < 10; i++ {
		cache.put(strconv.Itoa(i), "1/50", now, result)
	}
	if cache.bytes > cache.max || len(cache.groups) != 4 || cache.groups["9"] == nil {
		t.Fatalf("cache is unbounded: %d bytes, %d searches", cache.bytes, len(cache.groups))
	}
	for i := 100; i < 200; i++ {
		cache.put(strconv.Itoa(i), "1/50", now, booru.Result{})
	}
	if cache.bytes > cache.max || len(cache.groups) > 12 {
		t.Fatalf("empty searches are unbounded: %d", len(cache.groups))
	}
	var none *booruSearchCache
	none.put("q", "1", now, result)
	none.drop("q")
	if _, ok := none.get("q", "1", now, time.Hour); ok {
		t.Fatal("nil cache returned a result")
	}
}

func TestFilledBooruPageShowsShiftedPostOnce(t *testing.T) {
	load := func(_ context.Context, page, limit int) (booru.Result, error) {
		result := fillFixture(page, limit)
		if page == 2 { // one upload since page 1 was read
			result.Posts = append([]booru.Post{fillFixture(1, limit).Posts[limit-1]}, result.Posts[:limit-1]...)
		}
		return result, nil
	}
	got, err := fillBooruPage(context.Background(), booru.Defaults()[0], 1, 80, booruPageFilters{}, load)
	if err != nil || len(got.Posts) != 80 {
		t.Fatalf("filled page: %d %v", len(got.Posts), err)
	}
	seen := map[string]bool{}
	for _, post := range got.Posts {
		if seen[post.ID] {
			t.Fatalf("post %s shown twice", post.ID)
		}
		seen[post.ID] = true
	}
}

func TestBooruMediaKeysAreReusedAndRenewed(t *testing.T) {
	rs := booruBrowserRoutes{configPath: t.TempDir(), client: &countingBooruClient{}}
	source := booru.Defaults()[0]
	post := booru.Post{ID: "987654", PreviewURL: source.URL + "/p.png", OriginalURL: source.URL + "/o.png", Tags: []booru.Tag{{Name: "plain", Category: "general"}}}
	key := rememberBooruPost(source, post)
	scored := post
	scored.Score = 5
	if rememberBooruPost(source, scored) != key {
		t.Fatal("a new score changed the address")
	}
	moved := post
	moved.OriginalURL = source.URL + "/other.png"
	if rememberBooruPost(source, moved) == key || rememberBooruPost(source, post, true) == key {
		t.Fatal("different grants share a key")
	}
	// Reusing the key keeps it alive while newer keys fill the store.
	for i := 0; i < booruSnapshotCapacity+100; i++ {
		rememberBooruPost(source, booru.Post{ID: strconv.Itoa(i + 1), OriginalURL: source.URL + "/fill.png"})
		if i%1000 == 0 {
			rememberBooruPost(source, post)
		}
	}
	if _, _, ok := rs.mediaSnapshot(key); !ok {
		t.Fatal("a reused key expired")
	}
	for i := 0; i < 5*booruSnapshotCapacity; i++ {
		rememberBooruPost(source, post)
	}
	booruSnapshots.Lock()
	entries, order := len(booruSnapshots.entries), len(booruSnapshots.order)
	booruSnapshots.Unlock()
	if entries > booruSnapshotCapacity || order > 4*booruSnapshotCapacity {
		t.Fatalf("key store is unbounded: %d keys, %d order entries", entries, order)
	}
	get := func(kind string) string {
		w := httptest.NewRecorder()
		rs.Media(w, httptest.NewRequest("GET", "/booru-browser/media?"+url.Values{"key": {key}, "kind": {kind}}.Encode(), nil))
		return w.Header().Get("Cache-Control")
	}
	if get("preview") != booruPreviewCacheControl || get("sample") != "private, no-store" || get("bad") != "private, no-store" {
		t.Fatal("only thumbnails may be kept by the browser")
	}
}
