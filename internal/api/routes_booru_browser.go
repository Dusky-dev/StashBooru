package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/booru"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/models"
)

type booruBrowserClient interface {
	Search(context.Context, booru.Source, string, int, int) (booru.Result, error)
	FetchMedia(context.Context, booru.Source, booru.MediaRequest, io.Writer) (booru.MediaInfo, error)
}

// These routes share the server's normal authentication. They never modify the
// catalogue without import review, or accept an arbitrary URL from the browser.
type booruBrowserRoutes struct {
	repository   models.Repository
	configPath   string
	client       booruBrowserClient
	jobs         *job.Manager
	downloads    *manager.DownloadStore
	libraryRoots func() []string
	uiConfig     func() map[string]interface{}
	importFile   func(context.Context, string, booru.Source, booru.Post, bool, *job.Progress) (booruLibraryResult, error)
	searches     *booruSearchCache
	// downloadIndex remembers which posts were downloaded.
	downloadIndex *booruDownloadIndex
	autoTagImage  func(context.Context, int, bool, bool) error
	// iconDir caches site icons; fetchIcon replaces the network in tests.
	iconDir   string
	fetchIcon func(context.Context, booru.Source) ([]byte, string, error)
}

func (rs booruBrowserRoutes) sources() ([]booru.Source, error) {
	file, err := os.Open(filepath.Join(rs.configPath, "booru-browser.json"))
	if errors.Is(err, os.ErrNotExist) {
		return booru.Configure(nil)
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		return nil, errors.New("cannot read booru sources configuration")
	}
	return booru.Configure(data)
}

func (rs booruBrowserRoutes) Sources(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	sources, err := rs.sources()
	if err != nil {
		writeBooruError(w, http.StatusInternalServerError, "configuration", "Cannot load booru-browser.json. Check the server configuration; credentials are never returned here.")
		return
	}
	public := make([]booru.PublicSource, 0, len(sources))
	for _, source := range sources {
		public = append(public, source.Public())
	}
	writeVisualSimilarityJSON(w, public)
}

func (rs booruBrowserRoutes) Search(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	query := r.URL.Query()
	blacklistMode := query["blacklist"]
	if len(blacklistMode) != 0 && (len(blacklistMode) != 1 || blacklistMode[0] != "show") {
		writeBooruError(w, http.StatusBadRequest, "invalid-query", "Invalid blacklist filter.")
		return
	}
	// Refresh asks the site again instead of using a remembered search.
	// Continuing an unfinished page never starts over.
	resuming := query.Has("scan")
	refresh := query.Get("refresh") == "1" && !resuming
	page, err := strconv.Atoi(query.Get("page"))
	if query.Get("page") == "" {
		page, err = 1, nil
	}
	limit := 24
	if raw := query.Get("limit"); raw != "" {
		var limitErr error
		limit, limitErr = strconv.Atoi(raw)
		if limitErr != nil {
			err = limitErr
		}
	}
	fill, filters, valid := booruPageRequestFilters(query)
	if !valid || err != nil || limit < 1 || (fill && limit > booruDisplayMaxLimit) || (!fill && limit > booru.MaxLimit) || booru.ValidateQuery(query.Get("q"), page, min(limit, booru.MaxLimit)) != nil {
		writeBooruError(w, http.StatusBadRequest, "invalid-query", "Use a query of at most 1024 bytes, a page from 1–750 and page size from 1–250 in filled mode (1–50 otherwise).")
		return
	}
	sources, err := rs.sources()
	if err != nil {
		writeBooruError(w, http.StatusInternalServerError, "configuration", "Cannot load booru-browser.json. Check the server configuration.")
		return
	}
	for _, source := range sources {
		if source.ID != query.Get("source") {
			continue
		}
		options := booru.SearchOptions{Sort: query.Get("sort"), Rating: query.Get("rating")}
		if !options.Validate() {
			writeBooruError(w, 400, "invalid-query", "Invalid sort or rating filter.")
			return
		}
		// providerPosts counts posts the provider returned before any
		// local filter, so an empty page caused by filters is not retried.
		providerPosts, asked := 0, 0
		searchQuery := query.Get("q")
		started, maxAge := time.Now(), booruSearchMaxAge
		// A refill after Ignore keeps the posts already on screen.
		if page == 1 && !resuming && query.Get("keep") != "1" {
			maxAge = booruSearchFreshFor
		}
		refreshed := map[string]bool{}
		fetch := func(ctx context.Context, providerPage, providerLimit int) (booru.Result, error) {
			key := booruSearchKey(source, searchQuery, options)
			batch := fmt.Sprintf("%d/%d", providerPage, providerLimit)
			if refresh && !refreshed[key] {
				refreshed[key] = true
				rs.searches.drop(key)
			}
			if remembered, ok := rs.searches.get(key, batch, started, maxAge); ok {
				providerPosts += len(remembered.Posts)
				return remembered, nil
			}
			asked++
			var result booru.Result
			var err error
			if filtered, ok := rs.client.(interface {
				SearchFiltered(context.Context, booru.Source, string, int, int, booru.SearchOptions) (booru.Result, error)
			}); ok {
				result, err = filtered.SearchFiltered(ctx, source, searchQuery, providerPage, providerLimit, options)
			} else if options.Sort != "" || options.Rating != "" {
				return booru.Result{}, &booru.Error{Code: "unsupported-filter", Message: "Filters unavailable for this source."}
			} else {
				result, err = rs.client.Search(ctx, source, searchQuery, providerPage, providerLimit)
			}
			providerPosts += len(result.Posts)
			if err == nil {
				rs.searches.put(key, batch, started, result)
			}
			return result, err
		}
		if fill {
			filters.hideBlocked = len(blacklistMode) == 0
			if filters.hideIgnored {
				var marked bool
				marked, err = rs.booruHasIgnored(r.Context(), source)
				if !marked {
					filters.hideIgnored = false
				} else {
					filters.excludeIgnored = func(ctx context.Context, posts []booru.Post) ([]booru.Post, error) {
						return rs.booruUnignored(ctx, source, posts)
					}
				}
			}
			if err == nil {
				err = rs.archiveFavoritesFilter(r.Context(), source, searchQuery, &filters)
			}
		}
		run := func() (booru.Result, error) {
			if fill {
				return fillBooruPage(r.Context(), source, page, limit, filters, fetch)
			}
			return fetch(r.Context(), page, limit)
		}
		var result booru.Result
		if err == nil {
			result, err = run()
		}
		// Words typed with spaces or commas ("kaguya shinomiya, black_shirt")
		// find nothing on tag sites. Retry the first page in the site's tag
		// format, then with name words reversed; the UI keeps using the
		// query that worked for later pages.
		if err == nil && page == 1 && !resuming && providerPosts == 0 && query.Get("rewrite") != "0" && source.SupportsQueryRewrite() {
			original := searchQuery
			var known func(string) bool
			if index := rs.readyAutoTagCatalog(source); index != nil {
				known = func(name string) bool { return index.Category(name) != "" }
			}
			for _, candidate := range booru.QueryRewrites(original, known) {
				if r.Context().Err() != nil {
					break
				}
				searchQuery = candidate
				retried, retryErr := run()
				if retryErr != nil {
					// Keep the original empty result; a rate limit or
					// outage on a guess should not replace it with an error.
					break
				}
				if providerPosts > 0 {
					result = retried
					result.RewrittenQuery = candidate
					notice := fmt.Sprintf("No posts matched “%s”. Showing results for “%s” instead.", strings.Join(strings.Fields(original), " "), candidate)
					if result.SearchNotice != "" {
						notice += " " + result.SearchNotice
					}
					result.SearchNotice = notice
					break
				}
			}
		}
		if err != nil {
			failure := &booru.Error{Code: "unavailable", Message: "Provider search failed."}
			var providerError *booru.Error
			if errors.As(err, &providerError) {
				failure = providerError
			}
			status := http.StatusBadGateway
			if failure.Code == "invalid-query" || failure.Code == "invalid-page" || failure.Code == "unsupported-filter" || failure.Code == "unsupported-query" {
				status = http.StatusBadRequest
			}
			if failure.Code == "rate-limited" {
				status = http.StatusTooManyRequests
			}
			if failure.RetryAfter > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(failure.RetryAfter))
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			writeVisualSimilarityJSON(w, failure)
			return
		}
		if result.Scan != nil {
			result.Scan.Asked = asked
		}
		// A single archive post may contain hundreds of supported media
		// attachments. Rejecting the whole search page at 256 items hides
		// otherwise valid results. Provider post/page parsing remains bounded,
		// and the inspector renders attachments incrementally.
		// Exclude blacklisted posts before categorizing or granting preview media keys.
		// An explicit browser toggle can temporarily reveal saved blacklist entries.
		if !fill && len(blacklistMode) == 0 {
			result = source.FilterBlacklisted(result)
		}
		// Archive cards show the artist's favorites whenever the directory is
		// already cached (opened via the Artists page or the slop filter),
		// including results served from a search cache. Never fetches.
		if annotator, ok := rs.client.(interface {
			AnnotateCreatorFavorites(booru.Source, []booru.Post)
		}); ok {
			annotator.AnnotateCreatorFavorites(source, result.Posts)
		}
		result.CategoryStatus, result.TypesPending = rs.typeBooruPosts(r.Context(), source, result.Posts)
		// Retain full post tags in short-lived download keys only when the
		// server setting is enabled; do not retain them for ordinary browsing.
		prefs, prefsErr := rs.downloadSettings()
		captureDownloadTags := prefsErr == nil && prefs.ImportTags
		rs.captureIdentityPosts(r.Context(), source, result.Posts)
		for i := range result.Posts {
			result.Posts[i] = publicBooruPost(source, result.Posts[i], captureDownloadTags)
		}

		writeVisualSimilarityJSON(w, result)
		return
	}
	writeBooruError(w, http.StatusBadRequest, "unknown-source", "Choose an enabled source from the server's source list.")
}

// liveTagTypes says whether this source's tag API is worth asking while
// browsing. Rule34 and gelbooru.com refuse it without a key. Other
// Gelbooru-family sites are asked only for opt-in native imports: some, such
// as Safebooru.org, ignore the name list.
func (rs booruBrowserRoutes) liveTagTypes(source booru.Source) bool {
	if source.Engine != "gelbooru" {
		return false
	}
	if source.IsRule34() || isGelbooruCom(source) {
		return source.APIKey != "" && source.UserID != ""
	}
	prefs, err := rs.downloadSettings()
	return err == nil && prefs.ImportTags
}

// typeBooruPosts types a page's tags from what the server already knows, so
// posts are never held back by lookups. pending says TagTypes may find more.
func (rs booruBrowserRoutes) typeBooruPosts(ctx context.Context, source booru.Source, posts []booru.Post) (status string, pending bool) {
	if known, ok := rs.client.(interface {
		ApplyKnownTagTypes(booru.Source, []booru.Post)
	}); ok {
		known.ApplyKnownTagTypes(source, posts)
	}
	status = rs.applyTagLists(ctx, source, posts)
	return status, hasUntypedTag(posts) && (status == "loading" || rs.liveTagTypes(source))
}

func hasUntypedTag(posts []booru.Post) bool {
	for _, post := range posts {
		for _, tag := range post.Tags {
			if tag.Category == "unknown" {
				return true
			}
		}
	}
	return false
}

// gelbooruTagLookupBudget bounds the extra tag request.
const gelbooruTagLookupBudget = 5 * time.Second

// categorizeBooruPostsWith types provider tags: live Rule34 lookups (and,
// with enrichGelbooru, other Gelbooru-family tag lookups), then the installed
// tag CSV, then the site's automatic community list. It can take seconds, so
// searches use typeBooruPosts and leave this to TagTypes and the MD5 lookup.
func (rs booruBrowserRoutes) categorizeBooruPostsWith(ctx context.Context, source booru.Source, posts []booru.Post, enrichGelbooru bool) string {
	// Load the CSV for lookup prioritization, but DO NOT apply its types
	// until after live Rule34 classification. Older CSV-known tags must
	// not starve CSV-missing tags in the live 100-name lookup budget.
	db, dbErr := rs.tagDatabase(source)
	csvKnows := func(name string) bool {
		if dbErr != nil || db.index == nil {
			return false
		}
		category := db.index.Category(name)
		return category != "" && category != "unknown"
	}
	if source.IsRule34() {
		if categorizer, ok := rs.client.(interface {
			CategorizeRule34TagsPrioritized(context.Context, booru.Source, []booru.Post, func(string) bool)
		}); ok {
			categorizer.CategorizeRule34TagsPrioritized(ctx, source, posts, func(name string) bool {
				return !csvKnows(name)
			})
		} else if categorizer, ok := rs.client.(interface {
			CategorizeRule34Tags(context.Context, booru.Source, []booru.Post)
		}); ok {
			categorizer.CategorizeRule34Tags(ctx, source, posts)
		}
	}

	if source.Engine == "gelbooru" && !source.IsRule34() && enrichGelbooru {
		if categorizer, ok := rs.client.(interface {
			CategorizeGelbooruTagsPrioritized(context.Context, booru.Source, []booru.Post, func(string) bool)
		}); ok {
			// Spend the 100-name lookup on names neither the CSV nor an
			// already loaded community list can type.
			catalog := rs.readyAutoTagCatalog(source)
			lookupCtx, cancel := context.WithTimeout(ctx, gelbooruTagLookupBudget)
			categorizer.CategorizeGelbooruTagsPrioritized(lookupCtx, source, posts, func(name string) bool {
				if csvKnows(name) {
					return false
				}
				if catalog != nil {
					category := catalog.Category(name)
					return category == "" || category == "unknown"
				}
				return true
			})
			cancel()
		}
	}

	return rs.applyTagLists(ctx, source, posts)
}

// applyTagLists types tags still unknown from the installed CSV, then from the
// site's community list, which it starts loading if needed.
func (rs booruBrowserRoutes) applyTagLists(ctx context.Context, source booru.Source, posts []booru.Post) string {
	db, dbErr := rs.tagDatabase(source)
	// Confirmed live categories and provider types win. User-installed
	// CSV fills in only unresolved names, even when live API is blocked.
	if dbErr == nil {
		applyBooruTagCSV(db, posts)
	}
	if _, ok := autoTagCatalogFor(source); !ok {
		return ""
	}
	if !hasUntypedTag(posts) || ctx.Err() != nil {
		return ""
	}
	// The community list remains the last resort, never a reason to
	// suppress live lookups or invalidate an installed CSV.
	index, status := rs.autoTagCatalog(source)
	if index != nil {
		for i := range posts {
			for j, tag := range posts[i].Tags {
				if tag.Category == "unknown" {
					if category := index.Category(tag.Name); category != "" && category != "unknown" {
						posts[i].Tags[j].Category = category
					}
				}
			}
		}
	}
	return status
}

func writeBooruError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	writeVisualSimilarityJSON(w, &booru.Error{Code: code, Message: message})
}

// applyBooruTagCSV fills tags still "unknown" from the source's installed tag
// CSV, if one is installed.
func applyBooruTagCSV(db booruTagDatabase, posts []booru.Post) {
	if db.index == nil {
		return
	}
	for i := range posts {
		for j, tag := range posts[i].Tags {
			if tag.Category == "unknown" {
				if category := db.index.Category(tag.Name); category != "" && category != "unknown" {
					posts[i].Tags[j].Category = category
				}
			}
		}
	}
}
