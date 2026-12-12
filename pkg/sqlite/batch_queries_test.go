//go:build integration
// +build integration

package sqlite_test

import (
	"context"
	"testing"

	"github.com/stashapp/stash/pkg/gallery"
	"github.com/stashapp/stash/pkg/image"
	"github.com/stashapp/stash/pkg/scene"
	"github.com/stretchr/testify/require"
)

// The batched list counts must equal the per-card counts they replace.
func TestBatchedCountsMatchSingleCounts(t *testing.T) {
	withTxn(func(ctx context.Context) error {
		imageTags, err := db.Image.CountByTagIDs(ctx, tagIDs)
		require.NoError(t, err)
		sceneTags, err := db.Scene.CountByTagIDs(ctx, tagIDs)
		require.NoError(t, err)
		for i, id := range tagIDs {
			want, err := image.CountByTagID(ctx, db.Image, id, nil)
			require.NoError(t, err)
			require.Equal(t, want, imageTags[i], "image count for tag %d", id)
			want, err = scene.CountByTagID(ctx, db.Scene, id, nil)
			require.NoError(t, err)
			require.Equal(t, want, sceneTags[i], "scene count for tag %d", id)
		}

		scenes, err := db.Scene.CountByPerformerIDs(ctx, performerIDs)
		require.NoError(t, err)
		images, err := db.Image.CountByPerformerIDs(ctx, performerIDs)
		require.NoError(t, err)
		galleries, err := db.Gallery.CountByPerformerIDs(ctx, performerIDs)
		require.NoError(t, err)
		sceneOCounts, err := db.Scene.OCountByPerformerIDs(ctx, performerIDs)
		require.NoError(t, err)
		imageOCounts, err := db.Image.OCountByPerformerIDs(ctx, performerIDs)
		require.NoError(t, err)
		nonZero := 0
		for i, id := range performerIDs {
			want, err := db.Scene.CountByPerformerID(ctx, id)
			require.NoError(t, err)
			require.Equal(t, want, scenes[i], "scene count for performer %d", id)
			want, err = image.CountByPerformerID(ctx, db.Image, id)
			require.NoError(t, err)
			require.Equal(t, want, images[i], "image count for performer %d", id)
			want, err = gallery.CountByPerformerID(ctx, db.Gallery, id)
			require.NoError(t, err)
			require.Equal(t, want, galleries[i], "gallery count for performer %d", id)
			nonZero += scenes[i] + images[i] + galleries[i]
			sceneO, err := db.Scene.OCountByPerformerID(ctx, id)
			require.NoError(t, err)
			require.Equal(t, sceneO, sceneOCounts[i], "scene o count for performer %d", id)
			imageO, err := db.Image.OCountByPerformerID(ctx, id)
			require.NoError(t, err)
			require.Equal(t, imageO, imageOCounts[i], "image o count for performer %d", id)
		}
		require.Positive(t, nonZero)

		empty, err := db.Image.CountByTagIDs(ctx, nil)
		require.NoError(t, err)
		require.Empty(t, empty)
		return nil
	})
}
