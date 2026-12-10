//go:build integration

package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stashapp/stash/pkg/booru"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/require"
)

type identityGroupsPage struct {
	Groups []struct {
		Key             string                     `json:"key"`
		Name            string                     `json:"name"`
		Rows            []models.ProviderIdentity  `json:"rows"`
		Matches         []models.IdentityCandidate `json:"matches"`
		RejectedMatches int                        `json:"rejectedMatches"`
	} `json:"groups"`
	Next  string `json:"next"`
	Total int    `json:"total"`
}

func identityTestGroups(t *testing.T, rs booruBrowserRoutes, values url.Values) identityGroupsPage {
	t.Helper()
	w := httptest.NewRecorder()
	rs.IdentityGroups(w, httptest.NewRequest("GET", "/identities/groups?"+values.Encode(), nil))
	require.Equal(t, 200, w.Code, w.Body.String())
	var page identityGroupsPage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	return page
}

func TestProviderIdentityGroupsByNameWithExactSuggestions(t *testing.T) {
	rs, db, _ := identityTestRoutes(t)
	defer db.Close()
	dan, gel, safe := booru.Defaults()[0], booru.Defaults()[2], booru.Defaults()[3]
	a := identityTestObserve(t, rs, dan, "artist", "waligner")
	b := identityTestObserve(t, rs, gel, "artist", "waligner_(artist)")
	c := identityTestObserve(t, rs, safe, "artist", "Waligner")
	identityTestObserve(t, rs, dan, "artist", "zed")
	identityTestObserve(t, rs, dan, "character", "waligner")

	page := identityTestGroups(t, rs, url.Values{"kind": {"artist"}})
	require.Equal(t, 2, page.Total)
	require.Len(t, page.Groups, 2)
	group := page.Groups[0]
	require.Equal(t, "waligner", group.Key)
	require.Len(t, group.Rows, 3, "one group across sites and spellings")
	require.Empty(t, group.Matches, "no record exists yet")

	// Creating Waligner from one site leaves the others suggesting it.
	created := identityTestDecide(t, rs, "create", "artist", []models.IdentityDecision{{ID: a.ID, Version: a.Version}}, "Waligner", 200)[0]
	page = identityTestGroups(t, rs, url.Values{"kind": {"artist"}})
	group = page.Groups[0]
	require.Len(t, group.Rows, 2)
	require.Len(t, group.Matches, 1)
	require.Equal(t, created.EntityID, group.Matches[0].ID)

	// "Not this" for every row moves the record to the rejected count.
	identityTestDecide(t, rs, "reject", "artist", []models.IdentityDecision{
		{ID: b.ID, Version: b.Version, EntityID: created.EntityID},
		{ID: c.ID, Version: c.Version, EntityID: created.EntityID},
	}, "", 200)
	group = identityTestGroups(t, rs, url.Values{"kind": {"artist"}}).Groups[0]
	require.Empty(t, group.Matches)
	require.Equal(t, 1, group.RejectedMatches)

	page = identityTestGroups(t, rs, url.Values{"kind": {"artist"}, "q": {"zed"}})
	require.Len(t, page.Groups, 1)
	require.Equal(t, "zed", page.Groups[0].Key)
	// Search keeps whole groups and reads underscores as spaces either way.
	page = identityTestGroups(t, rs, url.Values{"kind": {"artist"}, "q": {"waligner_(artist)"}})
	require.Len(t, page.Groups, 1)
	require.Len(t, page.Groups[0].Rows, 2, "every site of the group, not only the spelling searched")
	identityTestObserve(t, rs, dan, "artist", "jane_doe")
	page = identityTestGroups(t, rs, url.Values{"kind": {"artist"}, "q": {"Jane Doe"}})
	require.Len(t, page.Groups, 1)
	require.Equal(t, "jane doe", page.Groups[0].Key)

	// Pages hold 25 groups and resume after the last key.
	for i := 0; i < 30; i++ {
		identityTestObserve(t, rs, dan, "copyright", fmt.Sprintf("series_%02d", i))
	}
	first := identityTestGroups(t, rs, url.Values{"kind": {"copyright"}})
	require.Equal(t, 30, first.Total)
	require.Len(t, first.Groups, 25)
	require.NotEmpty(t, first.Next)
	second := identityTestGroups(t, rs, url.Values{"kind": {"copyright"}, "after": {first.Next}})
	require.Len(t, second.Groups, 5)
	require.Empty(t, second.Next)
	require.Equal(t, "series 25", second.Groups[0].Key)
}
