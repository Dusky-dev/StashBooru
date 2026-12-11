package trash

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func addStored(t *testing.T, s Store, e *Entry, name string, size int) {
	t.Helper()
	dest := s.AddFile(e, filepath.Join("/library", name), int64(size), true)
	require.NoError(t, os.MkdirAll(filepath.Dir(dest), 0755))
	require.NoError(t, os.WriteFile(dest, make([]byte, size), 0644))
	require.NoError(t, s.Finish(e))
}

func TestStoreLifecycle(t *testing.T) {
	s := Store{Root: t.TempDir()}
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	e, err := s.Create(KindImage, 7, "Seven", map[string]int{"a": 1}, now)
	require.NoError(t, err)
	require.Equal(t, StatePending, e.State)
	addStored(t, s, e, "seven.jpg", 10)
	require.Equal(t, StateReady, e.State)

	missing, err := s.Create(KindImage, 8, "Eight", nil, now.Add(time.Minute))
	require.NoError(t, err)
	s.AddFile(missing, "/library/eight.jpg", 5, true)
	s.AddFile(missing, "/library/kept.jpg", 5, false)
	require.NoError(t, s.Finish(missing))
	require.Equal(t, StateIncomplete, missing.State)
	require.EqualValues(t, 5, missing.Size())

	// Foreign folders and files are never listed or removed.
	foreign := filepath.Join(s.Root, "not-ours")
	require.NoError(t, os.MkdirAll(foreign, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(foreign, manifestName), []byte(`{"magic":"other","id":"not-ours"}`), 0644))
	require.ErrorIs(t, s.Remove("not-ours"), ErrNotFound)
	require.ErrorIs(t, s.Remove("../x"), ErrNotFound)

	list, err := s.List()
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, missing.ID, list[0].ID)

	got, err := s.Get(e.ID)
	require.NoError(t, err)
	require.JSONEq(t, `{"a":1}`, string(got.Snapshot))

	require.NoError(t, s.Remove(e.ID))
	require.NoDirExists(t, filepath.Join(s.Root, e.ID))
	require.DirExists(t, foreign)
}

func TestStorePurge(t *testing.T) {
	s := Store{Root: t.TempDir()}
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	mk := func(age time.Duration, size int) *Entry {
		e, err := s.Create(KindImage, 1, "", nil, now.Add(-age))
		require.NoError(t, err)
		addStored(t, s, e, "f.jpg", size)
		return e
	}
	old := mk(40*24*time.Hour, 1)
	a := mk(3*time.Hour, 30)
	b := mk(2*time.Hour, 30)
	newest := mk(time.Hour, 100) // over the limit by itself

	removed, err := s.Purge(now, 30*24*time.Hour, 50)
	require.NoError(t, err)
	var ids []string
	for _, e := range removed {
		ids = append(ids, e.ID)
	}
	require.Equal(t, []string{old.ID, a.ID, b.ID}, ids)
	list, err := s.List()
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, newest.ID, list[0].ID)

	// No limits: nothing else goes.
	removed, err = s.Purge(now, 0, -1)
	require.NoError(t, err)
	require.Empty(t, removed)
}

func TestStorePreview(t *testing.T) {
	s := Store{Root: t.TempDir()}
	now := time.Now()
	e, err := s.Create(KindImage, 1, "", nil, now)
	require.NoError(t, err)
	require.Empty(t, s.PreviewPath(e))

	addStored(t, s, e, "photo.png", 3)
	require.Equal(t, filepath.Join(s.Root, e.ID, "files", "0-photo.png"), s.PreviewPath(e))

	thumb := filepath.Join(t.TempDir(), "thumb.jpg")
	require.NoError(t, os.WriteFile(thumb, []byte("jpg"), 0644))
	require.NoError(t, s.SaveThumbnail(e, thumb))
	require.Equal(t, filepath.Join(s.Root, e.ID, thumbnailName), s.PreviewPath(e))
	require.Equal(t, filepath.Join(s.Root, e.ID, "files", "0-photo.png"), s.OriginalPath(e), "full size is the file, not the thumbnail")

	// A file left outside the entry is never a preview.
	kept, err := s.Create(KindImage, 2, "", nil, now)
	require.NoError(t, err)
	s.AddFile(kept, "/library/x.png", 1, true)
	kept.Files[0].LeftAt = "/library/x.png.delete"
	require.Empty(t, s.PreviewPath(kept))
	require.Empty(t, s.OriginalPath(kept))
}
