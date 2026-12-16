//go:build integration

package api

import (
	"context"
	"testing"

	"github.com/stashapp/stash/pkg/booru"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/require"
)

func autolinkImport(t *testing.T, rs booruBrowserRoutes, source booru.Source, tags ...booru.Tag) taggingResolvedEntities {
	t.Helper()
	var resolved taggingResolvedEntities
	require.NoError(t, rs.repository.WithTxn(context.Background(), func(ctx context.Context) error {
		var err error
		resolved, err = ensureBooruImportMetadata(ctx, rs.repository, source, tags)
		return err
	}))
	return resolved
}

func autolinkLookup(t *testing.T, rs booruBrowserRoutes, source booru.Source, kind, form, target string) *models.ProviderIdentity {
	t.Helper()
	var row *models.ProviderIdentity
	require.NoError(t, rs.repository.WithReadTxn(context.Background(), func(ctx context.Context) error {
		var err error
		row, err = rs.repository.ProviderIdentity.Lookup(ctx, source.Instance(), kind, form, target)
		return err
	}))
	return row
}

func autolinkStudio(t *testing.T, rs booruBrowserRoutes, id int) (*models.Studio, []string) {
	t.Helper()
	var found *models.Studio
	var aliases []string
	require.NoError(t, rs.repository.WithReadTxn(context.Background(), func(ctx context.Context) error {
		var err error
		if found, err = rs.repository.Studio.Find(ctx, id); err != nil {
			return err
		}
		aliases, err = rs.repository.Studio.GetAliases(ctx, id)
		return err
	}))
	return found, aliases
}

// A record a download creates is linked to its name on that site; plain
// (uncategorized) tags link nothing, and later downloads join by the link.
func TestBooruImportLinksCreatedRecordsToSource(t *testing.T) {
	rs, db, _ := identityTestRoutes(t)
	defer db.Close()
	gel := booru.Defaults()[2]

	got := autolinkImport(t, rs, gel,
		booru.Tag{Name: "aki99_(artist)", Category: "artist"},
		booru.Tag{Name: "hatsune_miku", Category: "character"},
		booru.Tag{Name: "vocaloid", Category: "copyright"},
		booru.Tag{Name: "some_unknown_name", Category: "unknown"})
	require.Equal(t, 1, got.CreatedArtists)
	require.Equal(t, 1, got.CreatedCharacters)
	require.Equal(t, 1, got.CreatedCopyrights)

	artist := autolinkLookup(t, rs, gel, "artist", "tag", "aki99_(artist)")
	require.NotNil(t, artist)
	require.Equal(t, got.ArtistIDs[0], artist.EntityID)
	character := autolinkLookup(t, rs, gel, "character", "tag", "hatsune_miku")
	require.NotNil(t, character)
	require.Equal(t, got.CharacterIDs[0], character.EntityID)
	copyright := autolinkLookup(t, rs, gel, "copyright", "tag", "vocaloid")
	require.NotNil(t, copyright)
	require.Equal(t, got.CopyrightIDs[0], copyright.EntityID)
	for _, kind := range []string{"artist", "character", "copyright"} {
		require.Nil(t, autolinkLookup(t, rs, gel, kind, "tag", "some_unknown_name"), "plain tags are never linked")
	}

	// Renaming the Artist keeps later downloads on it through the link.
	require.NoError(t, rs.repository.WithTxn(context.Background(), func(ctx context.Context) error {
		partial := models.NewStudioPartial()
		partial.ID = got.ArtistIDs[0]
		partial.Name = models.NewOptionalString("Aki")
		_, err := rs.repository.Studio.UpdatePartial(ctx, partial)
		return err
	}))
	again := autolinkImport(t, rs, gel, booru.Tag{Name: "aki99_(artist)", Category: "artist"})
	require.Equal(t, got.ArtistIDs, again.ArtistIDs)
	require.Zero(t, again.CreatedArtists)
}

// An unlinked name stays unlinked: auto-linking never overrides a decision.
func TestBooruImportKeepsUnlinkDecision(t *testing.T) {
	rs, db, _ := identityTestRoutes(t)
	defer db.Close()
	gel := booru.Defaults()[2]
	row := identityTestObserve(t, rs, gel, "artist", "someone")
	created := identityTestDecide(t, rs, "create", "artist", []models.IdentityDecision{{ID: row.ID, Version: row.Version}}, "Someone Else", 200)[0]
	identityTestDecide(t, rs, "unlink", "artist", []models.IdentityDecision{{ID: created.ID, Version: created.Version}}, "", 200)

	got := autolinkImport(t, rs, gel, booru.Tag{Name: "someone", Category: "artist"})
	require.Equal(t, 1, got.CreatedArtists)
	after := autolinkLookup(t, rs, gel, "artist", "tag", "someone")
	require.Zero(t, after.EntityID)
}

// Pawchive creators are named after their display name, without the creator
// key as an alias, and linked so the next download joins them.
func TestBooruImportNamesArchiveCreators(t *testing.T) {
	rs, db, _ := identityTestRoutes(t)
	defer db.Close()
	paw := booru.Source{ID: "paw-test", Name: "Pawchive", Engine: "pawchive", URL: "https://pawchive.pw"}

	// The label the post gives before the name is known is not a name.
	got := autolinkImport(t, rs, paw, booru.Tag{Name: "creator:patreon:1", Category: "artist", Label: "patreon/1"})
	require.Len(t, got.ArtistIDs, 1)
	unnamed, _ := autolinkStudio(t, rs, got.ArtistIDs[0])
	require.Equal(t, "creator:patreon:1", unnamed.Name)
	require.Equal(t, got.ArtistIDs[0], autolinkLookup(t, rs, paw, "artist", "account", "creator:patreon:1").EntityID)

	// Once the name is known, that Artist is renamed.
	got = autolinkImport(t, rs, paw, booru.Tag{Name: "creator:patreon:1", Category: "artist", Label: "First Creator"})
	renamed, _ := autolinkStudio(t, rs, got.ArtistIDs[0])
	require.Equal(t, unnamed.ID, renamed.ID)
	require.Equal(t, "First Creator", renamed.Name)

	got = autolinkImport(t, rs, paw, booru.Tag{Name: "creator:patreon:84494724", Category: "artist", Label: "Real Name"})
	require.Len(t, got.ArtistIDs, 1)
	artist, aliases := autolinkStudio(t, rs, got.ArtistIDs[0])
	require.Equal(t, "Real Name", artist.Name)
	require.Empty(t, aliases)
	row := autolinkLookup(t, rs, paw, "artist", "account", "creator:patreon:84494724")
	require.Equal(t, artist.ID, row.EntityID)
	require.Equal(t, "Real Name", row.Label)

	// Without a label, the stored link still files it under the Artist.
	again := autolinkImport(t, rs, paw, booru.Tag{Name: "creator:patreon:84494724", Category: "artist"})
	require.Equal(t, []int{artist.ID}, again.ArtistIDs)

	// The same name with an existing account on the same service is a
	// different person.
	other := autolinkImport(t, rs, paw, booru.Tag{Name: "creator:patreon:555", Category: "artist", Label: "Real Name"})
	require.Len(t, other.ArtistIDs, 1)
	require.NotEqual(t, artist.ID, other.ArtistIDs[0])
	second, _ := autolinkStudio(t, rs, other.ArtistIDs[0])
	require.Equal(t, "Real Name (patreon)", second.Name)

	// A different service joins the Artist with that name.
	fanbox := autolinkImport(t, rs, paw, booru.Tag{Name: "creator:fanbox:9", Category: "artist", Label: "Real Name"})
	require.Equal(t, []int{artist.ID}, fanbox.ArtistIDs)
}
