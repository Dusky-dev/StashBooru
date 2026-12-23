package api

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stashapp/stash/pkg/booru"
)

type gelbooruCategorySpyClient struct {
	calls       int
	deadline    time.Duration
	missing     map[string]bool
	liveResults map[string]string
}

func (c *gelbooruCategorySpyClient) Search(context.Context, booru.Source, string, int, int) (booru.Result, error) {
	return booru.Result{}, nil
}

func (c *gelbooruCategorySpyClient) FetchMedia(context.Context, booru.Source, booru.MediaRequest, io.Writer) (booru.MediaInfo, error) {
	return booru.MediaInfo{}, nil
}

func (c *gelbooruCategorySpyClient) CategorizeGelbooruTagsPrioritized(ctx context.Context, _ booru.Source, posts []booru.Post, missing func(string) bool) {
	c.calls++
	if deadline, ok := ctx.Deadline(); ok {
		c.deadline = time.Until(deadline)
	}
	c.missing = map[string]bool{}
	for i := range posts {
		for j := range posts[i].Tags {
			tag := &posts[i].Tags[j]
			c.missing[tag.Name] = missing(tag.Name)
			if category := c.liveResults[tag.Name]; category != "" && tag.Category == "unknown" {
				tag.Category = category
			}
		}
	}
}

func defaultSource(t *testing.T, id string) booru.Source {
	t.Helper()
	for _, source := range booru.Defaults() {
		if source.ID == id {
			return source
		}
	}
	t.Fatalf("default source %s not found", id)
	return booru.Source{}
}

// gelbooru.com refuses anonymous API use, so a saved key is what lets its
// tag lookup run while browsing; the community list covers common names.
func TestGelbooruBrowsingUsesLiveLookupWithKeyAndCommunityList(t *testing.T) {
	dir := t.TempDir()
	source := defaultSource(t, "gelbooru")
	spec, ok := autoTagCatalogFor(source)
	if !ok || spec.file != "gelbooru-auto.csv" || !strings.HasSuffix(spec.url, "/gelbooru.com/tags.csv") {
		t.Fatalf("gelbooru.com has no community list: %+v", spec)
	}
	index, err := booru.ReadTagCSVForEngine(strings.NewReader("name,count,type,is_ambiguous\nlong_hair,10,general,False\nhatsune_miku,9,character,False\n"), "gelbooru")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "booru-tags", spec.file)
	autoTagCatalogs.Lock()
	autoTagCatalogs.entries[path] = &autoTagCatalogEntry{index: index, state: "ready", tried: time.Now()}
	autoTagCatalogs.Unlock()
	t.Cleanup(func() {
		autoTagCatalogs.Lock()
		delete(autoTagCatalogs.entries, path)
		autoTagCatalogs.Unlock()
	})
	posts := func() []booru.Post {
		return []booru.Post{{Tags: []booru.Tag{
			{Name: "long_hair", Category: "unknown"},
			{Name: "hatsune_miku", Category: "unknown"},
			{Name: "rare_artist", Category: "unknown"},
			{Name: "nobody_knows", Category: "unknown"},
		}}}
	}

	client := &gelbooruCategorySpyClient{liveResults: map[string]string{"rare_artist": "artist"}}
	rs := booruBrowserRoutes{configPath: dir, client: client}
	anonymous := posts()
	if status, pending := rs.typeBooruPosts(context.Background(), source, anonymous); status != "ready" || pending {
		t.Fatalf("community list not used: %q", status)
	}
	if client.calls != 0 {
		t.Fatal("tag API asked without a key or tag import")
	}
	if anonymous[0].Tags[1].Category != "character" || anonymous[0].Tags[2].Category != "unknown" {
		t.Fatalf("anonymous categories: %+v", anonymous)
	}

	source.APIKey, source.UserID = "key", "1"
	keyed := posts()
	if _, pending := rs.typeBooruPosts(context.Background(), source, keyed); !pending || client.calls != 0 {
		t.Fatalf("posts held back by a lookup, or the lookup forgotten: pending=%t calls=%d", pending, client.calls)
	}
	keyed = posts()
	rs.categorizeBooruPostsWith(context.Background(), source, keyed, true)
	if client.calls != 1 {
		t.Fatal("tag API not asked with a saved key")
	}
	if client.deadline <= 0 || client.deadline > gelbooruTagLookupBudget {
		t.Fatalf("tag lookup not bounded: %s", client.deadline)
	}
	if client.missing["long_hair"] || client.missing["hatsune_miku"] || !client.missing["rare_artist"] || !client.missing["nobody_knows"] {
		t.Fatalf("lookup budget not spent on names the list lacks: %+v", client.missing)
	}
	want := []string{"general", "character", "artist", "unknown"}
	for i, tag := range keyed[0].Tags {
		if tag.Category != want[i] {
			t.Fatalf("%s = %s, want %s", tag.Name, tag.Category, want[i])
		}
	}
}

// Safebooru.org's tag API ignores name lists and no community list exists
// for it, so nothing is asked or downloaded for it.
func TestSafebooruHasNoCommunityList(t *testing.T) {
	source := defaultSource(t, "safebooru")
	if _, ok := autoTagCatalogFor(source); ok {
		t.Fatal("safebooru.org mapped to another site's list")
	}
	source.URL = "https://gelbooru.com.example.org"
	if _, ok := autoTagCatalogFor(source); ok {
		t.Fatal("list chosen by host prefix")
	}
	client := &gelbooruCategorySpyClient{}
	rs := booruBrowserRoutes{configPath: t.TempDir(), client: client}
	keyed := defaultSource(t, "safebooru")
	keyed.APIKey, keyed.UserID = "key", "1"
	posts := []booru.Post{{Tags: []booru.Tag{{Name: "x", Category: "unknown"}}}}
	if status, pending := rs.typeBooruPosts(context.Background(), keyed, posts); status != "" || pending {
		t.Fatalf("unexpected list status %q", status)
	}
	if client.calls != 0 {
		t.Fatal("Safebooru.org tag API asked while browsing")
	}
}
