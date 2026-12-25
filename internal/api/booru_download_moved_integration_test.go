//go:build integration

package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/booru"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/mediaconvert"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/require"
)

// movedDownload is a library with two folders and one downloaded file that a
// person can move between them.
type movedDownload struct {
	t        *testing.T
	rs       booruBrowserRoutes
	library  string
	from, to string
	source   booru.Source
	post     booru.Post
	md5      string
}

func newMovedDownload(t *testing.T) *movedDownload {
	t.Helper()
	fixture := newP06SQLiteFixture(t)
	library := t.TempDir()
	m := &movedDownload{
		t: t, library: library,
		from: filepath.Join(library, "folder1"), to: filepath.Join(library, "folder2"),
		source: booru.Defaults()[0],
	}
	m.rs = booruBrowserRoutes{
		configPath: t.TempDir(), repository: fixture.repository,
		libraryRoots: func() []string { return []string{library} },
	}
	require.NoError(t, os.Mkdir(m.from, 0o755))
	require.NoError(t, os.Mkdir(m.to, 0o755))
	m.post = booru.Post{ID: "1", OriginalURL: m.source.URL + "/file.png", PostURL: m.source.URL + "/posts/1"}
	return m
}

func (m *movedDownload) write(path, content string) string {
	m.t.Helper()
	require.NoError(m.t, os.WriteFile(path, []byte(content), 0o600))
	hash, err := mediaconvert.MD5(path)
	require.NoError(m.t, err)
	return hash
}

// register adds an Image or Video whose file a scan last saw at path. hash may
// be empty, as MD5s of videos are optional.
func (m *movedDownload) register(kind, path, hash string) string {
	m.t.Helper()
	id := 0
	require.NoError(m.t, m.rs.repository.WithTxn(context.Background(), func(ctx context.Context) error {
		folder, err := m.rs.repository.Folder.FindByPath(ctx, filepath.Dir(path), true)
		require.NoError(m.t, err)
		if folder == nil {
			folder = &models.Folder{Path: filepath.Dir(path)}
			require.NoError(m.t, m.rs.repository.Folder.Create(ctx, folder))
		}
		base := &models.BaseFile{Path: path, Basename: filepath.Base(path), ParentFolderID: folder.ID}
		if hash != "" {
			base.Fingerprints = models.Fingerprints{{Type: models.FingerprintTypeMD5, Fingerprint: hash}}
		}
		if kind == "scene" {
			require.NoError(m.t, m.rs.repository.File.Create(ctx, &models.VideoFile{BaseFile: base}))
			scene := models.NewScene()
			require.NoError(m.t, m.rs.repository.Scene.Create(ctx, &scene, []models.FileID{base.ID}))
			id = scene.ID
			return nil
		}
		require.NoError(m.t, m.rs.repository.File.Create(ctx, &models.ImageFile{BaseFile: base, Format: "png", Width: 1, Height: 1}))
		image := models.NewImage()
		require.NoError(m.t, m.rs.repository.Image.Create(ctx, &models.CreateImageInput{Image: &image, FileIDs: []models.FileID{base.ID}}))
		id = image.ID
		return nil
	}))
	return strconv.Itoa(id)
}

func (m *movedDownload) receipt(hash string, library *booruLibraryResult) {
	m.t.Helper()
	require.NoError(m.t, m.rs.saveDownloadReceipt(booruDownloadReceipt{
		Source: m.source.Public(), Post: m.post, Directory: m.from,
		SavedPath: filepath.Join(m.from, "1.png"), OriginalMD5: hash, OutputMD5: hash, Library: library,
	}))
}

func (m *movedDownload) reuse(destination string) *booruDownloadReceipt {
	post := m.post
	post.MD5 = ""
	return m.rs.reusableDownloadReceipt(destination, m.source, post, false)
}

func TestBooruReceiptFollowsMovedLibraryFile(t *testing.T) {
	for _, kind := range []string{"image", "scene"} {
		t.Run(kind, func(t *testing.T) {
			m := newMovedDownload(t)
			moved := filepath.Join(m.to, "renamed.png")
			hash := m.write(moved, "original")
			// Without a stored MD5 only the item's ID leads to the file.
			id := m.register(kind, moved, "")
			m.receipt(hash, &booruLibraryResult{Kind: kind, ID: id, Path: filepath.Join(m.from, "1.png")})

			receipt := m.reuse(m.from)
			require.NotNil(t, receipt, "moved file not found")
			path, _ := receipt.fileForRetry()
			require.Equal(t, moved, path)
			require.Equal(t, moved, receipt.SavedPath)

			// Downloading into the folder the file is in now.
			require.NotNil(t, m.reuse(m.to))
			// Another folder still gets its own copy.
			other := filepath.Join(m.library, "folder3")
			require.NoError(t, os.Mkdir(other, 0o755))
			require.Nil(t, m.reuse(other))
		})
	}
}

// Clean before the scan removes the item, so the scan adds it with a new ID.
func TestBooruReceiptFindsMovedFileUnderNewID(t *testing.T) {
	for _, kind := range []string{"image", "scene"} {
		t.Run(kind, func(t *testing.T) {
			m := newMovedDownload(t)
			moved := filepath.Join(m.to, "1.png")
			hash := m.write(moved, "original")
			m.register(kind, moved, hash)
			m.receipt(hash, &booruLibraryResult{Kind: kind, ID: "99999", Path: filepath.Join(m.from, "1.png")})

			receipt := m.reuse(m.from)
			require.NotNil(t, receipt, "file added again after Clean not found")
			require.Equal(t, moved, receipt.Library.Path)
		})
	}
}

// The first import failed, so the receipt names no library item.
func TestBooruReceiptFindsMovedFileThatWasNeverImported(t *testing.T) {
	m := newMovedDownload(t)
	moved := filepath.Join(m.to, "1.png")
	hash := m.write(moved, "original")
	m.register("image", moved, hash)
	require.NoError(t, m.rs.saveDownloadReceipt(booruDownloadReceipt{
		Source: m.source.Public(), Post: m.post, Directory: m.from,
		SavedPath: filepath.Join(m.from, "1.png"), OriginalMD5: hash,
	}))

	receipt := m.reuse(m.from)
	require.NotNil(t, receipt)
	path, _ := receipt.fileForRetry()
	require.Equal(t, moved, path)
}

func TestBooruReceiptIgnoresMovedFileItCannotUse(t *testing.T) {
	t.Run("different contents", func(t *testing.T) {
		m := newMovedDownload(t)
		moved := filepath.Join(m.to, "1.png")
		hash := m.write(moved, "original")
		id := m.register("image", moved, hash)
		m.write(moved, "edited")
		m.receipt(hash, &booruLibraryResult{Kind: "image", ID: id, Path: filepath.Join(m.from, "1.png")})
		require.Nil(t, m.reuse(m.from))
	})
	t.Run("outside the library", func(t *testing.T) {
		m := newMovedDownload(t)
		moved := filepath.Join(t.TempDir(), "1.png")
		hash := m.write(moved, "original")
		id := m.register("image", moved, hash)
		m.receipt(hash, &booruLibraryResult{Kind: "image", ID: id, Path: filepath.Join(m.from, "1.png")})
		require.Nil(t, m.reuse(m.from))
	})
	t.Run("deleted", func(t *testing.T) {
		m := newMovedDownload(t)
		missing := filepath.Join(m.from, "1.png")
		hash := m.write(missing, "original")
		id := m.register("image", missing, hash)
		require.NoError(t, os.Remove(missing))
		m.receipt(hash, &booruLibraryResult{Kind: "image", ID: id, Path: missing})
		require.Nil(t, m.reuse(m.from))
	})
}

// The whole download, twice: the second repeat reads the receipt that the
// first one updated.
func TestBooruRepeatedDownloadKeepsMovedFile(t *testing.T) {
	m := newMovedDownload(t)
	jobs := job.NewManager()
	defer jobs.Stop()
	id := ""
	imported := []string{}
	m.rs.client, m.rs.jobs, m.rs.downloads = &browserToolsClient{}, jobs, manager.NewDownloadStore()
	m.rs.importFile = func(_ context.Context, path string, _ booru.Source, _ booru.Post, _ bool, _ *job.Progress) (booruLibraryResult, error) {
		imported = append(imported, path)
		return booruLibraryResult{Kind: "image", ID: id, Path: path}, nil
	}
	key := rememberBooruPost(m.source, m.post)
	download := func() booruDownloadState {
		w := httptest.NewRecorder()
		body := booruTestJSON(t, map[string]any{"key": key, "destination": m.from})
		m.rs.StartDownload(w, toolRequest("POST", "/", string(body), "application/json"))
		var reply struct {
			JobID int
			Token string
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &reply), w.Body.String())
		require.NotZero(t, reply.JobID, w.Body.String())
		return waitBooruDownload(t, m.rs, reply.JobID, reply.Token)
	}
	first := download()
	require.Equal(t, "complete", first.Status, first.Error)
	// The person moves the file and scans.
	moved := filepath.Join(m.to, filepath.Base(first.SavedPath))
	require.NoError(t, os.Rename(first.SavedPath, moved))
	id = m.register("image", moved, first.OriginalMD5)
	// Give the receipt the real ID the import would have recorded.
	name := receiptName(m.source.Instance(), m.post.ID)
	saved, ok := readIdentityReceipt(filepath.Join(m.rs.configPath, "booru-download-history", name))
	require.True(t, ok)
	saved.Library.ID = id
	require.NoError(t, m.rs.saveDownloadReceipt(saved))

	for range 2 {
		again := download()
		require.Equal(t, "complete", again.Status, again.Error)
		require.Equal(t, moved, again.SavedPath)
		entries, err := os.ReadDir(m.from)
		require.NoError(t, err)
		require.Empty(t, entries, "a second copy was downloaded")
	}
	require.Equal(t, []string{first.SavedPath, moved, moved}, imported)
}

// A file moved deeper into its own folder, or reached through a linked folder,
// counts as being in the folder chosen now.
func TestBooruReceiptFindsMovedFileInsideChosenFolder(t *testing.T) {
	t.Run("subfolder", func(t *testing.T) {
		m := newMovedDownload(t)
		sub := filepath.Join(m.from, "sub")
		require.NoError(t, os.Mkdir(sub, 0o755))
		moved := filepath.Join(sub, "renamed.png")
		hash := m.write(moved, "original")
		id := m.register("image", moved, hash)
		m.receipt(hash, &booruLibraryResult{Kind: "image", ID: id, Path: filepath.Join(m.from, "1.png")})
		receipt := m.reuse(sub)
		require.NotNil(t, receipt)
		// And again, once the receipt has the new path.
		require.NoError(t, m.rs.saveDownloadReceipt(*receipt))
		require.NotNil(t, m.reuse(sub))
	})
	t.Run("linked folder", func(t *testing.T) {
		m := newMovedDownload(t)
		link := filepath.Join(m.library, "link")
		require.NoError(t, os.Symlink(m.to, link))
		moved := filepath.Join(link, "1.png")
		hash := m.write(moved, "original")
		id := m.register("image", moved, hash)
		m.receipt(hash, &booruLibraryResult{Kind: "image", ID: id, Path: filepath.Join(m.from, "1.png")})
		destination, err := m.rs.destination(link)
		require.NoError(t, err)
		require.NotNil(t, m.reuse(destination))
	})
	t.Run("copy in the chosen folder first", func(t *testing.T) {
		m := newMovedDownload(t)
		elsewhere, chosen := filepath.Join(m.library, "a.png"), filepath.Join(m.to, "b.png")
		hash := m.write(elsewhere, "original")
		m.write(chosen, "original")
		m.register("image", elsewhere, hash)
		m.register("image", chosen, hash)
		m.receipt(hash, &booruLibraryResult{Kind: "image", ID: "99999", Path: filepath.Join(m.from, "1.png")})
		receipt := m.reuse(m.to)
		require.NotNil(t, receipt)
		require.Equal(t, chosen, receipt.Library.Path)
	})
}
