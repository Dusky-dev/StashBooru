//go:build integration
// +build integration

package sqlite_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sqlite"
	"github.com/stretchr/testify/require"
)

func TestImageTrashSnapshotRoundTrip(t *testing.T) {
	require.NoError(t, withRollbackTxn(func(ctx context.Context) error {
		exec := func(query string, args ...any) {
			require.NoError(t, sqlite.ExecForTest(ctx, query, args...), query)
		}
		newImage := func(title string) int {
			img := &models.Image{Title: title}
			require.NoError(t, db.Image.Create(ctx, &models.CreateImageInput{Image: img}))
			return img.ID
		}

		date, err := models.ParseDate("2024-05-06")
		require.NoError(t, err)
		rating := 80
		studioID := studioIDs[studioIdxWithImage]
		original := &models.Image{
			Title: "trash original", Code: "T-1", Details: "details", Photographer: "someone",
			Rating: &rating, Organized: true, OCounter: 3, Date: &date, StudioID: &studioID,
			CreatedAt: time.Date(2023, 1, 2, 3, 4, 5, 0, time.UTC),
			UpdatedAt: time.Date(2023, 2, 3, 4, 5, 6, 0, time.UTC),
		}
		require.NoError(t, db.Image.Create(ctx, &models.CreateImageInput{Image: original}))
		id := original.ID
		other := newImage("stack cover")

		now := time.Now()
		exec("INSERT INTO copyrights (name, created_at, updated_at) VALUES ('Trash Copyright', ?, ?)", now, now)
		var copyrightID int
		require.NoError(t, sqlite.GetForTest(ctx, &copyrightID, "SELECT id FROM copyrights WHERE name = 'Trash Copyright'"))
		exec("INSERT INTO visual_stacks (title, version) VALUES ('Trash stack', 1)")
		var stackID int
		require.NoError(t, sqlite.GetForTest(ctx, &stackID, "SELECT id FROM visual_stacks WHERE title = 'Trash stack'"))

		exec("INSERT INTO image_urls (image_id, position, url) VALUES (?, 0, 'https://a.example/1'), (?, 1, 'https://b.example/2')", id, id)
		exec("INSERT INTO images_tags (image_id, tag_id) VALUES (?, ?), (?, ?)", id, tagIDs[0], id, tagIDs[1])
		exec("INSERT INTO performers_images (performer_id, image_id) VALUES (?, ?)", performerIDs[0], id)
		exec("INSERT INTO images_artists (image_id, studio_id, position) VALUES (?, ?, 0)", id, studioIDs[1])
		exec("INSERT INTO images_copyrights (image_id, copyright_id) VALUES (?, ?)", id, copyrightID)
		exec("INSERT INTO image_primary_copyrights (image_id, copyright_id) VALUES (?, ?)", id, copyrightID)
		exec("INSERT INTO galleries_images (gallery_id, image_id, cover) VALUES (?, ?, 1)", galleryIDs[0], id)
		exec("INSERT INTO image_custom_fields (image_id, field, value) VALUES (?, 'source', 'camera'), (?, 'count', 7)", id, id)
		exec("INSERT INTO visual_stack_members (stack_id, image_id, position, label, representative) VALUES (?, ?, 0, '', 1), (?, ?, 1, 'alt', 0)",
			stackID, other, stackID, id)

		snapshot, err := sqlite.SnapshotImageForTrash(ctx, id)
		require.NoError(t, err)
		for _, table := range []string{"image_urls", "images_tags", "performers_images", "images_artists",
			"images_copyrights", "image_primary_copyrights", "galleries_images", "image_custom_fields", "visual_stack_members"} {
			require.NotEmpty(t, snapshot.Links[table], table)
		}

		// Through JSON, as the trash manifest stores it.
		encoded, err := json.Marshal(snapshot)
		require.NoError(t, err)
		var decoded sqlite.ImageTrashSnapshot
		require.NoError(t, json.Unmarshal(encoded, &decoded))

		require.NoError(t, db.Image.Destroy(ctx, id))
		restored := newImage("scanned default")
		exec("INSERT INTO images_tags (image_id, tag_id) VALUES (?, ?)", restored, tagIDs[2]) // scan default, replaced

		skipped, err := sqlite.RestoreImageFromTrash(ctx, restored, &decoded)
		require.NoError(t, err)
		require.Empty(t, skipped)

		again, err := sqlite.SnapshotImageForTrash(ctx, restored)
		require.NoError(t, err)
		require.Equal(t, snapshot, again)

		got, err := db.Image.Find(ctx, restored)
		require.NoError(t, err)
		require.Equal(t, "trash original", got.Title)
		require.Equal(t, "2024-05-06", got.Date.String())
		require.Equal(t, original.CreatedAt.Unix(), got.CreatedAt.Unix())

		unclassified, err := sqlite.UnclassifiedImageTrashTables(ctx)
		require.NoError(t, err)
		require.Empty(t, unclassified, "tables with image_id must be snapshotted or listed as recomputed")
		return nil
	}))
}

func TestImageTrashRestoreSkipsDeletedReferences(t *testing.T) {
	require.NoError(t, withRollbackTxn(func(ctx context.Context) error {
		img := &models.Image{Title: "skip refs"}
		require.NoError(t, db.Image.Create(ctx, &models.CreateImageInput{Image: img}))
		require.NoError(t, sqlite.ExecForTest(ctx, "INSERT INTO images_tags (image_id, tag_id) VALUES (?, ?)", img.ID, tagIDs[0]))
		snapshot, err := sqlite.SnapshotImageForTrash(ctx, img.ID)
		require.NoError(t, err)
		require.NoError(t, db.Image.Destroy(ctx, img.ID))

		missingTag := int64(987654)
		snapshot.Links["images_tags"][0]["tag_id"] = sqlite.TrashValue{Int: &missingTag}
		restored := &models.Image{Title: "restored"}
		require.NoError(t, db.Image.Create(ctx, &models.CreateImageInput{Image: restored}))
		skipped, err := sqlite.RestoreImageFromTrash(ctx, restored.ID, snapshot)
		require.NoError(t, err)
		require.Equal(t, []string{"tag 987654"}, skipped)
		return nil
	}))
}

func TestImageTrashRestoreKeepsNewGalleryCoverAndReusedStack(t *testing.T) {
	require.NoError(t, withRollbackTxn(func(ctx context.Context) error {
		exec := func(query string, args ...any) {
			require.NoError(t, sqlite.ExecForTest(ctx, query, args...), query)
		}
		img := &models.Image{Title: "cover"}
		require.NoError(t, db.Image.Create(ctx, &models.CreateImageInput{Image: img}))
		cover := &models.Image{Title: "new cover"}
		require.NoError(t, db.Image.Create(ctx, &models.CreateImageInput{Image: cover}))
		gallery := galleryIDs[1]
		exec("DELETE FROM galleries_images WHERE gallery_id = ? AND cover = 1", gallery)
		exec("INSERT INTO galleries_images (gallery_id, image_id, cover) VALUES (?, ?, 1)", gallery, img.ID)
		exec("INSERT INTO visual_stacks (title, version, created_at) VALUES ('old stack', 1, '2020-01-01 00:00:00')")
		var stackID int
		require.NoError(t, sqlite.GetForTest(ctx, &stackID, "SELECT id FROM visual_stacks WHERE title = 'old stack'"))
		exec("INSERT INTO visual_stack_members (stack_id, image_id, position, representative) VALUES (?, ?, 0, 1)", stackID, img.ID)

		snapshot, err := sqlite.SnapshotImageForTrash(ctx, img.ID)
		require.NoError(t, err)
		require.NoError(t, db.Image.Destroy(ctx, img.ID))
		// Meanwhile the Gallery got a new cover and the stack ID was reused.
		exec("INSERT INTO galleries_images (gallery_id, image_id, cover) VALUES (?, ?, 1)", gallery, cover.ID)
		exec("DELETE FROM visual_stacks WHERE id = ?", stackID)
		exec("INSERT INTO visual_stacks (id, title, version, created_at) VALUES (?, 'new stack', 1, '2026-01-01 00:00:00')", stackID)

		restored := &models.Image{Title: "restored"}
		require.NoError(t, db.Image.Create(ctx, &models.CreateImageInput{Image: restored}))
		skipped, err := sqlite.RestoreImageFromTrash(ctx, restored.ID, snapshot)
		require.NoError(t, err)
		require.ElementsMatch(t, []string{fmt.Sprintf("cover of gallery %d", gallery), fmt.Sprintf("stack %d", stackID)}, skipped)
		var covers, members int
		require.NoError(t, sqlite.GetForTest(ctx, &covers, "SELECT COUNT(*) FROM galleries_images WHERE gallery_id = ? AND cover = 1 AND image_id = ?", gallery, cover.ID))
		require.NoError(t, sqlite.GetForTest(ctx, &members, "SELECT COUNT(*) FROM galleries_images WHERE gallery_id = ? AND image_id = ?", gallery, restored.ID))
		require.Equal(t, 1, covers)
		require.Equal(t, 1, members)
		return nil
	}))
}

func TestSceneTrashSnapshotRoundTrip(t *testing.T) {
	require.NoError(t, withRollbackTxn(func(ctx context.Context) error {
		exec := func(query string, args ...any) {
			require.NoError(t, sqlite.ExecForTest(ctx, query, args...), query)
		}
		rating := 60
		studioID := studioIDs[0]
		original := &models.Scene{
			Title: "trash video", Code: "V-1", Details: "details", Director: "someone",
			Rating: &rating, Organized: true, StudioID: &studioID,
			CreatedAt: time.Date(2023, 1, 2, 3, 4, 5, 0, time.UTC),
			UpdatedAt: time.Date(2023, 2, 3, 4, 5, 6, 0, time.UTC),
		}
		require.NoError(t, db.Scene.Create(ctx, original, nil))
		id := original.ID
		now := time.Now()
		exec("INSERT INTO visual_stacks (title, version) VALUES ('Video stack', 1)")
		var stackID int
		require.NoError(t, sqlite.GetForTest(ctx, &stackID, "SELECT id FROM visual_stacks WHERE title = 'Video stack'"))

		exec("INSERT INTO scene_urls (scene_id, position, url) VALUES (?, 0, 'https://v.example/1')", id)
		exec("INSERT INTO scenes_tags (scene_id, tag_id) VALUES (?, ?)", id, tagIDs[0])
		exec("INSERT INTO performers_scenes (performer_id, scene_id) VALUES (?, ?)", performerIDs[0], id)
		exec("INSERT INTO scenes_galleries (scene_id, gallery_id) VALUES (?, ?)", id, galleryIDs[0])
		exec("INSERT INTO groups_scenes (group_id, scene_id, scene_index) VALUES (?, ?, 2)", groupIDs[0], id)
		exec("INSERT INTO scene_stash_ids (scene_id, endpoint, stash_id) VALUES (?, 'https://stashdb.example', 'abc')", id)
		exec("INSERT INTO scenes_o_dates (scene_id, o_date) VALUES (?, '2024-01-01 10:00:00'), (?, '2024-01-02 10:00:00')", id, id)
		exec("INSERT INTO scenes_view_dates (scene_id, view_date) VALUES (?, '2024-01-03 10:00:00')", id)
		exec("INSERT INTO scene_custom_fields (scene_id, field, value) VALUES (?, 'source', 'camera')", id)
		exec("INSERT INTO scene_locked_fields (scene_id, field) VALUES (?, 'title')", id)
		cover := &models.Image{Title: "stack cover"}
		require.NoError(t, db.Image.Create(ctx, &models.CreateImageInput{Image: cover}))
		exec("INSERT INTO visual_stack_members (stack_id, image_id, position, representative) VALUES (?, ?, 0, 1)", stackID, cover.ID)
		exec("INSERT INTO visual_stack_members (stack_id, scene_id, position, label, representative) VALUES (?, ?, 1, 'v', 0)", stackID, id)
		exec("INSERT INTO scene_markers (title, seconds, end_seconds, primary_tag_id, scene_id, created_at, updated_at) VALUES ('kiss', 12.5, 20, ?, ?, ?, ?)",
			tagIDs[1], id, now, now)
		var markerID int
		require.NoError(t, sqlite.GetForTest(ctx, &markerID, "SELECT id FROM scene_markers WHERE scene_id = ?", id))
		exec("INSERT INTO scene_markers_tags (scene_marker_id, tag_id) VALUES (?, ?)", markerID, tagIDs[2])

		snapshot, err := sqlite.SnapshotSceneForTrash(ctx, id)
		require.NoError(t, err)
		require.Len(t, snapshot.Markers, 1)
		require.Len(t, snapshot.Links["scenes_o_dates"], 2)
		encoded, err := json.Marshal(snapshot)
		require.NoError(t, err)
		var decoded sqlite.TrashSnapshot
		require.NoError(t, json.Unmarshal(encoded, &decoded))

		exec("DELETE FROM scene_markers WHERE scene_id = ?", id) // as scene.Service.Destroy does
		require.NoError(t, db.Scene.Destroy(ctx, id))
		restored := &models.Scene{Title: "scanned default"}
		require.NoError(t, db.Scene.Create(ctx, restored, nil))
		exec("INSERT INTO scenes_tags (scene_id, tag_id) VALUES (?, ?)", restored.ID, tagIDs[3]) // scan default, replaced

		skipped, err := sqlite.RestoreSceneFromTrash(ctx, restored.ID, &decoded)
		require.NoError(t, err)
		require.Empty(t, skipped)
		again, err := sqlite.SnapshotSceneForTrash(ctx, restored.ID)
		require.NoError(t, err)
		require.Equal(t, snapshot.Links, again.Links)
		require.Equal(t, snapshot.Image, again.Image)
		require.Len(t, again.Markers, 1)
		require.Equal(t, snapshot.Markers[0].Tags, again.Markers[0].Tags)
		require.Equal(t, snapshot.Markers[0].Marker, again.Markers[0].Marker)

		// A marker whose primary Tag is gone is skipped and named.
		missing := int64(987654)
		decoded.Markers[0].Marker["primary_tag_id"] = sqlite.TrashValue{Int: &missing}
		skipped, err = sqlite.RestoreSceneFromTrash(ctx, restored.ID, &decoded)
		require.NoError(t, err)
		require.Contains(t, skipped, `marker "kiss" (its Tag is gone)`)

		unclassified, err := sqlite.UnclassifiedSceneTrashTables(ctx)
		require.NoError(t, err)
		require.Empty(t, unclassified, "tables with scene_id must be snapshotted or listed as recomputed")
		return nil
	}))
}
