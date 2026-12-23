package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stashapp/stash/pkg/booru"
)

type booruMediaSnapshot struct {
	Source, Instance string
	Post             booru.Post
	DownloadTags     []booru.Tag
	// Untyped keeps names whose type was still being looked up, so artists
	// found later reach downloads and favorites.
	Untyped []booru.Tag
	Created time.Time
}

// The maximum API page has 50 posts; archive posts can have up to 200
// attachments each. Keep enough media keys to access an entire page, not
// only the first few hundred media files. Oldest keys expire first.
const booruSnapshotCapacity = 16384
const booruSnapshotTTL = 30 * time.Minute

type booruSnapshotOrder struct {
	token   string
	created time.Time
}

// Thumbnails keep their address while the same post is shown again, so the
// browser can reuse them.
const booruPreviewCacheControl = "private, max-age=3600"

var booruMediaSecret = sync.OnceValue(func() []byte {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil
	}
	return secret
})

// booruMediaToken is an unguessable key that stays the same for the same
// source settings, post content and captured tags until the server restarts.
func booruMediaToken(source booru.Source, post booru.Post, downloadTags []booru.Tag, names []string) string {
	secret := booruMediaSecret()
	if secret == nil {
		return ""
	}
	// These change without changing what the key grants.
	post.Score, post.CreatorFavorites, post.Favorite = 0, nil, false
	captured := downloadTags != nil
	if source.Engine == "gelbooru" {
		// Tag types can be found after the post was shown. That must not give
		// its thumbnail a new address, so only the names count.
		names = slices.Clone(names)
		slices.Sort(names)
		post.Tags, downloadTags = nil, nil
	} else {
		names = nil
	}
	data, err := json.Marshal(struct {
		Source, Original string
		Previous         []string
		Post             booru.Post
		Captured         bool
		Tags             []booru.Tag
		Names            []string
	}{booruSourceDigest(source), post.OriginalURL, post.PreviousIDs, post, captured, downloadTags, names})
	if err != nil {
		return ""
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(data)
	return hex.EncodeToString(mac.Sum(nil)[:24])
}

var booruSnapshots = struct {
	sync.Mutex
	entries map[string]booruMediaSnapshot
	order   []booruSnapshotOrder
	start   int
}{entries: map[string]booruMediaSnapshot{}}

func rememberBooruPost(source booru.Source, post booru.Post, captureTags ...bool) string {
	var downloadTags []booru.Tag
	if len(captureTags) > 0 && captureTags[0] {
		// A bounded server-side copy of the provider-validated search tags.
		// Never accept user-supplied tags from the download request.
		downloadTags = boundedBooruDownloadTags(post.Tags)
	}
	// Keep a bounded taxonomy projection for filenames and saved favorites.
	core, untyped, names := []booru.Tag{}, []booru.Tag{}, []string{}
	for _, tag := range post.Tags {
		names = append(names, tag.Name)
		if source.Engine == "gelbooru" && tag.Category == "unknown" && len(untyped) < 256 && len(tag.Name) <= 200 {
			untyped = append(untyped, tag)
		}
	}
	for _, tag := range post.Tags {
		if len(core) >= 64 {
			break
		}
		if (tag.Category == "artist" || tag.Category == "character" || tag.Category == "copyright") && len(tag.Name) <= 200 && len(tag.Label) <= 200 {
			core = append(core, tag)
		}
	}
	post.Tags = core
	refs := []booru.Post{}
	for _, asset := range post.Attachments {
		refs = append(refs, booru.Post{ID: asset.ID, MediaKey: asset.MediaKey})
	}
	post.Attachments = refs
	post.MediaKey = ""
	token := booruMediaToken(source, post, downloadTags, names)
	if token == "" {
		return ""
	}
	booruSnapshots.Lock()
	defer booruSnapshots.Unlock()
	now := time.Now()
	// FIFO eviction avoids scanning thousands of media keys for every
	// attachment on a large Pawchive or Kemono page.
	for booruSnapshots.start < len(booruSnapshots.order) {
		first := booruSnapshots.order[booruSnapshots.start]
		item, ok := booruSnapshots.entries[first.token]
		if ok && !item.Created.Equal(first.created) {
			// Issued again since; a later order entry covers it.
			booruSnapshots.start++
			continue
		}
		if ok && now.Sub(item.Created) <= booruSnapshotTTL && len(booruSnapshots.entries) < booruSnapshotCapacity {
			break
		}
		delete(booruSnapshots.entries, first.token)
		booruSnapshots.start++
	}
	if booruSnapshots.start > 4096 && booruSnapshots.start*2 >= len(booruSnapshots.order) {
		booruSnapshots.order = append([]booruSnapshotOrder(nil), booruSnapshots.order[booruSnapshots.start:]...)
		booruSnapshots.start = 0
	}
	if len(booruSnapshots.order)-booruSnapshots.start > 2*booruSnapshotCapacity {
		// Reused keys leave outdated entries behind; keep the current ones.
		current := make([]booruSnapshotOrder, 0, len(booruSnapshots.entries)+1)
		for _, entry := range booruSnapshots.order[booruSnapshots.start:] {
			if item, ok := booruSnapshots.entries[entry.token]; ok && item.Created.Equal(entry.created) {
				current = append(current, entry)
			}
		}
		booruSnapshots.order, booruSnapshots.start = current, 0
	}
	booruSnapshots.entries[token] = booruMediaSnapshot{Source: source.ID, Instance: source.Instance(), Post: post, DownloadTags: downloadTags, Untyped: untyped, Created: now}
	booruSnapshots.order = append(booruSnapshots.order, booruSnapshotOrder{token, now})
	return token
}

// typeSnapshot adds tag types found since the post was shown. It works on
// copies and asks no site.
func (rs booruBrowserRoutes) typeSnapshot(source booru.Source, post *booru.Post, item *booruMediaSnapshot) {
	if len(item.Untyped) == 0 {
		return
	}
	found := []booru.Post{{Tags: slices.Clone(item.Untyped)}, {Tags: slices.Clone(item.DownloadTags)}}
	_, _ = rs.typeBooruPosts(context.Background(), source, found)
	item.DownloadTags = found[1].Tags
	post.Tags = slices.Clone(post.Tags)
	for _, tag := range found[0].Tags {
		if len(post.Tags) < 64 && (tag.Category == "artist" || tag.Category == "character" || tag.Category == "copyright") {
			post.Tags = append(post.Tags, tag)
		}
	}
}

// lookUpSnapshotTypes asks the site for the tag types a post still lacks, so a
// download or favorite made before the page's own lookup finished keeps its
// artist. Answers are remembered; read the snapshot again afterwards.
func (rs booruBrowserRoutes) lookUpSnapshotTypes(ctx context.Context, key string, budget time.Duration) {
	booruSnapshots.Lock()
	item := booruSnapshots.entries[key]
	booruSnapshots.Unlock()
	if len(item.Untyped) == 0 {
		return
	}
	source, ok := rs.sourceInstance(item.Source, item.Instance)
	if !ok {
		return
	}
	posts := []booru.Post{{ID: item.Post.ID, Tags: slices.Clone(item.Untyped)}}
	ctx, cancel := context.WithTimeout(booru.YieldToSearches(ctx), budget)
	defer cancel()
	if _, pending := rs.typeBooruPosts(ctx, source, posts); pending && rs.liveTagTypes(source) {
		rs.categorizeBooruPostsWith(ctx, source, posts, true)
	}
}

// mediaSnapshot returns what a key grants, with tag types found since.
func (rs booruBrowserRoutes) mediaSnapshot(key string) (booru.Source, booru.Post, bool) {
	return rs.readSnapshot(key, true)
}

func (rs booruBrowserRoutes) readSnapshot(key string, typed bool) (booru.Source, booru.Post, bool) {
	booruSnapshots.Lock()
	item, ok := booruSnapshots.entries[key]
	booruSnapshots.Unlock()
	if !ok || time.Since(item.Created) > booruSnapshotTTL {
		return booru.Source{}, booru.Post{}, false
	}
	shared := booru.SharedLinkSource()
	if item.Source == shared.ID && item.Instance == shared.Instance() {
		if _, err := booru.SharedLinkPost(item.Post.OriginalURL); err == nil {
			return shared, item.Post, true
		}
	}
	sources, err := rs.sources()
	if err != nil {
		return booru.Source{}, booru.Post{}, false
	}
	for _, source := range sources {
		if source.ID == item.Source && source.Instance() == item.Instance {
			post := item.Post
			if typed {
				rs.typeSnapshot(source, &post, &item)
			}
			if len(item.DownloadTags) > 0 {
				post.Tags = item.DownloadTags
			}
			return source, post, true
		}
	}
	return booru.Source{}, booru.Post{}, false
}

func (rs booruBrowserRoutes) Media(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	source, post, ok := rs.readSnapshot(r.URL.Query().Get("key"), false)
	if !ok {
		writeBooruError(w, 410, "expired", "Preview expired or its source changed. Refresh the search.")
		return
	}
	asset := post.PreviewURL
	limit := int64(8 << 20)
	imagesOnly := true
	switch r.URL.Query().Get("kind") {
	case "preview":
	case "sample":
		asset, limit = post.SampleURL, 24<<20
	case "motion":
		switch strings.ToLower(post.Format) {
		case "mp4", "webm", "gif", "apng":
		default:
			writeBooruError(w, 400, "media", "No supported animated preview is available.")
			return
		}
		asset, limit, imagesOnly = post.OriginalURL, 24<<20, false
		if asset == "" || post.Bytes > limit {
			writeBooruError(w, 413, "media", "Animated preview unavailable or over 24 MiB. Use Download or open the remote post.")
			return
		}
	default:
		writeBooruError(w, 400, "media", "Invalid preview kind.")
		return
	}
	var buf bytes.Buffer
	info, err := rs.client.FetchMedia(r.Context(), source, booru.MediaRequest{URL: asset, Limit: limit, ImagesOnly: imagesOnly}, &buf)
	if err != nil {
		writeBooruError(w, 502, "media", err.Error())
		return
	}
	if r.URL.Query().Get("kind") == "preview" {
		w.Header().Set("Cache-Control", booruPreviewCacheControl)
	}
	w.Header().Set("Content-Type", info.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "preview", time.Time{}, bytes.NewReader(buf.Bytes()))
}

// Public responses contain opaque keys and public image fallbacks, never originals.
func publicBooruPost(source booru.Source, post booru.Post, captureTags ...bool) booru.Post {
	shared := booru.SharedLinkSource()
	isShared := source.ID == shared.ID && source.Instance() == shared.Instance()
	if isShared {
		// Only a validated, server-extracted share may bypass Pawchive's CDN
		// allowlist. The original URL (including decryption keys) stays in the
		// private snapshot, never in the public JSON.
		if link, err := booru.SharedLinkPost(post.OriginalURL); err == nil {
			post.OriginalURL = link.OriginalURL
			post.PreviewURL, post.SampleURL = link.PreviewURL, link.SampleURL
		} else {
			post.OriginalURL, post.PreviewURL, post.SampleURL = "", "", ""
		}
	} else {
		post.PreviewURL = source.ApprovedMediaURL(post.PreviewURL)
		post.SampleURL = source.ApprovedMediaURL(post.SampleURL)
		post.OriginalURL = source.ApprovedMediaURL(post.OriginalURL)
	}
	post.DownloadAvailable = post.OriginalURL != "" && post.Format != "folder"
	post.DirectPreviewURL, post.DirectSampleURL = "", ""

	for i, asset := range post.Attachments {
		if len(asset.Tags) == 0 {
			asset.Tags = post.Tags
		}
		assetSource := source
		if asset.SourceID == shared.ID && source.Engine == "pawchive" {
			assetSource = shared
		}
		post.Attachments[i] = publicBooruPost(assetSource, asset, captureTags...)
	}
	post.MediaKey = rememberBooruPost(source, post, captureTags...)
	if u, err := url.Parse(post.PreviewURL); !isShared && err == nil && u.Scheme == "https" && u.RawQuery == "" {
		post.DirectPreviewURL = u.String()
	}
	// Samples promoted from originals must remain behind the bounded
	// server proxy. Do not retry original media directly from the browser
	// after an oversized or rejected proxy request.
	if !isShared && post.SampleURL != "" && post.SampleURL != post.OriginalURL {
		if u, err := url.Parse(post.SampleURL); err == nil && u.Scheme == "https" && u.RawQuery == "" {
			post.DirectSampleURL = u.String()
		}
	}
	if post.PreviewURL != "" {
		post.PreviewURL = "booru-browser/media?key=" + post.MediaKey + "&kind=preview"
	}
	if post.SampleURL != "" {
		post.SampleURL = "booru-browser/media?key=" + post.MediaKey + "&kind=sample"
	}
	return post
}

// SharedOpen redirects only explicit user clicks on opaque, server-issued link
// tokens. Links and access keys never appear in the search API response.
func (rs booruBrowserRoutes) SharedOpen(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	source, post, ok := rs.mediaSnapshot(r.URL.Query().Get("key"))
	if !ok || source.ID != booru.SharedLinkSource().ID {
		writeBooruError(w, http.StatusGone, "expired", "Shared link expired. Reopen the Pawchive post.")
		return
	}
	if _, err := booru.SharedLinkPost(post.OriginalURL); err != nil {
		writeBooruError(w, http.StatusBadRequest, "invalid-link", "Unsupported shared link.")
		return
	}
	http.Redirect(w, r, post.OriginalURL, http.StatusSeeOther)
}
