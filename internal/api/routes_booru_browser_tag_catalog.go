package api

import (
	"compress/gzip"
	"context"
	"encoding/csv"
	"errors"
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

// Redirects are restricted to the dataset's known download hosts. A complete
// bounded CSV is compacted and validated before atomic publication.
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
	index, err := publishCompactTagCatalog(file, path)
	if err != nil {
		return nil, fmt.Errorf("invalid tag catalog: %w", err)
	}
	return index, nil
}

// compactTagCatalogPath is where a list is kept: only the columns the parser
// reads, gzipped. The Rule34 list drops from 46 MB to about 12 MB.
func compactTagCatalogPath(path string) string { return path + ".gz" }

// tagCatalogColumns are the header names booru.ReadTagCSVForEngine reads.
var tagCatalogColumns = map[string]bool{
	"name": true, "tag": true, "type": true, "category": true,
	"count": true, "post_count": true, "aliases": true,
}

// compactTagCatalog copies a header CSV keeping only tagCatalogColumns, in
// their original order. Lists without a recognised header are copied whole.
func compactTagCatalog(input io.Reader, output io.Writer) error {
	reader := csv.NewReader(io.LimitReader(input, autoTagCatalogLimit+1))
	reader.FieldsPerRecord = -1
	writer := csv.NewWriter(output)
	var keep []int
	first := true
	for {
		fields, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if first {
			first = false
			if len(fields) > 0 {
				fields[0] = strings.TrimPrefix(fields[0], "\ufeff")
			}
			for col, name := range fields {
				if tagCatalogColumns[name] {
					keep = append(keep, col)
				}
			}
			if len(keep) < 2 {
				keep = nil
			}
		}
		row := fields
		if keep != nil {
			row = make([]string, 0, len(keep))
			for _, col := range keep {
				if col < len(fields) {
					row = append(row, fields[col])
				} else {
					row = append(row, "")
				}
			}
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

// publishCompactTagCatalog writes the compact gzipped list next to path,
// validates it by parsing it back, then replaces any previous list and
// removes the full-size legacy CSV at path.
func publishCompactTagCatalog(input io.Reader, path string) (*booru.TagIndex, error) {
	target := compactTagCatalogPath(path)
	file, err := os.CreateTemp(filepath.Dir(path), ".tag-catalog-*.csv.gz")
	if err != nil {
		return nil, err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	zw, err := gzip.NewWriterLevel(file, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if err := compactTagCatalog(input, zw); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	index, err := readCompactTagCatalog(file)
	if err != nil {
		return nil, err
	}
	if err := file.Sync(); err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	if err := os.Rename(file.Name(), target); err != nil {
		return nil, err
	}
	_ = os.Remove(path)
	return index, nil
}

func readCompactTagCatalog(input io.Reader) (*booru.TagIndex, error) {
	zr, err := gzip.NewReader(input)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return booru.ReadTagCSVForEngine(zr, "gelbooru")
}

// loadSavedTagCatalog reads the compact list, or converts a full-size CSV
// saved by an earlier version (keeping it in place if conversion fails).
func loadSavedTagCatalog(path string) *booru.TagIndex {
	if file, err := os.Open(compactTagCatalogPath(path)); err == nil {
		info, statErr := file.Stat()
		var index *booru.TagIndex
		if statErr == nil && info.Mode().IsRegular() && info.Size() <= autoTagCatalogLimit {
			index, _ = readCompactTagCatalog(file)
		}
		file.Close()
		if index != nil {
			return index
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > autoTagCatalogLimit {
		return nil
	}
	if index, err := publishCompactTagCatalog(file, path); err == nil {
		return index
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil
	}
	index, _ := booru.ReadTagCSVForEngine(file, "gelbooru")
	return index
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
		index := loadSavedTagCatalog(path)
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
