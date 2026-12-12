//go:build integration

package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stashapp/stash/pkg/booru"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/require"
)

type identityRecordsPage struct {
	Items []models.IdentityRecord `json:"items"`
	Next  string                  `json:"next"`
}

func identityTestRecords(t *testing.T, rs booruBrowserRoutes, values url.Values) identityRecordsPage {
	t.Helper()
	w := httptest.NewRecorder()
	rs.IdentityRecords(w, httptest.NewRequest("GET", "/identities/records?"+values.Encode(), nil))
	require.Equal(t, 200, w.Code, w.Body.String())
	var page identityRecordsPage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	return page
}

func TestProviderIdentityRecordsListLibraryArtistsWithLinks(t *testing.T) {
	rs, db, _ := identityTestRoutes(t)
	defer db.Close()
	dan, gel := booru.Defaults()[0], booru.Defaults()[2]
	a := identityTestObserve(t, rs, dan, "artist", "waligner")
	created := identityTestDecide(t, rs, "create", "artist", []models.IdentityDecision{{ID: a.ID, Version: a.Version}}, "Waligner", 200)[0]
	b := identityTestObserve(t, rs, gel, "artist", "totally_different")
	identityTestDecide(t, rs, "link", "artist", []models.IdentityDecision{{ID: b.ID, Version: b.Version, EntityID: created.EntityID}}, "", 200)
	z := identityTestObserve(t, rs, dan, "artist", "zed")
	identityTestDecide(t, rs, "create", "artist", []models.IdentityDecision{{ID: z.ID, Version: z.Version}}, "Zed", 200)
	identityTestDecide(t, rs, "unlink", "artist", []models.IdentityDecision{{ID: z.ID, Version: z.Version + 1}}, "", 200)
	// A name only seen while browsing is never listed.
	identityTestObserve(t, rs, dan, "artist", "stranger")

	page := identityTestRecords(t, rs, url.Values{"kind": {"artist"}})
	require.Len(t, page.Items, 2)
	require.Equal(t, "Waligner", page.Items[0].Name)
	require.Len(t, page.Items[0].Links, 2)
	require.Equal(t, "Zed", page.Items[1].Name)
	require.Empty(t, page.Items[1].Links)
	require.Empty(t, page.Next)

	page = identityTestRecords(t, rs, url.Values{"kind": {"artist"}, "state": {"unlinked"}})
	require.Len(t, page.Items, 1)
	require.Equal(t, "Zed", page.Items[0].Name)

	page = identityTestRecords(t, rs, url.Values{"kind": {"artist"}, "state": {"linked"}})
	require.Len(t, page.Items, 1)
	require.Equal(t, "Waligner", page.Items[0].Name)

	// A linked site name finds its artist even when the names differ.
	page = identityTestRecords(t, rs, url.Values{"kind": {"artist"}, "q": {"totally_diff"}})
	require.Len(t, page.Items, 1)
	require.Equal(t, "Waligner", page.Items[0].Name)

	w := httptest.NewRecorder()
	rs.IdentityRecords(w, httptest.NewRequest("GET", "/identities/records?kind=artist&state=nope", nil))
	require.Equal(t, 400, w.Code)
}

// A creator account's display name finds the record made from it before the
// link existed, so the dialog can offer to merge it.
func TestProviderIdentitySplitRecordsMatchAccountDisplayName(t *testing.T) {
	rs, db, _ := identityTestRoutes(t)
	defer db.Close()
	paw := booru.Source{ID: "paw-test", Name: "Pawchive", Engine: "pawchive", URL: "https://pawchive.pw"}
	a := identityTestObserve(t, rs, booru.Defaults()[0], "artist", "waligner")
	created := identityTestDecide(t, rs, "create", "artist", []models.IdentityDecision{{ID: a.ID, Version: a.Version}}, "Waligner", 200)[0]
	var split int
	require.NoError(t, rs.repository.WithTxn(context.Background(), func(ctx context.Context) error {
		rows, err := rs.repository.ProviderIdentity.Observe(ctx, []models.IdentityObservation{
			identityObservation(paw, "artist", "creator:patreon:49481727", "Kumo Art", "", 2),
		})
		if err != nil {
			return err
		}
		if _, err := rs.repository.ProviderIdentity.Decide(ctx, "link", models.IdentityDecision{ID: rows[0].ID, Version: rows[0].Version, EntityID: created.EntityID}); err != nil {
			return err
		}
		other := models.NewStudio()
		other.Name = "Kumo Art"
		if err := rs.repository.Studio.Create(ctx, &models.CreateStudioInput{Studio: &other}); err != nil {
			return err
		}
		split = other.ID
		return nil
	}))
	require.NoError(t, rs.repository.WithReadTxn(context.Background(), func(ctx context.Context) error {
		rows, err := rs.repository.ProviderIdentity.SplitRecords(ctx, "artist", created.EntityID)
		require.NoError(t, err)
		require.Len(t, rows, 1)
		require.Equal(t, split, rows[0].ID)
		return nil
	}))
}

// Searching a linked name lists the record's names on the other sites.
func TestProviderIdentityAlsoListsOtherSites(t *testing.T) {
	rs, db, _ := identityTestRoutes(t)
	defer db.Close()
	dan, gel := booru.Defaults()[0], booru.Defaults()[2]
	a := identityTestObserve(t, rs, dan, "artist", "waligner")
	created := identityTestDecide(t, rs, "create", "artist", []models.IdentityDecision{{ID: a.ID, Version: a.Version}}, "Waligner", 200)[0]
	b := identityTestObserve(t, rs, gel, "artist", "totally_different")
	identityTestDecide(t, rs, "link", "artist", []models.IdentityDecision{{ID: b.ID, Version: b.Version, EntityID: created.EntityID}}, "", 200)
	identityTestObserve(t, rs, dan, "artist", "stranger")

	also := func(source booru.Source, q string) []identityAlso {
		t.Helper()
		w := httptest.NewRecorder()
		values := url.Values{"source": {source.ID}, "instance": {source.Instance()}, "q": {q}}
		rs.IdentityAlso(w, httptest.NewRequest("GET", "/identities/also?"+values.Encode(), nil))
		require.Equal(t, 200, w.Code, w.Body.String())
		var page struct {
			Items []identityAlso `json:"items"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
		return page.Items
	}
	items := also(dan, "waligner rating:safe -stranger")
	require.Len(t, items, 1)
	require.Equal(t, "Waligner", items[0].EntityName)
	require.Len(t, items[0].Links, 1)
	require.Equal(t, "totally_different", items[0].Links[0].Target)
	require.Equal(t, gel.Instance(), items[0].Links[0].Instance)
	require.Empty(t, also(dan, "stranger"), "unlinked names offer nothing")
	require.Equal(t, "waligner", also(gel, "totally_different")[0].Links[0].Target)
}
