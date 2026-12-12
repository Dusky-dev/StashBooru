package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/stashapp/stash/pkg/models"
)

// identityAlso is a record linked to a name in a Booru browser search, with
// its names on the other sites.
type identityAlso struct {
	Kind       string                    `json:"kind"`
	Target     string                    `json:"target"`
	EntityID   int                       `json:"entityID"`
	EntityName string                    `json:"entityName"`
	Links      []models.ProviderIdentity `json:"links"`
}

// IdentityAlso finds the linked records among a search's names on one
// site and lists where else each record is linked, so the Booru browser can
// offer "Also on <site> as <name>". It reads only; nothing is observed.
func (rs booruBrowserRoutes) IdentityAlso(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if rs.repository.ProviderIdentity == nil {
		writeVisualSimilarityJSON(w, map[string]any{"items": []identityAlso{}})
		return
	}
	source, ok := rs.tagSource(r)
	if !ok {
		writeBooruError(w, 409, "source", "Source changed. Reload sources.")
		return
	}
	query := r.URL.Query().Get("q")
	if len(query) > 1024 {
		identityError(w, models.ErrIdentityInvalid)
		return
	}
	targets := []string{}
	for _, token := range strings.Fields(query) {
		// Negated, grouped and metatag terms never name a record.
		if strings.ContainsAny(token[:1], "-~(") || strings.Contains(token, ":") && !strings.HasPrefix(token, "creator:") && !strings.HasPrefix(token, "user:") {
			continue
		}
		targets = append(targets, token)
		if len(targets) == 8 {
			break
		}
	}
	items := []identityAlso{}
	err := rs.repository.WithReadTxn(r.Context(), func(ctx context.Context) error {
		store := rs.repository.ProviderIdentity
		seen := map[string]bool{}
		for _, target := range targets {
			for _, kind := range []string{"artist", "character", "copyright"} {
				row, err := store.Lookup(ctx, source.Instance(), kind, identityForm(source, kind, target), target)
				if err != nil {
					return err
				}
				if row == nil || row.EntityID == 0 {
					continue
				}
				key := kind + ":" + strconv.Itoa(row.EntityID)
				if seen[key] {
					continue
				}
				seen[key] = true
				rows, err := store.List(ctx, models.IdentityFilter{Kind: kind, EntityID: row.EntityID, Limit: 51})
				if err != nil {
					return err
				}
				links := []models.ProviderIdentity{}
				for _, link := range rows {
					if link.Instance != source.Instance() {
						links = append(links, link)
					}
				}
				if len(links) > 0 {
					items = append(items, identityAlso{Kind: kind, Target: target, EntityID: row.EntityID, EntityName: row.EntityName, Links: links})
				}
			}
		}
		return nil
	})
	if err != nil {
		identityError(w, err)
		return
	}
	writeVisualSimilarityJSON(w, map[string]any{"items": items})
}
