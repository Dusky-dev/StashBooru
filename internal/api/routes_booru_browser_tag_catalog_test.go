package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stashapp/stash/pkg/booru"
)

type rule34CatalogTransport func(*http.Request) (*http.Response, error)

func (fn rule34CatalogTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

var rule34Spec, _ = autoTagCatalogFor(booru.Defaults()[4])

func TestRule34CatalogRedirectHostRestrictions(t *testing.T) {
	for _, raw := range []string{
		"https://huggingface.co/data",
		"https://cdn-lfs.hf.co/object",
		"https://cas-bridge.xethub.hf.co/object?token=redacted",
	} {
		if !autoTagCatalogRedirectAllowed(raw) {
			t.Fatal("trusted catalog host rejected", raw)
		}
	}
	for _, raw := range []string{
		"http://huggingface.co/file",
		"https://user:pass@huggingface.co/file",
		"https://huggingface.co:444/file",
		"https://huggingface.co.evil.example/file",
		"https://untrusted.cas-bridge.xethub.hf.co/file",
		"https://127.0.0.1/file",
	} {
		if autoTagCatalogRedirectAllowed(raw) {
			t.Fatal("unsafe catalog redirect approved", raw)
		}
	}
}

func TestRule34CatalogDownloadAndAtomicValidation(t *testing.T) {
	body := "type,count,name,ambiguous,id\n1,42,test_artist,False,1\n4,32,test_character,False,2\n3,22,test_copyright,False,3\n0,100,test_general,False,4\n"
	path := filepath.Join(t.TempDir(), "booru-tags", "rule34-auto.csv")
	calls := 0
	client := &http.Client{Transport: rule34CatalogTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != rule34Spec.url || req.URL.Query().Get("api_key") != "" {
			t.Errorf("catalog request included a provider query or token: %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Header: http.Header{}}, nil
	})}
	index, err := downloadAutoTagCatalog(context.Background(), rule34Spec, path, client)
	if err != nil || calls != 1 || index == nil {
		t.Fatalf("catalog failed download and parse: %v calls=%d", err, calls)
	}
	for name, want := range map[string]string{
		"test_artist": "artist", "test_character": "character",
		"test_copyright": "copyright", "test_general": "general",
	} {
		if got := index.Category(name); got != want {
			t.Errorf("category %s: %s != %s", name, got, want)
		}
	}
	compact := "type,count,name\n1,42,test_artist\n4,32,test_character\n3,22,test_copyright\n0,100,test_general\n"
	data, err := readGzipFile(compactTagCatalogPath(path))
	if err != nil || !bytes.Equal(data, []byte(compact)) {
		t.Fatalf("compact catalog not published: %v %q", err, data)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("full-size CSV left behind", err)
	}
	invalidClient := &http.Client{Transport: rule34CatalogTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("invalid")), ContentLength: 7, Header: http.Header{}}, nil
	})}
	if _, err := downloadAutoTagCatalog(context.Background(), rule34Spec, path, invalidClient); err == nil {
		t.Fatal("invalid replacement catalog accepted")
	}
	data, err = readGzipFile(compactTagCatalogPath(path))
	if err != nil || !bytes.Equal(data, []byte(compact)) {
		t.Fatal("invalid download destroyed existing catalog")
	}
}

func readGzipFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	zr, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

func TestCompactTagCatalogKeepsParsedColumns(t *testing.T) {
	var out bytes.Buffer
	in := "\ufeffid,name,category,post_count,is_deprecated,aliases\n7,\"a,b\",4,12,false,x y\n8,plain,0,3,true,\n"
	if err := compactTagCatalog(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if want := "name,category,post_count,aliases\n\"a,b\",4,12,x y\nplain,0,3,\n"; out.String() != want {
		t.Fatalf("compact = %q, want %q", out.String(), want)
	}
	out.Reset()
	headerless := "tag_one,0\ntag_two,1\n"
	if err := compactTagCatalog(strings.NewReader(headerless), &out); err != nil || out.String() != headerless {
		t.Fatalf("headerless list changed: %q %v", out.String(), err)
	}
}

func TestRule34CatalogRejectsOversizedResponse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tags.csv")
	client := &http.Client{Transport: rule34CatalogTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("x")), ContentLength: autoTagCatalogLimit + 1, Header: http.Header{}}, nil
	})}
	if _, err := downloadAutoTagCatalog(context.Background(), rule34Spec, path, client); err == nil {
		t.Fatal("oversized response accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("oversized catalog was published", err)
	}
}

func TestRule34CatalogLoadsPersistedTaxonomyWithoutNetwork(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "booru-tags", "rule34-auto.csv")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	const csv = "type,count,name,ambiguous,id\n1,5,artist_name,False,1\n4,3,character_name,False,2\n0,10,general_name,False,3\n"
	if err := os.WriteFile(path, []byte(csv), 0600); err != nil {
		t.Fatal(err)
	}
	rs := booruBrowserRoutes{configPath: dir}
	source := booru.Defaults()[4]
	if source.ID != "rule34" {
		t.Fatal("fixture source changed")
	}
	if _, status := rs.autoTagCatalog(source); status != "loading" {
		t.Fatalf("expected initial cache load, got %s", status)
	}
	deadline := time.Now().Add(5 * time.Second)
	var index *booru.TagIndex
	var status string
	for time.Now().Before(deadline) {
		index, status = rs.autoTagCatalog(source)
		if status == "ready" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status != "ready" || index == nil {
		t.Fatal("cached taxonomy was not loaded", status)
	}
	if _, err := os.Stat(compactTagCatalogPath(path)); err != nil {
		t.Fatal("saved full-size list was not converted", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("full-size list kept after conversion", err)
	}
	posts := []booru.Post{{Tags: []booru.Tag{
		{Name: "artist_name", Category: "unknown"},
		{Name: "character_name", Category: "unknown"},
		{Name: "general_name", Category: "unknown"},
		{Name: "new_tag", Category: "unknown"},
		{Name: "typed", Category: "copyright"},
	}}}
	state := rs.categorizeBooruPostsWith(context.Background(), source, posts, false)
	if state != "ready" || posts[0].Tags[0].Category != "artist" ||
		posts[0].Tags[1].Category != "character" ||
		posts[0].Tags[2].Category != "general" ||
		posts[0].Tags[3].Category != "unknown" ||
		posts[0].Tags[4].Category != "copyright" {
		t.Fatalf("offline categories incorrect: %s %+v", state, posts)
	}
	if _, status := rs.autoTagCatalog(booru.Defaults()[0]); status != "" {
		t.Fatal("Rule34 taxonomy leaked into other sources")
	}
}

func TestRule34CatalogFailureDoesNotBreakSearch(t *testing.T) {
	dir := t.TempDir()
	rs := booruBrowserRoutes{configPath: dir}
	source := booru.Defaults()[4]
	key := filepath.Join(dir, "booru-tags", "rule34-auto.csv")
	autoTagCatalogs.Lock()
	autoTagCatalogs.entries[key] = &autoTagCatalogEntry{state: "failed", tried: time.Now()}
	autoTagCatalogs.Unlock()
	defer func() {
		autoTagCatalogs.Lock()
		delete(autoTagCatalogs.entries, key)
		autoTagCatalogs.Unlock()
	}()
	posts := []booru.Post{{Tags: []booru.Tag{{Name: "unresolved", Category: "unknown"}}}}
	if got := rs.categorizeBooruPostsWith(context.Background(), source, posts, false); got != "failed" ||
		posts[0].Tags[0].Category != "unknown" {
		t.Fatalf("unavailable fallback broke search: %s %+v", got, posts)
	}
}
