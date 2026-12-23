package api

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/stashapp/stash/pkg/booru"
)

const (
	// A first page shows new posts, so it is asked for again soon.
	booruSearchFreshFor = 2 * time.Minute
	// Later pages keep using the pages already read, so moving through a
	// filtered search does not start over at the site's first page.
	booruSearchKeepFor = 15 * time.Minute
	// Reading page after page keeps a search, but not forever.
	booruSearchMaxAge   = time.Hour
	booruSearchMaxBytes = 48 << 20
)

// booruSearchGroupBytes is what a search costs before its posts, so many
// searches without results are bounded too.
const booruSearchGroupBytes = 1024

type booruSearchGroup struct {
	created, used time.Time
	bytes         int
	batches       map[string]booru.Result
}

// booruSearchCache remembers successful provider pages of recent searches,
// before blacklist, ignore and other local filters, so changes to those apply
// at once. All pages of one search expire together, 15 minutes after last use. Follow checks do not use
// it. A nil cache stores nothing.
type booruSearchCache struct {
	mu     sync.Mutex
	groups map[string]*booruSearchGroup
	bytes  int
	max    int
}

func newBooruSearchCache() *booruSearchCache {
	return &booruSearchCache{groups: map[string]*booruSearchGroup{}, max: booruSearchMaxBytes}
}

// booruSourceDigest covers credentials and every other source setting, so
// changing any of them starts over. The blacklist is applied afterwards.
func booruSourceDigest(source booru.Source) string {
	source.BlacklistTags = nil
	data, err := json.Marshal(source)
	if err != nil {
		data = []byte(fmt.Sprintf("%#v", source))
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func booruSearchKey(source booru.Source, query string, options booru.SearchOptions) string {
	return fmt.Sprintf("%s|%q|%+v", booruSourceDigest(source), query, options)
}

func (c *booruSearchCache) removeLocked(key string) {
	if group := c.groups[key]; group != nil {
		c.bytes -= group.bytes
		delete(c.groups, key)
	}
}

func (c *booruSearchCache) drop(key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.removeLocked(key)
}

func (g *booruSearchGroup) expired(now time.Time) bool {
	return now.Sub(g.used) > booruSearchKeepFor || now.Sub(g.created) > booruSearchMaxAge
}

// get returns a private copy. A search that expired, or is older than maxAge,
// when the request started is dropped as a whole.
func (c *booruSearchCache) get(key, batch string, started time.Time, maxAge time.Duration) (booru.Result, bool) {
	if c == nil {
		return booru.Result{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	group := c.groups[key]
	if group == nil {
		return booru.Result{}, false
	}
	if group.expired(started) || started.Sub(group.created) > maxAge {
		c.removeLocked(key)
		return booru.Result{}, false
	}
	group.used = time.Now()
	result, ok := group.batches[batch]
	if !ok {
		return booru.Result{}, false
	}
	result.Posts = cloneBooruPosts(result.Posts)
	return result, true
}

func (c *booruSearchCache) put(key, batch string, started time.Time, result booru.Result) {
	if c == nil {
		return
	}
	size := booruPostsSize(result.Posts)
	if size > c.max/4 {
		return
	}
	result.Posts = cloneBooruPosts(result.Posts)
	c.mu.Lock()
	defer c.mu.Unlock()
	group := c.groups[key]
	if group == nil {
		group = &booruSearchGroup{created: started, batches: map[string]booru.Result{}, bytes: booruSearchGroupBytes + len(key)}
		c.bytes += group.bytes
		c.groups[key] = group
	}
	if old, ok := group.batches[batch]; ok {
		oldSize := booruPostsSize(old.Posts)
		group.bytes -= oldSize
		c.bytes -= oldSize
	}
	group.batches[batch] = result
	group.used = time.Now()
	group.bytes += size
	c.bytes += size
	for other, value := range c.groups {
		if value.expired(time.Now()) {
			c.removeLocked(other)
		}
	}
	for c.bytes > c.max {
		oldest := ""
		for other, value := range c.groups {
			if oldest == "" || value.used.Before(c.groups[oldest].used) {
				oldest = other
			}
		}
		c.removeLocked(oldest)
	}
}

// Later steps write into posts, tags and attachments, so nothing mutable is
// shared with the cache.
func cloneBooruPosts(posts []booru.Post) []booru.Post {
	out := slices.Clone(posts)
	for i := range out {
		out[i].Tags = slices.Clone(out[i].Tags)
		out[i].PreviousIDs = slices.Clone(out[i].PreviousIDs)
		if out[i].Attachments != nil {
			out[i].Attachments = cloneBooruPosts(out[i].Attachments)
		}
	}
	return out
}

// booruPostsSize estimates memory use: fixed struct sizes plus every string.
func booruPostsSize(posts []booru.Post) int {
	size := 64
	for _, post := range posts {
		size += 640
		for _, value := range []string{
			post.ID, post.SourceID, post.PostURL, post.PreviewURL, post.SampleURL, post.OriginalURL,
			post.DirectPreviewURL, post.DirectSampleURL, post.MediaKey, post.MD5, post.Rating, post.Format,
			post.RemoteID, post.Title, post.Author, post.AuthorID, post.Filename, post.CreatedAt, post.ChangedAt,
			post.MediaNotice,
		} {
			size += len(value)
		}
		for _, id := range post.PreviousIDs {
			size += 16 + len(id)
		}
		for _, tag := range post.Tags {
			size += 80 + len(tag.Name) + len(tag.Category) + len(tag.Label) + len(tag.CanonicalName) + len(tag.IdentityID)
		}
		if len(post.Attachments) > 0 {
			size += booruPostsSize(post.Attachments)
		}
	}
	return size
}
