package api

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/stashapp/stash/pkg/booru"
)

const booruDisplayMaxLimit = 250

// One request looks through at most this many site pages, or this long, and
// then returns what it found and where to continue.
const (
	booruFillRoundPages = 32
	booruFillRoundTime  = 8 * time.Second
	// X bills or limits each read, so its rounds stay short.
	booruFillMeteredRoundPages = 8
)

func booruFillRound(engine string) int {
	switch engine {
	case "twitter", "xweb", "nitter":
		return booruFillMeteredRoundPages
	}
	return booruFillRoundPages
}

type booruPageFilters struct {
	media          string
	hideAI         bool
	hideBlocked    bool
	hideIgnored    bool
	excludeIgnored func(context.Context, []booru.Post) ([]booru.Post, error)
	// minFavorites hides archive (Pawchive, Kemono) posts whose creator has
	// fewer directory favorites. Creators missing from the directory stay.
	minFavorites     int
	creatorFavorites func(booru.Post) (int, bool)
	// resume continues an unfinished page from an earlier round.
	resume *booru.Scan
}

const booruMaxMinFavorites = 1000000

func (f booruPageFilters) keep(post booru.Post) bool {
	if f.media != "" && booruPostMedia(post) != f.media {
		return false
	}
	if f.minFavorites > 0 && f.creatorFavorites != nil {
		if favorites, ok := f.creatorFavorites(post); ok && favorites < f.minFavorites {
			return false
		}
	}
	if f.hideAI {
		if post.AIDisclosed {
			return false
		}
		for _, tag := range post.Tags {
			if strings.ToLower(strings.NewReplacer("-", "_", " ", "_").Replace(tag.Name)) == "ai_generated" {
				return false
			}
		}
	}
	return true
}

func booruPostMedia(post booru.Post) string {
	switch strings.ToLower(post.Format) {
	case "mp4", "webm", "mkv", "mov", "avi", "m4v":
		return "videos"
	case "jpg", "jpeg", "png", "gif", "apng", "webp", "avif", "jxl", "bmp", "tiff":
		return "images"
	}
	return "unknown"
}

// Fill a virtual page after filtering, never repeating borrowed posts on the
// next page. Providers retain their original 50-post request limit. A page that
// needs more site pages than one round allows is returned unfinished with Scan
// set; the next round returns only the posts it adds.
func fillBooruPage(ctx context.Context, source booru.Source, page, limit int, filters booruPageFilters, load func(context.Context, int, int) (booru.Result, error)) (booru.Result, error) {
	if page < 1 || page > booru.MaxPage || limit < 1 || limit > booruDisplayMaxLimit {
		return booru.Result{}, &booru.Error{Code: "invalid-page", Message: "Page must be 1–750 and displayed page size 1–250."}
	}
	firstIndex := (page - 1) * limit
	lastIndex := firstIndex + limit
	if filters.resume != nil && filters.resume.Eligible >= lastIndex {
		return booru.Result{}, &booru.Error{Code: "invalid-page", Message: "This page was already filled. Search again."}
	}
	upstreamPage, eligible := 1, 0
	if (!filters.hideBlocked || len(source.BlacklistTags) == 0) && filters.media == "" && !filters.hideAI && !filters.hideIgnored && filters.minFavorites == 0 {
		upstreamPage = firstIndex/booru.MaxLimit + 1
		eligible = (upstreamPage - 1) * booru.MaxLimit
	}
	if upstreamPage > booru.MaxPage {
		return booru.Result{SourceID: source.ID, Page: page, Limit: limit, Posts: []booru.Post{}}, nil
	}
	if filters.resume != nil {
		upstreamPage, eligible = filters.resume.Page, filters.resume.Eligible
	}
	out := booru.Result{SourceID: source.ID, Page: page, Limit: limit, Posts: make([]booru.Post, 0, limit)}
	unfinished := func() booru.Result {
		out.HasMore = true
		out.Scan = &booru.Scan{Page: upstreamPage, Eligible: eligible}
		return out
	}
	started, roundPages := time.Now(), booruFillRound(source.Engine)
	// New uploads push posts onto the next provider page, so pages read at
	// different times can repeat one. Show it once.
	seen := map[string]bool{}
	for pages := 0; upstreamPage <= booru.MaxPage; pages++ {
		if pages >= roundPages || (pages > 0 && time.Since(started) > booruFillRoundTime) {
			return unfinished(), nil
		}
		if err := ctx.Err(); err != nil {
			return booru.Result{}, err
		}
		batch, err := load(ctx, upstreamPage, booru.MaxLimit)
		if err != nil {
			// Keep what this round read. The next round asks for the failed
			// site page first and reports the error if it is still there.
			if pages > 0 && ctx.Err() == nil {
				return unfinished(), nil
			}
			return booru.Result{}, err
		}
		out.FetchedAt = batch.FetchedAt
		if out.SearchNotice == "" {
			out.SearchNotice = batch.SearchNotice
		}
		if filters.hideBlocked {
			batch = source.FilterBlacklisted(batch)
			out.BlacklistedCount += batch.BlacklistedCount
		}
		if filters.hideIgnored && filters.excludeIgnored != nil && len(batch.Posts) > 0 {
			batch.Posts, err = filters.excludeIgnored(ctx, batch.Posts)
			if err != nil {
				return booru.Result{}, err
			}
		}
		if filters.creatorFavorites != nil {
			for i := range batch.Posts {
				if favorites, ok := filters.creatorFavorites(batch.Posts[i]); ok {
					batch.Posts[i].CreatorFavorites = &favorites
				}
			}
		}
		for i, post := range batch.Posts {
			if !filters.keep(post) || seen[post.ID] {
				continue
			}
			seen[post.ID] = true
			if eligible >= firstIndex {
				out.Posts = append(out.Posts, post)
			}
			eligible++
			if eligible == lastIndex {
				out.HasMore = batch.HasMore
				for _, remaining := range batch.Posts[i+1:] {
					if filters.keep(remaining) && !seen[remaining.ID] {
						out.HasMore = true
						break
					}
				}
				return out, nil
			}
		}
		if !batch.HasMore {
			return out, nil
		}
		upstreamPage++
	}
	return out, nil
}

// Avoid rescanning from provider page 1 when a source has no Ignore marks.
func (rs booruBrowserRoutes) booruHasIgnored(ctx context.Context, source booru.Source) (bool, error) {
	if rs.repository.BooruReview == nil {
		return false, nil
	}
	checker, ok := rs.repository.BooruReview.(interface {
		HasIgnored(context.Context, string) (bool, error)
	})
	if !ok {
		// Unknown implementations retain exact filtered-offset semantics.
		return true, nil
	}
	var exists bool
	err := rs.repository.WithReadTxn(ctx, func(tx context.Context) error {
		var queryErr error
		exists, queryErr = checker.HasIgnored(tx, source.Instance())
		return queryErr
	})
	return exists, err
}

// Filter saved ignored review records before counting visible page slots.
func (rs booruBrowserRoutes) booruUnignored(ctx context.Context, source booru.Source, posts []booru.Post) ([]booru.Post, error) {
	if rs.repository.BooruReview == nil {
		return posts, nil
	}
	ids := make([]string, len(posts))
	for i := range posts {
		ids[i] = posts[i].ID
	}
	var ignored map[string]bool
	err := rs.repository.WithReadTxn(ctx, func(tx context.Context) error {
		states, err := rs.repository.BooruReview.Read(tx, source.Instance(), ids)
		if err != nil {
			return err
		}
		ignored = make(map[string]bool, len(states))
		for _, state := range states {
			if state.IgnoredAt != "" {
				ignored[state.PostID] = true
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	kept := make([]booru.Post, 0, len(posts))
	for _, post := range posts {
		if !ignored[post.ID] {
			kept = append(kept, post)
		}
	}
	return kept, nil
}

// Filled search params are kept separate from regular provider pagination, so
// legacy API consumers continue to use the 1–50 upstream page size.
func booruPageRequestFilters(q url.Values) (bool, booruPageFilters, bool) {
	fill := q.Get("fill") == "1"
	if (q.Has("fill") && (!fill || len(q["fill"]) != 1)) || len(q["media"]) > 1 || len(q["ai"]) > 1 || len(q["ignored"]) > 1 || len(q["minfav"]) > 1 || len(q["limit"]) > 1 || len(q["page"]) > 1 || len(q["scan"]) > 1 {
		return false, booruPageFilters{}, false
	}
	f := booruPageFilters{media: q.Get("media"), hideAI: q.Get("ai") == "hide", hideIgnored: q.Get("ignored") == "hide"}
	if f.media != "" && f.media != "images" && f.media != "videos" {
		return false, f, false
	}
	if (q.Has("ai") && !f.hideAI) || (q.Has("ignored") && !f.hideIgnored) {
		return false, f, false
	}
	if raw := q.Get("minfav"); q.Has("minfav") {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > booruMaxMinFavorites || strconv.Itoa(n) != raw {
			return false, f, false
		}
		f.minFavorites = n
	}
	if q.Has("scan") {
		if f.resume = parseBooruScan(q.Get("scan")); f.resume == nil || !fill {
			return false, f, false
		}
	}
	if !fill && (f.media != "" || f.hideAI || f.hideIgnored || f.minFavorites > 0) {
		return false, f, false
	}
	return fill, f, true
}

// parseBooruScan reads "sitePage.keptPosts", as sent back by the browser.
func parseBooruScan(raw string) *booru.Scan {
	first, second, _ := strings.Cut(raw, ".")
	page, pageErr := strconv.Atoi(first)
	eligible, eligibleErr := strconv.Atoi(second)
	if pageErr != nil || eligibleErr != nil || page < 2 || page > booru.MaxPage || eligible < 0 || eligible > (page-1)*booru.MaxLimit || fmt.Sprintf("%d.%d", page, eligible) != raw {
		return nil
	}
	return &booru.Scan{Page: page, Eligible: eligible}
}

// archiveFavoritesFilter turns on the minimum-favorites filter for archive
// searches. It loads the artist directory first (shared and cached for an
// hour) and is off for creator: searches, where the artist was chosen.
func (rs booruBrowserRoutes) archiveFavoritesFilter(ctx context.Context, source booru.Source, query string, filters *booruPageFilters) error {
	if filters.minFavorites == 0 {
		return nil
	}
	directory, ok := rs.client.(interface {
		LoadCreatorDirectory(context.Context, booru.Source) error
		CachedCreatorFavorites(booru.Source, string, string) (int, bool)
	})
	if !ok || !booru.ArchiveCreatorEngine(source.Engine) || strings.HasPrefix(strings.TrimSpace(query), "creator:") {
		filters.minFavorites = 0
		return nil
	}
	if err := directory.LoadCreatorDirectory(ctx, source); err != nil {
		return err
	}
	filters.creatorFavorites = func(post booru.Post) (int, bool) {
		service, id, found := strings.Cut(post.Author, "/")
		if !found || id == "" || id != post.AuthorID {
			return 0, false
		}
		return directory.CachedCreatorFavorites(source, service, id)
	}
	return nil
}
