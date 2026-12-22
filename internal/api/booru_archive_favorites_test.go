package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stashapp/stash/pkg/booru"
)

// archiveFavoritesClient serves archive posts by creators c0…c9 whose
// favorite counts are 0, 100, …, 900 (c9 is missing from the directory).
type archiveFavoritesClient struct {
	booruBrowserClient
	loads   *int
	queries *[]string
}

func (c archiveFavoritesClient) Search(_ context.Context, source booru.Source, q string, page, limit int) (booru.Result, error) {
	*c.queries = append(*c.queries, q)
	posts := []booru.Post{}
	for i := (page - 1) * limit; i < page*limit && i < 200; i++ {
		creator := fmt.Sprint("c", i%10)
		posts = append(posts, booru.Post{ID: fmt.Sprint(i + 1), Format: "png", Author: "patreon/" + creator, AuthorID: creator, AIDisclosed: i%25 == 3})
	}
	return booru.Result{SourceID: source.ID, Page: page, Limit: limit, Posts: posts, HasMore: page*limit < 200}, nil
}

func (c archiveFavoritesClient) LoadCreatorDirectory(context.Context, booru.Source) error {
	*c.loads++
	return nil
}

func (c archiveFavoritesClient) CachedCreatorFavorites(_ booru.Source, service, id string) (int, bool) {
	if service != "patreon" || id == "c9" || !strings.HasPrefix(id, "c") {
		return 0, false
	}
	return int(id[1]-'0') * 100, true
}

func TestBooruArchiveMinimumFavoritesFilter(t *testing.T) {
	loads, queries := 0, []string{}
	rs := booruBrowserRoutes{configPath: t.TempDir(), client: archiveFavoritesClient{loads: &loads, queries: &queries}}
	search := func(params string) (int, booru.Result) {
		if !strings.Contains(params, "source=") {
			params += "&source=pawchive"
		}
		w := httptest.NewRecorder()
		rs.Search(w, httptest.NewRequest("GET", "/?page=1&limit=40&"+params, nil))
		var result booru.Result
		_ = json.Unmarshal(w.Body.Bytes(), &result)
		return w.Code, result
	}
	for _, invalid := range []string{"q=*&minfav=0", "q=*&minfav=-1", "q=*&minfav=01", "q=*&minfav=x", "q=*&minfav=5&minfav=6", "q=*&minfav=5000000", "q=*&minfav=5&fill=0"} {
		fill := "&fill=1"
		if strings.Contains(invalid, "fill=0") {
			fill = ""
		}
		if code, _ := search(invalid + fill); code != 400 {
			t.Fatalf("accepted %s: %d", invalid, code)
		}
	}
	code, result := search("q=*&fill=1&minfav=500&ai=hide")
	if code != 200 || len(result.Posts) != 40 || loads != 1 {
		t.Fatalf("filtered page: %d %d posts, %d loads", code, len(result.Posts), loads)
	}
	for _, post := range result.Posts {
		if post.AIDisclosed {
			t.Fatalf("AI-labelled post shown with Hide AI: %+v", post)
		}
		if post.AuthorID == "c9" {
			if post.CreatorFavorites != nil {
				t.Fatalf("unknown creator got favorites: %+v", post)
			}
			continue
		}
		if post.CreatorFavorites == nil || *post.CreatorFavorites < 500 {
			t.Fatalf("low-favorite creator shown: %+v", post)
		}
	}
	// creator: searches show everything by the chosen artist and never load
	// the directory.
	code, result = search("q=creator:patreon:c1&fill=1&minfav=500")
	if code != 200 || len(result.Posts) != 40 || loads != 1 {
		t.Fatalf("creator search filtered: %d %d posts, %d loads", code, len(result.Posts), loads)
	}
	// Non-archive sources ignore the threshold.
	code, result = search("q=cat&fill=1&minfav=500&source=danbooru")
	_ = result
	if code != 200 || loads != 1 {
		t.Fatalf("booru source loaded the archive directory: %d %d", code, loads)
	}
}

type creatorListTestClient struct {
	booruBrowserClient
	got *booru.CreatorListOptions
}

func (c creatorListTestClient) ListCreators(_ context.Context, _ booru.Source, options booru.CreatorListOptions) (booru.CreatorResult, error) {
	*c.got = options
	return booru.CreatorResult{Creators: []booru.Creator{{ID: "1", Name: "Top", Service: "fanbox", Favorited: 9000}}, Page: options.Page, Services: []string{"fanbox", "patreon"}}, nil
}

func TestBooruCreatorRouteBrowsesBySortAndService(t *testing.T) {
	var source booru.Source
	for _, s := range booru.Defaults() {
		if s.ID == "pawchive" {
			source = s
		}
	}
	var got booru.CreatorListOptions
	rs := booruBrowserRoutes{configPath: t.TempDir(), client: creatorListTestClient{got: &got}}
	base := "/?source=pawchive&instance=" + source.Instance()
	w := httptest.NewRecorder()
	rs.Creators(w, httptest.NewRequest("GET", base+"&q=&sort=favorites&service=fanbox&page=3", nil))
	if w.Code != 200 || got != (booru.CreatorListOptions{Sort: "favorites", Service: "fanbox", Page: 3}) || !strings.Contains(w.Body.String(), `"favorited":9000`) || !strings.Contains(w.Body.String(), `"services":["fanbox","patreon"]`) {
		t.Fatal(w.Code, w.Body.String(), got)
	}
	w = httptest.NewRecorder()
	rs.Creators(w, httptest.NewRequest("GET", base+"&q=Top", nil))
	if w.Code != 200 || got.Sort != "name" || got.Query != "Top" {
		t.Fatal("plain name search lost its alphabetical contract", w.Code, got)
	}
	for _, invalid := range []string{"&q=", "&q=a&sort=favorites", "&sort=popular", "&sort=name&service=../x", "&sort=name&sort=updated"} {
		w = httptest.NewRecorder()
		rs.Creators(w, httptest.NewRequest("GET", base+invalid, nil))
		if w.Code != 400 {
			t.Fatalf("accepted %s: %d", invalid, w.Code)
		}
	}
}
