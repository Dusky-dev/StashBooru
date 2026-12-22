package api

import (
	"context"
	"errors"
	"github.com/stashapp/stash/pkg/models"
	"net/http"
	"strconv"
	"time"

	"github.com/stashapp/stash/pkg/booru"
)

func (rs booruBrowserRoutes) Creators(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	source, ok := rs.tagSource(r)
	if !ok {
		writeBooruError(w, 409, "source", "Source changed. Reload sources before searching artists.")
		return
	}
	page := 1
	var err error
	if raw := r.URL.Query().Get("page"); raw != "" {
		page, err = strconv.Atoi(raw)
	}
	q := r.URL.Query()
	options := booru.CreatorListOptions{Query: q.Get("q"), Service: q.Get("service"), Sort: q.Get("sort"), Page: page}
	// Without sort or service, keep the original name-search contract: a
	// 2–128 byte name, alphabetical. The Artists page passes sort to browse
	// every artist.
	browse := q.Has("sort") || q.Has("service")
	if !browse && options.Sort == "" {
		options.Sort = "name"
	}
	if err != nil || len(q["q"]) > 1 || len(q["sort"]) > 1 || len(q["service"]) > 1 || !booru.ValidateCreatorList(options) || (!browse && !booru.ValidateCreatorQuery(options.Query, page)) {
		writeBooruError(w, 400, "invalid-query", "Enter an artist name, creator tag or profile link of 2–128 bytes.")
		return
	}
	var result booru.CreatorResult
	if client, ok := rs.client.(interface {
		ListCreators(context.Context, booru.Source, booru.CreatorListOptions) (booru.CreatorResult, error)
	}); ok {
		result, err = client.ListCreators(r.Context(), source, options)
	} else if client, ok := rs.client.(interface {
		SearchCreators(context.Context, booru.Source, string, int) (booru.CreatorResult, error)
	}); ok && !browse {
		result, err = client.SearchCreators(r.Context(), source, options.Query, page)
	} else {
		writeBooruError(w, 400, "unsupported-query", "Artist directory search is unavailable.")
		return
	}
	if err != nil {
		var failure *booru.Error
		if !errors.As(err, &failure) {
			writeBooruError(w, 502, "unavailable", "Artist directory could not be loaded.")
			return
		}
		status := http.StatusBadGateway
		if failure.Code == "unsupported-query" || failure.Code == "invalid-query" {
			status = http.StatusBadRequest
		}
		if failure.Code == "rate-limited" {
			status = http.StatusTooManyRequests
			if failure.RetryAfter > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(failure.RetryAfter))
			}
		}
		writeBooruError(w, status, failure.Code, failure.Message)
		return
	}
	if _, ok = rs.tagSource(r); !ok {
		writeBooruError(w, 409, "source", "Source changed during artist search. Reload sources.")
		return
	}
	if rs.repository.ProviderIdentity != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		_ = rs.repository.WithTxn(ctx, func(ctx context.Context) error {
			observations := []models.IdentityObservation{}
			for _, creator := range result.Creators {
				if creator.Name == "" {
					continue // looked up by tag, but its name is unknown
				}
				observations = append(observations, identityObservation(source, "artist", "creator:"+creator.Service+":"+creator.ID, creator.Name, "", 2))
				if len(observations) == 50 {
					break
				}
			}
			_, err := rs.repository.ProviderIdentity.Observe(ctx, observations)
			return err
		})
	}
	writeVisualSimilarityJSON(w, result)
}
