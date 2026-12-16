//go:build integration
// +build integration

package sqlite_test

import (
	"context"
	"testing"

	"github.com/stashapp/stash/pkg/booru"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/require"
)

// An Artist or Copyright named after a site name linked to either record,
// such as one a download named "creator:patreon:76242712", leaves no alias
// behind when merged, whichever record is kept. Other names still do.
func TestMergeSkipsSiteNameAlias(t *testing.T) {
	runWithRollbackTxn(t, "merge skips site name alias", func(t *testing.T, ctx context.Context) {
		repo := db.Repository()
		paw := booru.Source{ID: "paw", Name: "Pawchive", Engine: "pawchive", URL: "https://pawchive.pw"}
		link := func(kind, target string, entityID int) {
			rows, err := repo.ProviderIdentity.Observe(ctx, []models.IdentityObservation{{
				Instance: paw.Instance(), SourceID: "paw", SourceName: "Pawchive", Engine: "pawchive",
				SourceURL: "https://pawchive.pw", Kind: kind, Form: map[bool]string{true: "account", false: "tag"}[kind == "artist"],
				Target: target, Label: target,
			}})
			require.NoError(t, err)
			_, err = repo.ProviderIdentity.Decide(ctx, "link", models.IdentityDecision{ID: rows[0].ID, Version: rows[0].Version, EntityID: entityID})
			require.NoError(t, err)
		}
		studio := func(name string) int {
			s := models.NewStudio()
			s.Name = name
			require.NoError(t, db.Studio.Create(ctx, &models.CreateStudioInput{Studio: &s}))
			return s.ID
		}

		junk, real := studio("creator:patreon:76242712"), studio("Real Artist")
		link("artist", "creator:patreon:76242712", junk)
		require.NoError(t, db.Studio.Merge(ctx, junk, real))
		aliases, err := db.Studio.GetAliases(ctx, real)
		require.NoError(t, err)
		require.Empty(t, aliases)

		// Kept the other way round, the real name is no alias of the junk one
		// either: it was linked on the merged-away record's site link label.
		junk2, real2 := studio("creator:patreon:2"), studio("Second Artist")
		link("artist", "creator:patreon:2", junk2)
		require.NoError(t, db.Studio.Merge(ctx, real2, junk2))
		aliases, err = db.Studio.GetAliases(ctx, junk2)
		require.NoError(t, err)
		require.Equal(t, []string{"Second Artist"}, aliases, "a name not from a site is kept")

		plain, other := studio("Plain One"), studio("Plain Two")
		require.NoError(t, db.Studio.Merge(ctx, plain, other))
		aliases, err = db.Studio.GetAliases(ctx, other)
		require.NoError(t, err)
		require.Equal(t, []string{"Plain One"}, aliases)

		c1, err := repo.Copyright.Create(ctx, models.CopyrightCreateInput{Name: "vocaloid (series)"})
		require.NoError(t, err)
		c2, err := repo.Copyright.Create(ctx, models.CopyrightCreateInput{Name: "Vocaloid"})
		require.NoError(t, err)
		link("copyright", "vocaloid_(series)", c2.ID)
		require.NoError(t, repo.Copyright.Merge(ctx, c1.ID, c2.ID))
		kept, err := repo.Copyright.Find(ctx, c2.ID)
		require.NoError(t, err)
		require.NotContains(t, kept.Aliases, "vocaloid (series)")
	})
}
