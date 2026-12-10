//go:build integration

package manager

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/image"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/paths"
	"github.com/stashapp/stash/pkg/sqlite"
	_ "github.com/stashapp/stash/pkg/sqlite/migrations"
	"github.com/stashapp/stash/pkg/trash"
	"github.com/stretchr/testify/require"
)

func TestImageTrashRecordsDeletedImage(t *testing.T) {
	cfg := config.InitializeEmpty()
	cacheDir := t.TempDir()
	cfg.SetString(config.Cache, cacheDir)
	db := sqlite.NewDatabase()
	require.NoError(t, db.Open(filepath.Join(t.TempDir(), "trash.sqlite")))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	r := db.Repository()
	ctx := context.Background()
	root := t.TempDir()
	service := &image.Service{File: r.File, Repository: r.Image}

	makeImage := func(name string) (*models.Image, string) {
		path := filepath.Join(root, name)
		require.NoError(t, os.WriteFile(path, []byte(name), 0644))
		var img models.Image
		require.NoError(t, r.WithTxn(ctx, func(ctx context.Context) error {
			now := time.Now()
			folder, err := r.Folder.FindByPath(ctx, root, true)
			if err != nil {
				return err
			}
			if folder == nil {
				folder = &models.Folder{Path: root, CreatedAt: now, UpdatedAt: now}
				if err := r.Folder.Create(ctx, folder); err != nil {
					return err
				}
			}
			tag := &models.Tag{Name: "kept tag " + name}
			if err := r.Tag.Create(ctx, &models.CreateTagInput{Tag: tag}); err != nil {
				return err
			}
			img = models.NewImage()
			img.Title = name
			img.TagIDs = models.NewRelatedIDs([]int{tag.ID})
			if err := r.Image.Create(ctx, &models.CreateImageInput{Image: &img}); err != nil {
				return err
			}
			f := &models.ImageFile{BaseFile: &models.BaseFile{Basename: name, Path: path, ParentFolderID: folder.ID, Size: int64(len(name)), CreatedAt: now, UpdatedAt: now}, Format: "png", Width: 1, Height: 1}
			if err := r.File.Create(ctx, f); err != nil {
				return err
			}
			if err := r.Image.AddFileID(ctx, img.ID, f.ID); err != nil {
				return err
			}
			_, err = r.Image.UpdatePartial(ctx, img.ID, models.ImagePartial{PrimaryFileID: &f.ID})
			return err
		}))
		return &img, path
	}
	generatedPaths := paths.NewPaths(t.TempDir(), "")
	destroy := func(img *models.Image, fail bool) {
		recorder := NewImageTrash(cfg)
		require.NotNil(t, recorder)
		d := &image.FileDeleter{Deleter: file.NewDeleter(), Paths: &generatedPaths}
		recorder.Attach(d)
		err := r.WithTxn(ctx, func(ctx context.Context) error {
			found, err := r.Image.Find(ctx, img.ID)
			if err != nil {
				return err
			}
			if err := service.Destroy(ctx, found, d, false, true, false); err != nil {
				return err
			}
			if fail {
				return errors.New("rolled back")
			}
			return nil
		})
		if fail {
			require.Error(t, err)
			d.Rollback()
			recorder.Finish(false)
			return
		}
		require.NoError(t, err)
		d.Commit()
		recorder.Finish(true)
	}
	store, ok := TrashStore(cfg)
	require.True(t, ok)
	require.Equal(t, filepath.Join(cacheDir, trashFolderName), store.Root)

	rolledBack, rolledBackPath := makeImage("rollback.png")
	destroy(rolledBack, true)
	require.FileExists(t, rolledBackPath)
	entries, err := store.List()
	require.NoError(t, err)
	require.Empty(t, entries)

	img, path := makeImage("deleted.png")
	destroy(img, false)
	require.NoFileExists(t, path)
	require.NoFileExists(t, path+".delete")
	entries, err = store.List()
	require.NoError(t, err)
	require.Len(t, entries, 1)
	e := entries[0]
	require.Equal(t, trash.StateReady, e.State)
	require.Equal(t, img.ID, e.MediaID)
	require.Equal(t, "deleted.png", e.Title)
	require.Len(t, e.Files, 1)
	require.Equal(t, path, e.Files[0].Original)
	data, err := os.ReadFile(e.Files[0].Stored)
	require.NoError(t, err)
	require.Equal(t, "deleted.png", string(data))
	var snapshot sqlite.ImageTrashSnapshot
	require.NoError(t, json.Unmarshal(e.Snapshot, &snapshot))
	require.Len(t, snapshot.Links["images_tags"], 1)
	require.Equal(t, "deleted.png", *snapshot.Image["title"].Text)

	// Disabled trash records nothing.
	cfg.SetInterface(config.TrashEnabled, false)
	require.Nil(t, NewImageTrash(cfg))
}
