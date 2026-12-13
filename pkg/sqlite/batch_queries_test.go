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
	"github.com/stashapp/stash/pkg/sqlite"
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

func requireManyMatch[T any](t *testing.T, name string, ids []int, many func(ctx context.Context, ids []int) ([][]T, error), single func(ctx context.Context, id int) ([]T, error), ctx context.Context) {
	t.Helper()
	got, err := many(ctx, ids)
	require.NoError(t, err)
	require.Len(t, got, len(ids))
	nonEmpty := false
	for i, id := range ids {
		want, err := single(ctx, id)
		require.NoError(t, err)
		if len(want) == 0 {
			require.Empty(t, got[i], "%s for %d", name, id)
			continue
		}
		nonEmpty = true
		require.Equal(t, want, got[i], "%s for %d", name, id)
	}
	require.True(t, nonEmpty, "%s: fixture has no values to compare", name)
	empty, err := many(ctx, nil)
	require.NoError(t, err)
	require.Empty(t, empty)
}

// The batched per-card relations must equal the single-record lookups they
// replace, in the same order.
func TestBatchedRelationsMatchSingleLookups(t *testing.T) {
	withRollbackTxn(func(ctx context.Context) error {
		// Give some records several ordered values and a Video a stack and
		// Copyrights.
		_, err := db.Scene.UpdatePartial(ctx, sceneIDs[0], models.ScenePartial{
			URLs: &models.UpdateStrings{Values: []string{"https://b.example", "https://a.example"}, Mode: models.RelationshipUpdateModeSet},
		})
		require.NoError(t, err)
		_, err = db.Image.UpdatePartial(ctx, imageIDs[0], models.ImagePartial{
			URLs: &models.UpdateStrings{Values: []string{"https://b.example", "https://a.example"}, Mode: models.RelationshipUpdateModeSet},
		})
		require.NoError(t, err)
		_, err = db.Gallery.UpdatePartial(ctx, galleryIDs[0], models.GalleryPartial{
			URLs: &models.UpdateStrings{Values: []string{"https://b.example", "https://a.example"}, Mode: models.RelationshipUpdateModeSet},
		})
		require.NoError(t, err)
		_, err = db.Studio.UpdatePartial(ctx, models.StudioPartial{
			ID:      studioIDs[0],
			URLs:    &models.UpdateStrings{Values: []string{"https://b.example", "https://a.example"}, Mode: models.RelationshipUpdateModeSet},
			Aliases: &models.UpdateStrings{Values: []string{"zed", "alpha"}, Mode: models.RelationshipUpdateModeSet},
			StashIDs: &models.UpdateStashIDs{StashIDs: []models.StashID{
				{StashID: "b", Endpoint: "https://e2"}, {StashID: "a", Endpoint: "https://e1"},
			}, Mode: models.RelationshipUpdateModeSet},
		})
		require.NoError(t, err)
		copyrightStore := sqlite.NewCopyrightStore()
		stackStore := db.Repository().VisualStack.(*sqlite.VisualStackStore)
		var copyrights []int
		for _, name := range []string{"Zeta", "alpha", "Mid"} {
			c, err := copyrightStore.Create(ctx, models.CopyrightCreateInput{Name: name})
			require.NoError(t, err)
			copyrights = append(copyrights, c.ID)
		}
		require.NoError(t, copyrightStore.SetSceneCopyrights(ctx, sceneIDs[1], copyrights))
		_, err = stackStore.Create(ctx, models.VisualStackCreateInput{
			Members: []*models.VisualStackMemberInput{
				{Media: models.MediaReference{Kind: models.MediaKindVideo, ID: sceneIDs[2]}},
				{Media: models.MediaReference{Kind: models.MediaKindVideo, ID: sceneIDs[3]}},
			},
			Representative: models.MediaReference{Kind: models.MediaKindVideo, ID: sceneIDs[2]},
		})
		require.NoError(t, err)

		marker, err := db.SceneMarker.Find(ctx, markerIDs[markerIdxWithScene])
		require.NoError(t, err)
		early := models.NewSceneMarker()
		early.SceneID, early.PrimaryTagID, early.Seconds = marker.SceneID, marker.PrimaryTagID, 0.5
		require.NoError(t, db.SceneMarker.Create(ctx, &early))
		chapter, err := db.GalleryChapter.Find(ctx, chapterIDs[chapterIdxWithGallery])
		require.NoError(t, err)
		first := models.NewGalleryChapter()
		first.GalleryID, first.Title, first.ImageIndex = chapter.GalleryID, "first", 0
		require.NoError(t, db.GalleryChapter.Create(ctx, &first))
		_, err = db.Scene.UpdatePartial(ctx, sceneIDs[0], models.ScenePartial{GroupIDs: &models.UpdateGroupIDs{
			Groups: []models.GroupsScenes{{GroupID: groupIDs[1]}, {GroupID: groupIDs[0]}}, Mode: models.RelationshipUpdateModeSet,
		}})
		require.NoError(t, err)

		requireManyMatch(t, "scene tags", sceneIDs, db.Scene.GetManyTagIDs, db.Scene.GetTagIDs, ctx)
		requireManyMatch(t, "scene performers", sceneIDs, db.Scene.GetManyPerformerIDs, db.Scene.GetPerformerIDs, ctx)
		requireManyMatch(t, "scene galleries", sceneIDs, db.Scene.GetManyGalleryIDs, db.Scene.GetGalleryIDs, ctx)
		requireManyMatch(t, "scene urls", sceneIDs, db.Scene.GetManyURLs, db.Scene.GetURLs, ctx)
		requireManyMatch(t, "scene stash ids", sceneIDs, db.Scene.GetManyStashIDs, db.Scene.GetStashIDs, ctx)
		requireManyMatch(t, "scene copyrights", sceneIDs, copyrightStore.CopyrightIDsBySceneIDs, func(ctx context.Context, id int) ([]int, error) {
			list, err := copyrightStore.FindBySceneID(ctx, id)
			var ids []int
			for _, c := range list {
				ids = append(ids, c.ID)
			}
			return ids, err
		}, ctx)
		requireManyMatch(t, "scene stacks", sceneIDs, stackStore.StackIDsBySceneIDs, func(ctx context.Context, id int) ([]int, error) {
			stack, err := stackStore.FindByMedia(ctx, models.MediaReference{Kind: models.MediaKindVideo, ID: id})
			if stack == nil {
				return nil, err
			}
			return []int{stack.ID}, err
		}, ctx)

		requireManyMatch(t, "image tags", imageIDs, db.Image.GetManyTagIDs, db.Image.GetTagIDs, ctx)
		requireManyMatch(t, "image performers", imageIDs, db.Image.GetManyPerformerIDs, db.Image.GetPerformerIDs, ctx)
		requireManyMatch(t, "image galleries", imageIDs, db.Image.GetManyGalleryIDs, db.Image.GetGalleryIDs, ctx)
		requireManyMatch(t, "image urls", imageIDs, db.Image.GetManyURLs, db.Image.GetURLs, ctx)

		requireManyMatch(t, "gallery tags", galleryIDs, db.Gallery.GetManyTagIDs, db.Gallery.GetTagIDs, ctx)
		requireManyMatch(t, "gallery performers", galleryIDs, db.Gallery.GetManyPerformerIDs, db.Gallery.GetPerformerIDs, ctx)
		requireManyMatch(t, "gallery scenes", galleryIDs, db.Gallery.GetManySceneIDs, db.Gallery.GetSceneIDs, ctx)
		requireManyMatch(t, "gallery urls", galleryIDs, db.Gallery.GetManyURLs, db.Gallery.GetURLs, ctx)
		imageCounts, err := db.Image.CountByGalleryIDs(ctx, galleryIDs)
		require.NoError(t, err)
		nonZero := 0
		for i, id := range galleryIDs {
			want, err := db.Image.CountByGalleryID(ctx, id)
			require.NoError(t, err)
			require.Equal(t, want, imageCounts[i], "image count for gallery %d", id)
			nonZero += want
		}
		require.Positive(t, nonZero)

		requireManyMatch(t, "studio tags", studioIDs, db.Studio.GetManyTagIDs, db.Studio.GetTagIDs, ctx)
		requireManyMatch(t, "studio urls", studioIDs, db.Studio.GetManyURLs, db.Studio.GetURLs, ctx)
		requireManyMatch(t, "studio aliases", studioIDs, db.Studio.GetManyAliases, db.Studio.GetAliases, ctx)
		requireManyMatch(t, "studio stash ids", studioIDs, db.Studio.GetManyStashIDs, db.Studio.GetStashIDs, ctx)
		requireManyMatch(t, "studio children", studioIDs, db.Studio.ChildIDsByIDs, func(ctx context.Context, id int) ([]int, error) {
			list, err := db.Studio.FindChildren(ctx, id)
			var ids []int
			for _, s := range list {
				ids = append(ids, s.ID)
			}
			return ids, err
		}, ctx)

		requireManyMatch(t, "scene markers", sceneIDs, db.SceneMarker.FindBySceneIDs, db.SceneMarker.FindBySceneID, ctx)
		requireManyMatch(t, "scene groups", sceneIDs, db.Scene.GetManyGroups, db.Scene.GetGroups, ctx)
		requireManyMatch(t, "gallery chapters", galleryIDs, db.GalleryChapter.FindByGalleryIDs, db.GalleryChapter.FindByGalleryID, ctx)

		require.NoError(t, db.Performer.UpdateImage(ctx, performerIDs[0], []byte("image")))
		hasImage, err := db.Performer.HasImageByIDs(ctx, performerIDs)
		require.NoError(t, err)
		for i, id := range performerIDs {
			want, err := db.Performer.HasImage(ctx, id)
			require.NoError(t, err)
			require.Equal(t, want, hasImage[i] == 1, "has image for performer %d", id)
		}
		require.Equal(t, 1, hasImage[0])
		return nil
	})
}
