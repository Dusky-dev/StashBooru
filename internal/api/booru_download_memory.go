package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/stashapp/stash/pkg/booru"
	"github.com/stashapp/stash/pkg/logger"
)

// The Booru browser recognises downloaded posts by the receipts each finished
// download leaves in booru-download-history. The MD5 match alone forgets a
// post as soon as its file is converted or edited, and never knows posts whose
// site gives no MD5 (Pawchive, X).

const (
	// One post can have 200 attachments and archives with many files.
	booruSavedDownloadsPerPost = 1000
	// Library items checked per request; the rest are listed without a link.
	booruSavedDownloadChecks = 500
	booruDownloadIndexLimit  = 1000000
)

const (
	booruSavedInLibrary = "library"
	booruSavedRemoved   = "removed"
	booruSavedUnknown   = "unknown"
)

// booruSavedDownload is one file of a post that was downloaded into Stash.
type booruSavedDownload struct {
	// ID is the asset's ID when it was downloaded: the post ID for the
	// post's own file, otherwise the attachment's.
	ID        string `json:"id"`
	Filename  string `json:"filename,omitempty"`
	Bytes     int64  `json:"bytes,omitempty"`
	At        string `json:"at,omitempty"`
	Kind      string `json:"kind"`
	LibraryID string `json:"libraryID"`
	// Status tells whether the Image or Video is still in the library.
	Status string `json:"status"`

	pages []string
}

// registered reports whether the download became an Image or Video.
func (library *booruLibraryResult) registered() bool {
	if library == nil || (library.Kind != "image" && library.Kind != "scene") {
		return false
	}
	id, err := strconv.Atoi(library.ID)
	return err == nil && id > 0
}

var xStatusPage = regexp.MustCompile(`^https://(?:www\.)?(?:x|twitter)\.com/(?:[^/]+|i/web)/status/([0-9]+)`)

// booruPageKey makes the same post's page addresses equal. X addresses hold
// the account name, which can change or be missing.
func booruPageKey(page string) string {
	if match := xStatusPage.FindStringSubmatch(page); match != nil {
		return "https://x.com/i/web/status/" + match[1]
	}
	return page
}

// savedBooruDownload reads a receipt. ok is false when nothing was imported:
// a download whose import failed still needs a retry, so it is not "done".
func savedBooruDownload(receipt booruDownloadReceipt) (booruSavedDownload, bool) {
	library := receipt.Library
	if !library.registered() {
		library = receipt.PreviousLibrary
	}
	if !library.registered() {
		return booruSavedDownload{}, false
	}
	pages := []string{}
	for _, page := range append([]string{receipt.Post.PostURL}, receipt.OtherPages...) {
		if page = booruPageKey(page); page != "" && !slices.Contains(pages, page) {
			pages = append(pages, page)
		}
	}
	return booruSavedDownload{
		ID: receipt.Post.ID, Filename: receipt.Post.Filename, Bytes: receipt.Post.Bytes, At: receipt.DownloadedAt,
		Kind: library.Kind, LibraryID: library.ID, Status: booruSavedUnknown, pages: pages,
	}, true
}

// booruDownloadIndex finds a post's receipts by its page address, which every
// attachment and archive member of the post shares. Receipts are files named
// by asset ID, so without it a post's attachments could not be looked up. It
// is read once in the background and kept current by writeDownloadReceipt.
type booruDownloadIndex struct {
	mu     sync.Mutex
	ready  chan struct{}
	failed bool // Set before ready closes: some receipts were not read.
	byName map[string]booruSavedDownload
	byURL  map[string]map[string]struct{}
	// changed names receipts written or removed while the first read runs,
	// so an older copy read from disk does not replace them.
	changed map[string]struct{}
}

func newBooruDownloadIndex() *booruDownloadIndex {
	return &booruDownloadIndex{
		ready: make(chan struct{}), byName: map[string]booruSavedDownload{},
		byURL: map[string]map[string]struct{}{}, changed: map[string]struct{}{},
	}
}

// set records a receipt's current content. Callers hold mu.
func (index *booruDownloadIndex) set(name string, receipt booruDownloadReceipt) {
	if old, ok := index.byName[name]; ok {
		delete(index.byName, name)
		for _, page := range old.pages {
			delete(index.byURL[page], name)
			if len(index.byURL[page]) == 0 {
				delete(index.byURL, page)
			}
		}
	}
	saved, ok := savedBooruDownload(receipt)
	if !ok {
		return
	}
	index.byName[name] = saved
	for _, page := range saved.pages {
		if index.byURL[page] == nil {
			index.byURL[page] = map[string]struct{}{}
		}
		index.byURL[page][name] = struct{}{}
	}
}

func (index *booruDownloadIndex) update(name string, receipt booruDownloadReceipt) {
	if index == nil {
		return
	}
	index.mu.Lock()
	defer index.mu.Unlock()
	if index.changed != nil {
		index.changed[name] = struct{}{}
	}
	index.set(name, receipt)
}

// load reads every saved receipt once.
func (rs booruBrowserRoutes) loadDownloadIndex(ctx context.Context) {
	index := rs.downloadIndex
	err := rs.eachDownloadReceiptUpTo(ctx, booruDownloadIndexLimit, func(receipt booruDownloadReceipt) {
		name := receiptName(receipt.Source.Instance, receipt.Post.ID)
		index.mu.Lock()
		defer index.mu.Unlock()
		if _, newer := index.changed[name]; !newer {
			index.set(name, receipt)
		}
	})
	if err != nil {
		logger.Warnf("Booru browser: not all saved downloads could be read: %v", err)
	}
	index.mu.Lock()
	index.changed, index.failed = nil, err != nil
	index.mu.Unlock()
	close(index.ready)
}

// status tells whether the first read ended, and whether it read everything.
func (index *booruDownloadIndex) status() (done, complete bool) {
	select {
	case <-index.ready:
		return true, !index.failed
	default:
		return false, false
	}
}

func (index *booruDownloadIndex) forPost(name, postURL string) []booruSavedDownload {
	index.mu.Lock()
	defer index.mu.Unlock()
	ret := []booruSavedDownload{}
	own, hasOwn := index.byName[name]
	if hasOwn {
		ret = append(ret, own)
	}
	if page := booruPageKey(postURL); page != "" {
		for other := range index.byURL[page] {
			if other != name {
				ret = append(ret, index.byName[other])
			}
		}
	}
	rest := ret
	if hasOwn {
		rest = ret[1:]
	}
	slices.SortFunc(rest, func(a, b booruSavedDownload) int { return strings.Compare(a.ID, b.ID) })
	if len(ret) > booruSavedDownloadsPerPost {
		ret = ret[:booruSavedDownloadsPerPost]
	}
	return ret
}

// writeDownloadReceipt is the only way receipts are written, so what the
// browser remembers follows every change to them.
func (rs booruBrowserRoutes) writeDownloadReceipt(name string, data []byte) error {
	dir := filepath.Join(rs.configPath, "booru-download-history")
	if err := writeBooruAtomic(dir, name, data); err != nil {
		return err
	}
	var receipt booruDownloadReceipt
	if json.Unmarshal(data, &receipt) == nil {
		rs.downloadIndex.update(name, receipt)
	}
	return nil
}

// attachSavedDownloads adds each post's finished downloads to its review row.
func (rs booruBrowserRoutes) attachSavedDownloads(ctx context.Context, source booru.Source, posts []booruReviewPost, rows []booruReviewItem) {
	done, complete := false, false
	if rs.downloadIndex != nil {
		done, complete = rs.downloadIndex.status()
	}
	for i, post := range posts {
		name := receiptName(source.Instance(), post.ID)
		if rs.downloadIndex != nil {
			rows[i].Downloads = rs.downloadIndex.forPost(name, post.URL)
			rows[i].DownloadsPending = !done
		}
		// The post's own receipt has a known name, so it is found even
		// while the first read is still running or when it failed.
		if len(rows[i].Downloads) == 0 && !complete {
			if receipt, ok := readIdentityReceipt(filepath.Join(rs.configPath, "booru-download-history", name)); ok {
				if saved, ok := savedBooruDownload(receipt); ok {
					rows[i].Downloads = []booruSavedDownload{saved}
				}
			}
		}
		if rows[i].Downloads == nil {
			rows[i].Downloads = []booruSavedDownload{}
		}
	}
	rs.checkSavedDownloads(ctx, rows)
}

// checkSavedDownloads tells which downloads are still in the library. A
// deleted one stays remembered as downloaded, without a link.
func (rs booruBrowserRoutes) checkSavedDownloads(ctx context.Context, rows []booruReviewItem) {
	if rs.repository.Image == nil || rs.repository.Scene == nil {
		return
	}
	checked := map[string]string{}
	_ = rs.repository.WithReadTxn(ctx, func(ctx context.Context) error {
		for i := range rows {
			for j := range rows[i].Downloads {
				saved := &rows[i].Downloads[j]
				key := saved.Kind + ":" + saved.LibraryID
				if status, ok := checked[key]; ok {
					saved.Status = status
					continue
				}
				if len(checked) >= booruSavedDownloadChecks {
					continue
				}
				id, err := strconv.Atoi(saved.LibraryID)
				if err != nil {
					continue
				}
				found := false
				if saved.Kind == "image" {
					item, err := rs.repository.Image.Find(ctx, id)
					if err != nil {
						return err
					}
					found = item != nil
				} else {
					item, err := rs.repository.Scene.Find(ctx, id)
					if err != nil {
						return err
					}
					found = item != nil
				}
				saved.Status = booruSavedRemoved
				if found {
					saved.Status = booruSavedInLibrary
				}
				checked[key] = saved.Status
			}
		}
		return nil
	})
}
