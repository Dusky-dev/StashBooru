package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/stashapp/stash/pkg/models"
)

const (
	// identityGroupScanLimit bounds the unconnected rows read per request.
	identityGroupScanLimit = 50000
	identityGroupsPerPage  = 25
	// identityGroupRowLimit matches the update route's change limit, so one
	// Connect can always send a whole group.
	identityGroupRowLimit = 100
	identityGroupMatches  = 6
)

type identityGroup struct {
	// Key is the shared name key, empty for an unnamed account.
	Key  string `json:"key"`
	Name string `json:"name"`
	// Rows are the group's unconnected source names; More counts any
	// beyond identityGroupRowLimit.
	Rows []models.ProviderIdentity `json:"rows"`
	More int                       `json:"more"`
	// Matches are existing records named exactly Key that no row in the
	// group has rejected; RejectedMatches counts the rejected ones.
	Matches         []models.IdentityCandidate `json:"matches"`
	RejectedMatches int                        `json:"rejectedMatches"`
	sortKey         string
}

// identityGroupName returns a row's grouping key and display name. An
// account whose label is only its ID is never grouped: the same number on
// two sites is not the same creator.
func identityGroupName(row models.ProviderIdentity) (key, name string) {
	if row.Form == "account" && row.Label == row.Target {
		return "", ""
	}
	key = models.IdentityNameKey(row.Label, row.Kind)
	name = strings.Join(strings.Fields(strings.ReplaceAll(row.Label, "_", " ")), " ")
	if row.Kind == "artist" && strings.HasSuffix(strings.ToLower(name), "(artist)") {
		name = strings.TrimSpace(name[:len(name)-len("(artist)")])
	}
	return key, name
}

// IdentityGroups lists a kind's unconnected source names grouped by name
// across sites, each with its exact-name suggestions. Nothing is linked
// here; the page sends a Connect through /identities/update.
func (rs booruBrowserRoutes) IdentityGroups(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	kind, query, after := q.Get("kind"), q.Get("q"), q.Get("after")
	if rs.repository.ProviderIdentity == nil || !models.IdentityKind(kind) || len(query) > 200 || len(after) > 300 {
		identityError(w, models.ErrIdentityInvalid)
		return
	}
	var groups []*identityGroup
	total, truncated := 0, false
	next := ""
	err := rs.repository.WithReadTxn(r.Context(), func(ctx context.Context) error {
		rows, err := rs.repository.ProviderIdentity.Unresolved(ctx, kind, query, identityGroupScanLimit+1)
		if err != nil {
			return err
		}
		if len(rows) > identityGroupScanLimit {
			rows, truncated = rows[:identityGroupScanLimit], true
		}
		byKey := map[string]*identityGroup{}
		all := []*identityGroup{}
		for _, row := range rows {
			key, name := identityGroupName(row)
			sortKey := "0" + key
			if key == "" {
				sortKey = fmt.Sprintf("1%020d", row.ID)
			}
			group := byKey[sortKey]
			if group == nil {
				group = &identityGroup{Key: key, Name: name, Rows: []models.ProviderIdentity{}, Matches: []models.IdentityCandidate{}, sortKey: sortKey}
				byKey[sortKey] = group
				all = append(all, group)
			} else if row.Form == "account" && name != "" {
				// A creator's own display name reads better than a tag.
				group.Name = name
			}
			if len(group.Rows) < identityGroupRowLimit {
				group.Rows = append(group.Rows, row)
			} else {
				group.More++
			}
		}
		sort.Slice(all, func(i, j int) bool { return all[i].sortKey < all[j].sortKey })
		total = len(all)
		start := sort.Search(len(all), func(i int) bool { return all[i].sortKey > after })
		end := min(start+identityGroupsPerPage, len(all))
		groups = all[start:end]
		if end < len(all) {
			next = groups[len(groups)-1].sortKey
		}
		for _, group := range groups {
			if group.Key == "" {
				continue
			}
			ids := make([]int64, len(group.Rows))
			for i, row := range group.Rows {
				ids[i] = row.ID
			}
			matches, err := rs.repository.ProviderIdentity.ExactMatches(ctx, kind, group.Key, ids, identityGroupMatches)
			if err != nil {
				return err
			}
			for _, match := range matches {
				if match.Rejected {
					group.RejectedMatches++
				} else {
					group.Matches = append(group.Matches, match)
				}
			}
		}
		return nil
	})
	if err != nil {
		identityError(w, err)
		return
	}
	if groups == nil {
		groups = []*identityGroup{}
	}
	writeVisualSimilarityJSON(w, map[string]any{"groups": groups, "next": next, "total": total, "truncated": truncated})
}
