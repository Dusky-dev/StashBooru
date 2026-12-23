package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stashapp/stash/pkg/booru"
)

// tagTypeClient returns posts without tag types, like gelbooru.com, and knows
// the types of the names its lookup was asked for.
type tagTypeClient struct {
	lookups int
	known   map[string]string
}

func (c *tagTypeClient) Search(_ context.Context, source booru.Source, _ string, page, limit int) (booru.Result, error) {
	return booru.Result{SourceID: source.ID, Page: page, Limit: limit, Posts: []booru.Post{{
		ID: "7", Format: "png", OriginalURL: "https://img.gelbooru.com/images/7.png",
		Tags: []booru.Tag{{Name: "some_artist", Category: "unknown"}, {Name: "solo", Category: "unknown"}},
	}}}, nil
}

func (*tagTypeClient) FetchMedia(context.Context, booru.Source, booru.MediaRequest, io.Writer) (booru.MediaInfo, error) {
	return booru.MediaInfo{}, nil
}

func (c *tagTypeClient) ApplyKnownTagTypes(_ booru.Source, posts []booru.Post) {
	for i := range posts {
		for j, tag := range posts[i].Tags {
			if category := c.known[tag.Name]; category != "" {
				posts[i].Tags[j].Category = category
			}
		}
	}
}

func (c *tagTypeClient) CategorizeGelbooruTagsPrioritized(_ context.Context, source booru.Source, posts []booru.Post, _ func(string) bool) {
	c.lookups++
	c.known = map[string]string{"some_artist": "artist", "solo": "general"}
	c.ApplyKnownTagTypes(source, posts)
}

func TestSearchShowsPostsBeforeTagLookups(t *testing.T) {
	dir := t.TempDir()
	config := `[{"id":"gelbooru","name":"Gelbooru","engine":"gelbooru","url":"https://gelbooru.com","apiKey":"key","userID":"1"}]`
	if err := os.WriteFile(filepath.Join(dir, "booru-browser.json"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	client := &tagTypeClient{}
	rs := booruBrowserRoutes{configPath: dir, client: client}
	source := defaultSource(t, "gelbooru")
	spec, _ := autoTagCatalogFor(source)
	path := filepath.Join(dir, "booru-tags", spec.file)
	autoTagCatalogs.Lock()
	autoTagCatalogs.entries[path] = &autoTagCatalogEntry{state: "ready"}
	autoTagCatalogs.Unlock()
	t.Cleanup(func() {
		autoTagCatalogs.Lock()
		delete(autoTagCatalogs.entries, path)
		autoTagCatalogs.Unlock()
	})

	w := httptest.NewRecorder()
	rs.Search(w, httptest.NewRequest("GET", "/booru-browser/search?source=gelbooru&q=solo&fill=1&limit=24", nil))
	var found booru.Result
	if err := json.Unmarshal(w.Body.Bytes(), &found); err != nil || w.Code != 200 {
		t.Fatal(w.Code, w.Body, err)
	}
	if client.lookups != 0 || !found.TypesPending || len(found.Posts) != 1 {
		t.Fatalf("search waited for tag types: lookups=%d %+v", client.lookups, found)
	}

	ask := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/booru-browser/tag-types", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		rs.TagTypes(w, r)
		return w
	}
	w = ask(`{"source":"gelbooru","instance":"` + source.Instance() + `","posts":[{"id":"7","tags":["some_artist","solo"]}]}`)
	var types struct {
		Types map[string]booruTagType `json:"types"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &types); err != nil || w.Code != 200 {
		t.Fatal(w.Code, w.Body, err)
	}
	if client.lookups != 1 || types.Types["some_artist"].Category != "artist" || types.Types["solo"].Category != "general" {
		t.Fatalf("lookups=%d types=%+v", client.lookups, types)
	}

	w = httptest.NewRecorder()
	rs.Search(w, httptest.NewRequest("GET", "/booru-browser/search?source=gelbooru&q=solo&fill=1&limit=24", nil))
	var again booru.Result
	if err := json.Unmarshal(w.Body.Bytes(), &again); err != nil {
		t.Fatal(err)
	}
	if again.TypesPending || again.Posts[0].Tags[0].Category != "artist" || again.Posts[0].MediaKey != found.Posts[0].MediaKey {
		t.Fatalf("typed post changed its thumbnail address or is still pending: %+v", again)
	}

	// The key handed out before the lookup now knows the artist.
	_, post, ok := rs.mediaSnapshot(found.Posts[0].MediaKey)
	if !ok || len(post.Tags) != 1 || post.Tags[0].Name != "some_artist" || post.Tags[0].Category != "artist" {
		t.Fatalf("download would miss the artist: %t %+v", ok, post.Tags)
	}

	for body, want := range map[string]int{
		`{"source":"gelbooru","instance":"other","posts":[{"id":"7","tags":["solo"]}]}`: 409,
		`{"source":"gelbooru","instance":"` + source.Instance() + `","posts":[]}`:       400,
		`{"source":"gelbooru","instance":"` + source.Instance() + `","posts":[{"id":"7","tags":["","xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"]}]}`: 400,
	} {
		if got := ask(body).Code; got != want {
			t.Errorf("%s: %d, want %d", body, got, want)
		}
	}
}

func TestDownloadLooksUpMissingTypes(t *testing.T) {
	dir := t.TempDir()
	config := `[{"id":"gelbooru","name":"Gelbooru","engine":"gelbooru","url":"https://gelbooru.com","apiKey":"key","userID":"1"}]`
	if err := os.WriteFile(filepath.Join(dir, "booru-browser.json"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	client := &tagTypeClient{}
	rs := booruBrowserRoutes{configPath: dir, client: client}
	source, ok := rs.sourceInstance("gelbooru", defaultSource(t, "gelbooru").Instance())
	if !ok {
		t.Fatal("no source")
	}
	spec, _ := autoTagCatalogFor(source)
	path := filepath.Join(dir, "booru-tags", spec.file)
	autoTagCatalogs.Lock()
	autoTagCatalogs.entries[path] = &autoTagCatalogEntry{state: "ready"}
	autoTagCatalogs.Unlock()
	t.Cleanup(func() {
		autoTagCatalogs.Lock()
		delete(autoTagCatalogs.entries, path)
		autoTagCatalogs.Unlock()
	})
	result, _ := client.Search(context.Background(), source, "", 1, 1)
	key := rememberBooruPost(source, result.Posts[0], true)
	for range 2 {
		rs.lookUpSnapshotTypes(context.Background(), key, time.Second)
	}
	_, post, ok := rs.mediaSnapshot(key)
	if !ok || client.lookups != 1 || len(post.Tags) != 2 || post.Tags[0].Category != "artist" || post.Tags[1].Category != "general" {
		t.Fatalf("lookups=%d %+v", client.lookups, post.Tags)
	}
}
