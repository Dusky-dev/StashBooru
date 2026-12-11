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
	"github.com/stashapp/stash/pkg/job"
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
			f := &models.ImageFile{BaseFile: &models.BaseFile{Basename: name, Path: path, ParentFolderID: folder.ID, Size: int64(len(name)), CreatedAt: now, UpdatedAt: now,
				Fingerprints: models.Fingerprints{{Type: models.FingerprintTypeMD5, Fingerprint: "md5-" + name}}}, Format: "png", Width: 1, Height: 1}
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
	thumb := generatedPaths.Generated.GetThumbnailPath("md5-deleted.png", models.DefaultGthumbWidth)
	require.NoError(t, os.MkdirAll(filepath.Dir(thumb), 0755))
	require.NoError(t, os.WriteFile(thumb, []byte("thumbnail"), 0644))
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
	data, err := os.ReadFile(store.StoredPath(e, e.Files[0]))
	require.NoError(t, err)
	require.Equal(t, "deleted.png", string(data))
	preview, err := os.ReadFile(store.PreviewPath(e))
	require.NoError(t, err)
	require.Equal(t, "thumbnail", string(preview))
	var snapshot sqlite.ImageTrashSnapshot
	require.NoError(t, json.Unmarshal(e.Snapshot, &snapshot))
	require.Len(t, snapshot.Links["images_tags"], 1)
	require.Equal(t, "deleted.png", *snapshot.Image["title"].Text)

	// Disabled trash records nothing.
	cfg.SetInterface(config.TrashEnabled, false)
	require.Nil(t, NewImageTrash(cfg))
}

func TestRestoreTrashEntry(t *testing.T) {
	cfg := config.InitializeEmpty()
	cfg.SetString(config.Cache, t.TempDir())
	db := sqlite.NewDatabase()
	require.NoError(t, db.Open(filepath.Join(t.TempDir(), "restore.sqlite")))
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	r := db.Repository()
	ctx := context.Background()
	root := t.TempDir()
	mgr := &Manager{Config: cfg, Repository: r}
	service := &image.Service{File: r.File, Repository: r.Image}
	generatedPaths := paths.NewPaths(t.TempDir(), "")
	store, _ := TrashStore(cfg)

	var folderID models.FolderID
	require.NoError(t, r.WithTxn(ctx, func(ctx context.Context) error {
		now := time.Now()
		folder := &models.Folder{Path: root, CreatedAt: now, UpdatedAt: now}
		err := r.Folder.Create(ctx, folder)
		folderID = folder.ID
		return err
	}))
	// addFile registers a file and attaches it to an Image: a new one when
	// imageID is 0 (what the scanner does), else the given one.
	addFile := func(ctx context.Context, path string, imageID int) (int, error) {
		now := time.Now()
		f := &models.ImageFile{BaseFile: &models.BaseFile{Basename: filepath.Base(path), Path: path, ParentFolderID: folderID, Size: 1, CreatedAt: now, UpdatedAt: now}, Format: "png", Width: 1, Height: 1}
		if err := r.File.Create(ctx, f); err != nil {
			return 0, err
		}
		if imageID == 0 {
			img := models.NewImage()
			if err := r.Image.Create(ctx, &models.CreateImageInput{Image: &img, FileIDs: []models.FileID{f.ID}}); err != nil {
				return 0, err
			}
			return img.ID, nil
		}
		return imageID, r.Image.AddFileID(ctx, imageID, f.ID)
	}
	mergeInto := 0
	scanFails := false
	realScan := trashScan
	t.Cleanup(func() { trashScan = realScan })
	trashScan = func(ctx context.Context, s *Manager, scanned []string, _ *job.Progress) error {
		if scanFails {
			return errors.New("scan failed")
		}
		return r.WithTxn(ctx, func(ctx context.Context) error {
			for _, p := range scanned {
				if _, err := addFile(ctx, p, mergeInto); err != nil {
					return err
				}
			}
			return nil
		})
	}

	trashed := func(name string) (*trash.Entry, string, int) {
		path := filepath.Join(root, name)
		require.NoError(t, os.WriteFile(path, []byte(name), 0644))
		var id int
		require.NoError(t, r.WithTxn(ctx, func(ctx context.Context) error {
			var err error
			if id, err = addFile(ctx, path, 0); err != nil {
				return err
			}
			tag := &models.Tag{Name: "tag " + name}
			if err := r.Tag.Create(ctx, &models.CreateTagInput{Tag: tag}); err != nil {
				return err
			}
			title := name
			_, err = r.Image.UpdatePartial(ctx, id, models.ImagePartial{
				Title:  models.NewOptionalString(title),
				TagIDs: &models.UpdateIDs{IDs: []int{tag.ID}, Mode: models.RelationshipUpdateModeSet},
			})
			return err
		}))
		recorder := NewImageTrash(cfg)
		d := &image.FileDeleter{Deleter: file.NewDeleter(), Paths: &generatedPaths}
		recorder.Attach(d)
		require.NoError(t, r.WithTxn(ctx, func(ctx context.Context) error {
			img, err := r.Image.Find(ctx, id)
			if err != nil {
				return err
			}
			return service.Destroy(ctx, img, d, false, true, true)
		}))
		d.Commit()
		recorder.Finish(true)
		entries, err := store.List()
		require.NoError(t, err)
		for _, e := range entries {
			if e.MediaID == id {
				return e, path, id
			}
		}
		t.Fatalf("no trash entry for %s", name)
		return nil, "", 0
	}
	restoredTitle := func(imageID int) string {
		var title string
		require.NoError(t, r.WithReadTxn(ctx, func(ctx context.Context) error {
			img, err := r.Image.Find(ctx, imageID)
			if err == nil && img != nil {
				title = img.Title
			}
			return err
		}))
		return title
	}

	t.Run("happy path", func(t *testing.T) {
		e, path, oldID := trashed("happy.png")
		require.NoFileExists(t, path)
		result, err := mgr.RestoreTrashEntry(ctx, e.ID, nil)
		require.NoError(t, err)
		require.NotEqual(t, oldID, result.ImageID)
		require.Empty(t, result.Skipped)
		require.FileExists(t, path)
		require.Equal(t, "happy.png", restoredTitle(result.ImageID))
		_, err = store.Get(e.ID)
		require.ErrorIs(t, err, trash.ErrNotFound)
	})

	t.Run("occupied original path", func(t *testing.T) {
		e, path, _ := trashed("occupied.png")
		require.NoError(t, os.WriteFile(path, []byte("new"), 0644))
		_, err := mgr.RestoreTrashEntry(ctx, e.ID, nil)
		require.ErrorContains(t, err, "already exists")
		data, _ := os.ReadFile(path)
		require.Equal(t, "new", string(data))
		require.NoError(t, os.Remove(path))
		_, err = store.Get(e.ID)
		require.NoError(t, err)
	})

	t.Run("failed scan can be retried", func(t *testing.T) {
		e, path, _ := trashed("retry.png")
		scanFails = true
		_, err := mgr.RestoreTrashEntry(ctx, e.ID, nil)
		require.ErrorContains(t, err, "scan failed")
		require.FileExists(t, path)
		scanFails = false
		result, err := mgr.RestoreTrashEntry(ctx, e.ID, nil)
		require.NoError(t, err)
		require.Equal(t, "retry.png", restoredTitle(result.ImageID))
	})

	t.Run("file merged into an existing Image is not overwritten", func(t *testing.T) {
		e, _, _ := trashed("merged.png")
		var existing int
		require.NoError(t, r.WithTxn(ctx, func(ctx context.Context) error {
			p := filepath.Join(root, "other.png")
			require.NoError(t, os.WriteFile(p, []byte("o"), 0644))
			var err error
			existing, err = addFile(ctx, p, 0)
			if err != nil {
				return err
			}
			_, err = r.Image.UpdatePartial(ctx, existing, models.ImagePartial{Title: models.NewOptionalString("keep me")})
			return err
		}))
		mergeInto = existing
		defer func() { mergeInto = 0 }()
		_, err := mgr.RestoreTrashEntry(ctx, e.ID, nil)
		require.ErrorContains(t, err, "existing Image")
		require.Equal(t, "keep me", restoredTitle(existing))
	})
}
