//go:build integration

package manager

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/paths"
	"github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/sqlite"
	"github.com/stashapp/stash/pkg/trash"
	"github.com/stretchr/testify/require"
)

func TestSceneTrashDeleteAndRestore(t *testing.T) {
	cfg := config.InitializeEmpty()
	cfg.SetString(config.Cache, t.TempDir())
	db := sqlite.NewDatabase()
	db.SetBlobStoreOptions(sqlite.BlobStoreOptions{UseDatabase: true})
	require.NoError(t, db.Open(filepath.Join(t.TempDir(), "scene-trash.sqlite")))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	r := db.Repository()
	ctx := context.Background()
	root := t.TempDir()
	mgr := &Manager{Config: cfg, Repository: r}
	service := &scene.Service{File: r.File, Repository: r.Scene, MarkerRepository: r.SceneMarker}
	store, _ := TrashStore(cfg)

	var folderID models.FolderID
	require.NoError(t, r.WithTxn(ctx, func(ctx context.Context) error {
		now := time.Now()
		folder := &models.Folder{Path: root, CreatedAt: now, UpdatedAt: now}
		err := r.Folder.Create(ctx, folder)
		folderID = folder.ID
		return err
	}))
	// addVideo registers a video file under a new Video, as a scan does.
	addVideo := func(ctx context.Context, path string, size int64) (int, error) {
		now := time.Now()
		f := &models.VideoFile{BaseFile: &models.BaseFile{Basename: filepath.Base(path), Path: path, ParentFolderID: folderID, Size: size, CreatedAt: now, UpdatedAt: now}, Format: "mp4"}
		if err := r.File.Create(ctx, f); err != nil {
			return 0, err
		}
		sc := models.NewScene()
		if err := r.Scene.Create(ctx, &sc, []models.FileID{f.ID}); err != nil {
			return 0, err
		}
		return sc.ID, nil
	}
	realScan := trashScan
	t.Cleanup(func() { trashScan = realScan })
	trashScan = func(ctx context.Context, s *Manager, scanned []string, _ *job.Progress) error {
		return r.WithTxn(ctx, func(ctx context.Context) error {
			for _, p := range scanned {
				if filepath.Ext(p) != ".mp4" {
					continue
				}
				if _, err := addVideo(ctx, p, 1); err != nil {
					return err
				}
			}
			return nil
		})
	}
	destroy := func(id int) {
		generated := paths.NewPaths(t.TempDir(), "")
		d := &scene.FileDeleter{Deleter: file.NewDeleter(), Paths: &generated}
		recorder := NewImageTrash(cfg)
		recorder.AttachScene(d)
		require.NoError(t, r.WithTxn(ctx, func(ctx context.Context) error {
			sc, err := r.Scene.Find(ctx, id)
			if err != nil {
				return err
			}
			return service.Destroy(ctx, sc, d, true, true, false)
		}))
		d.Commit()
		recorder.Finish(true)
	}

	// A Video with two files, a funscript, a Tag, a marker and a cover.
	first, second := filepath.Join(root, "a.mp4"), filepath.Join(root, "b.mp4")
	funscript := filepath.Join(root, "a.funscript")
	for _, p := range []string{first, second, funscript} {
		require.NoError(t, os.WriteFile(p, []byte(p), 0644))
	}
	var id, tagID int
	require.NoError(t, r.WithTxn(ctx, func(ctx context.Context) error {
		var err error
		if id, err = addVideo(ctx, first, 10); err != nil {
			return err
		}
		other, err := addVideo(ctx, second, 10)
		if err != nil {
			return err
		}
		f, err := r.File.FindByPath(ctx, second, true)
		if err != nil {
			return err
		}
		if err := r.Scene.AssignFiles(ctx, id, []models.FileID{f.Base().ID}); err != nil {
			return err
		}
		if err := r.Scene.Destroy(ctx, other); err != nil {
			return err
		}
		tag := &models.Tag{Name: "video tag"}
		if err := r.Tag.Create(ctx, &models.CreateTagInput{Tag: tag}); err != nil {
			return err
		}
		tagID = tag.ID
		if _, err := r.Scene.UpdatePartial(ctx, id, models.ScenePartial{
			Title:  models.NewOptionalString("Clip"),
			TagIDs: &models.UpdateIDs{IDs: []int{tag.ID}, Mode: models.RelationshipUpdateModeSet},
		}); err != nil {
			return err
		}
		if err := r.SceneMarker.Create(ctx, &models.SceneMarker{Title: "start", Seconds: 1, PrimaryTagID: tag.ID, SceneID: id}); err != nil {
			return err
		}
		return r.Scene.UpdateCover(ctx, id, []byte("cover bytes"))
	}))

	destroy(id)
	for _, p := range []string{first, second, funscript} {
		_, err := os.Stat(p)
		require.ErrorIs(t, err, os.ErrNotExist, p)
	}
	entries, err := store.List()
	require.NoError(t, err)
	require.Len(t, entries, 1)
	e := entries[0]
	require.Equal(t, trash.KindScene, e.Kind)
	require.Len(t, e.Files, 3, "both videos and the funscript are kept")
	require.Equal(t, first, e.Files[0].Original, "primary file first")
	require.NotEmpty(t, store.PreviewPath(e), "the cover is the preview")

	result, err := mgr.RestoreTrashEntry(ctx, e.ID, nil)
	require.NoError(t, err)
	require.NotZero(t, result.SceneID)
	require.Empty(t, result.Skipped)
	require.NoError(t, r.WithReadTxn(ctx, func(ctx context.Context) error {
		sc, err := r.Scene.Find(ctx, result.SceneID)
		require.NoError(t, err)
		require.Equal(t, "Clip", sc.Title)
		require.NoError(t, sc.LoadFiles(ctx, r.Scene))
		require.Len(t, sc.Files.List(), 2, "both files are joined into one Video")
		require.Equal(t, first, sc.Files.Primary().Path)
		require.NoError(t, sc.LoadTagIDs(ctx, r.Scene))
		require.Equal(t, []int{tagID}, sc.TagIDs.List())
		markers, err := r.SceneMarker.FindBySceneID(ctx, sc.ID)
		require.NoError(t, err)
		require.Len(t, markers, 1)
		cover, err := r.Scene.GetCover(ctx, sc.ID)
		require.NoError(t, err)
		require.Equal(t, []byte("cover bytes"), cover)
		count, err := r.Scene.Count(ctx)
		require.NoError(t, err)
		require.Equal(t, 1, count, "no stray Video is left behind")
		return nil
	}))
	_, err = os.Stat(funscript)
	require.NoError(t, err, "the funscript is back")

	// A Video larger than the trash limit is deleted without a copy.
	// The trash's own limit applies only with the shared cache size off.
	cfg.SetFloat(config.CacheTotalGiB, 0)
	cfg.SetInterface(config.TrashMaxSizeGiB, 1)
	big := filepath.Join(root, "big.mp4")
	require.NoError(t, os.WriteFile(big, []byte("big"), 0644))
	var bigID int
	require.NoError(t, r.WithTxn(ctx, func(ctx context.Context) error {
		var err error
		bigID, err = addVideo(ctx, big, 2<<30)
		return err
	}))
	destroy(bigID)
	entries, err = store.List()
	require.NoError(t, err)
	require.Empty(t, entries)
}
