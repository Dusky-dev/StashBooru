//go:build integration
// +build integration

package sqlite_test

import (
	"context"
	"testing"
	"time"

	"github.com/stashapp/stash/pkg/gallery"
	"github.com/stashapp/stash/pkg/group"
	"github.com/stashapp/stash/pkg/image"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/performer"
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

// The batched Artist counts must equal the per-card counts they replace, for
// depth 0 and -1, including media of nested Artists and an Artist with none.
func TestBatchedStudioCountsMatchSingleCounts(t *testing.T) {
	withRollbackTxn(func(ctx context.Context) error {
		// The fixture chain is studioIdxWithGrandChild > ParentAndChild >
		// GrandParent; give the deepest Artist media of every kind.
		leaf := studioIDs[studioIdxWithGrandParent]
		marker, err := db.SceneMarker.Find(ctx, markerIDs[markerIdxWithScene])
		require.NoError(t, err)
		_, err = db.Scene.UpdatePartial(ctx, marker.SceneID, models.ScenePartial{
			StudioID:     models.NewOptionalInt(leaf),
			PerformerIDs: &models.UpdateIDs{IDs: []int{performerIDs[0]}, Mode: models.RelationshipUpdateModeAdd},
		})
		require.NoError(t, err)
		_, err = db.Scene.AddO(ctx, marker.SceneID, []time.Time{time.Now(), time.Now()})
		require.NoError(t, err)
		_, err = db.Image.UpdatePartial(ctx, imageIDs[0], models.ImagePartial{
			StudioID:     models.NewOptionalInt(leaf),
			OCounter:     models.NewOptionalInt(3),
			PerformerIDs: &models.UpdateIDs{IDs: []int{performerIDs[1]}, Mode: models.RelationshipUpdateModeAdd},
		})
		require.NoError(t, err)
		_, err = db.Gallery.UpdatePartial(ctx, galleryIDs[0], models.GalleryPartial{StudioID: models.NewOptionalInt(leaf)})
		require.NoError(t, err)
		_, err = db.Group.UpdatePartial(ctx, groupIDs[0], models.GroupPartial{StudioID: models.NewOptionalInt(leaf)})
		require.NoError(t, err)

		ids := append([]int{}, studioIDs...)
		type batch func(ctx context.Context, ids []int, nested bool) ([]int, error)
		type single func(ctx context.Context, id int, depth *int) (int, error)
		cases := map[string]struct {
			batch  batch
			single single
		}{
			"scene": {db.Scene.CountByStudioIDs, func(ctx context.Context, id int, depth *int) (int, error) {
				return scene.CountByStudioID(ctx, db.Scene, id, depth)
			}},
			"image": {db.Image.CountByStudioIDs, func(ctx context.Context, id int, depth *int) (int, error) {
				return image.CountByStudioID(ctx, db.Image, id, depth)
			}},
			"gallery": {db.Gallery.CountByStudioIDs, func(ctx context.Context, id int, depth *int) (int, error) {
				return gallery.CountByStudioID(ctx, db.Gallery, id, depth)
			}},
			"performer": {db.Performer.CountByStudioIDs, func(ctx context.Context, id int, depth *int) (int, error) {
				return performer.CountByStudioID(ctx, db.Performer, id, depth)
			}},
			"group": {db.Group.CountByStudioIDs, func(ctx context.Context, id int, depth *int) (int, error) {
				return group.CountByStudioID(ctx, db.Group, id, depth)
			}},
			"marker": {db.SceneMarker.CountByStudioIDs, func(ctx context.Context, id int, depth *int) (int, error) {
				return scene.MarkerCountByStudioID(ctx, db.SceneMarker, id, depth)
			}},
			"scene o": {db.Scene.OCountByStudioIDs, func(ctx context.Context, id int, depth *int) (int, error) {
				return db.Scene.OCountByStudioID(ctx, id, *depth)
			}},
			"image o": {db.Image.OCountByStudioIDs, func(ctx context.Context, id int, depth *int) (int, error) {
				return db.Image.OCountByStudioID(ctx, id, *depth)
			}},
		}
		root := studioIDs[studioIdxWithGrandChild]
		for name, c := range cases {
			for _, depth := range []int{0, -1} {
				got, err := c.batch(ctx, ids, depth == -1)
				require.NoError(t, err)
				require.Len(t, got, len(ids))
				for i, id := range ids {
					want, err := c.single(ctx, id, &depth)
					require.NoError(t, err)
					require.Equal(t, want, got[i], "%s count for studio %d depth %d", name, id, depth)
					if id == studioIDs[studioIdxWithNothing] {
						require.Zero(t, got[i], "%s count for empty studio", name)
					}
					if id == root {
						// Only the nested count sees the leaf's media.
						require.Equal(t, depth == -1, got[i] > 0, "%s count for root studio depth %d", name, depth)
					}
				}
			}
			// nil depth is depth 0 for the per-card counts.
			if name != "scene o" && name != "image o" {
				got, err := c.batch(ctx, ids, false)
				require.NoError(t, err)
				for i, id := range ids {
					want, err := c.single(ctx, id, nil)
					require.NoError(t, err)
					require.Equal(t, want, got[i], "%s count for studio %d nil depth", name, id)
				}
			}
		}

		require.NoError(t, db.Studio.UpdateImage(ctx, studioIDs[studioIdxWithScene], []byte("image")))
		hasImage, err := db.Studio.HasImageByIDs(ctx, ids)
		require.NoError(t, err)
		require.Contains(t, hasImage, 1)
		for i, id := range ids {
			want, err := db.Studio.HasImage(ctx, id)
			require.NoError(t, err)
			require.Equal(t, want, hasImage[i] == 1, "has image for studio %d", id)
		}

		empty, err := db.Scene.CountByStudioIDs(ctx, nil, true)
		require.NoError(t, err)
		require.Empty(t, empty)
		return nil
	})
}
