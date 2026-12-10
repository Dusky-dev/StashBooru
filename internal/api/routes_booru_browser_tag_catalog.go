package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/stashapp/stash/pkg/booru"
)

// Public community tag lists (DeepGHS site_tags) used as a last-resort
// category source when live lookups and any installed CSV leave tags
// unknown. Each list belongs to one exact site; no queries or API
// credentials reach the mirror.
const (
	autoTagCatalogLimit = booru.MaxTagCSVBytes
	autoTagCatalogRetry = time.Hour
)

type autoTagCatalogSpec struct {
	// file is the cache name under booru-tags; url is fixed per site.
	file, url string
}

// autoTagCatalogFor maps a source to its site's list by exact host. The URL
// is never built from source configuration.
func autoTagCatalogFor(source booru.Source) (autoTagCatalogSpec, bool) {
	if source.IsRule34() {
		return autoTagCatalogSpec{"rule34-auto.csv", "https://huggingface.co/datasets/deepghs/site_tags/resolve/main/rule34.xxx/tags.csv"}, true
	}
	if isGelbooruCom(source) {
		return autoTagCatalogSpec{"gelbooru-auto.csv", "https://huggingface.co/datasets/deepghs/site_tags/resolve/main/gelbooru.com/tags.csv"}, true
	}
	return autoTagCatalogSpec{}, false
}

// isGelbooruCom matches gelbooru.com itself by exact host, not other sites
// running the same software.
func isGelbooruCom(source booru.Source) bool {
	if source.Engine != "gelbooru" {
		return false
	}
	u, err := url.Parse(source.URL)
	return err == nil && strings.EqualFold(u.Hostname(), "gelbooru.com")
}

type autoTagCatalogEntry struct {
	index *booru.TagIndex
	state string
	tried time.Time
}

var autoTagCatalogs = struct {
	sync.Mutex
	entries map[string]*autoTagCatalogEntry
}{entries: map[string]*autoTagCatalogEntry{}}

func autoTagCatalogRedirectAllowed(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "huggingface.co", "cdn-lfs.hf.co", "cdn-lfs-us-1.hf.co", "cdn-lfs-eu-1.hf.co", "cas-bridge.xethub.hf.co":
		return true
	}
	return false
}

// Redirects are restricted to the dataset's known download hosts. Validate a
// complete bounded CSV before atomic publication.
func downloadAutoTagCatalog(ctx context.Context, spec autoTagCatalogSpec, path string, client *http.Client) (*booru.TagIndex, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, spec.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/csv")
	httpClient := *client
	httpClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !autoTagCatalogRedirectAllowed(req.URL.String()) {
			return fmt.Errorf("untrusted tag catalog redirect")
		}
		return nil
	}
	response, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tag catalog unavailable: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength > autoTagCatalogLimit {
		return nil, fmt.Errorf("tag catalog unavailable or too large (HTTP %d)", response.StatusCode)
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".tag-catalog-*.csv")
	if err != nil {
		return nil, err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	count, err := io.Copy(file, io.LimitReader(response.Body, autoTagCatalogLimit+1))
	if err != nil || count <= 0 || count > autoTagCatalogLimit || (response.ContentLength >= 0 && count != response.ContentLength) {
		return nil, fmt.Errorf("tag catalog truncated or exceeded 64 MiB")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	index, err := booru.ReadTagCSVForEngine(file, "gelbooru")
	if err != nil {
		return nil, fmt.Errorf("invalid tag catalog: %w", err)
	}
	if err := file.Sync(); err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return nil, err
	}
	return index, nil
}

// fetchAutoTagCatalog is replaced in tests, which never fetch the lists.
var fetchAutoTagCatalog = downloadAutoTagCatalog

// readyAutoTagCatalog returns the source's list only if it is already loaded,
// without starting a download.
func (rs booruBrowserRoutes) readyAutoTagCatalog(source booru.Source) *booru.TagIndex {
	spec, ok := autoTagCatalogFor(source)
	if !ok {
		return nil
	}
	path := filepath.Join(rs.configPath, "booru-tags", spec.file)
	autoTagCatalogs.Lock()
	defer autoTagCatalogs.Unlock()
	if item, ok := autoTagCatalogs.entries[path]; ok && item.state == "ready" {
		return item.index
	}
	return nil
}

// autoTagCatalog starts at most one bounded installation per list and config
// and never delays provider searches for it. The next search uses it.
func (rs booruBrowserRoutes) autoTagCatalog(source booru.Source) (*booru.TagIndex, string) {
	spec, ok := autoTagCatalogFor(source)
	if !ok {
		return nil, ""
	}
	path := filepath.Join(rs.configPath, "booru-tags", spec.file)
	autoTagCatalogs.Lock()
	if item, ok := autoTagCatalogs.entries[path]; ok {
		index, state := item.index, item.state
		if state != "failed" || time.Since(item.tried) < autoTagCatalogRetry {
			autoTagCatalogs.Unlock()
			return index, state
		}
	}
	autoTagCatalogs.entries[path] = &autoTagCatalogEntry{state: "loading", tried: time.Now()}
	autoTagCatalogs.Unlock()

	go func() {
		var index *booru.TagIndex
		file, err := os.Open(path)
		if err == nil {
			info, statErr := file.Stat()
			if statErr == nil && info.Mode().IsRegular() && info.Size() <= autoTagCatalogLimit {
				if cached, parseErr := booru.ReadTagCSVForEngine(file, "gelbooru"); parseErr == nil {
					index = cached
				}
			}
			file.Close()
		}
		if index == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			client := &http.Client{Timeout: 2 * time.Minute}
			if downloaded, fetchErr := fetchAutoTagCatalog(ctx, spec, path, client); fetchErr == nil {
				index = downloaded
			}
		}
		autoTagCatalogs.Lock()
		defer autoTagCatalogs.Unlock()
		item := autoTagCatalogs.entries[path]
		if index == nil {
			item.state = "failed"
		} else {
			item.index, item.state = index, "ready"
		}
		item.tried = time.Now()
	}()
	return nil, "loading"
}
