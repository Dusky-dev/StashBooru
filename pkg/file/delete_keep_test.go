package file

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDeleterKeepAtMovesOnCommitAndRestoresOnRollback(t *testing.T) {
	dir := t.TempDir()
	kept := filepath.Join(dir, "kept.jpg")
	gone := filepath.Join(dir, "gone.jpg")
	dest := filepath.Join(dir, "trash", "entry", "kept.jpg")
	for _, p := range []string{kept, gone} {
		require.NoError(t, os.WriteFile(p, []byte(p), 0644))
	}

	d := NewDeleter()
	require.NoError(t, d.Files([]string{kept, gone}))
	d.KeepAt(kept, dest)
	d.Commit()
	require.NoFileExists(t, kept)
	require.NoFileExists(t, kept+deleteFileSuffix)
	require.NoFileExists(t, gone+deleteFileSuffix)
	data, err := os.ReadFile(dest)
	require.NoError(t, err)
	require.Equal(t, kept, string(data))

	// Rollback puts the file back and forgets the destination.
	require.NoError(t, os.WriteFile(kept, []byte("again"), 0644))
	d = NewDeleter()
	require.NoError(t, d.Files([]string{kept}))
	d.KeepAt(kept, filepath.Join(dir, "trash", "other", "kept.jpg"))
	d.Rollback()
	require.FileExists(t, kept)
	require.NoDirExists(t, filepath.Join(dir, "trash", "other"))
}

func TestDeleterKeepAtWithNativeTrash(t *testing.T) {
	dir := t.TempDir()
	native := filepath.Join(dir, "native")
	require.NoError(t, os.MkdirAll(native, 0755))
	kept := filepath.Join(dir, "kept.jpg")
	require.NoError(t, os.WriteFile(kept, []byte("x"), 0644))
	dest := filepath.Join(dir, "trash", "entry", "kept.jpg")

	d := NewDeleterWithTrash(native)
	require.NoError(t, d.Files([]string{kept}))
	d.KeepAt(kept, dest)
	d.Commit()
	require.FileExists(t, dest)
	entries, err := os.ReadDir(native)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestDeleterKeepAtReportsFailedMove(t *testing.T) {
	dir := t.TempDir()
	kept := filepath.Join(dir, "kept.jpg")
	require.NoError(t, os.WriteFile(kept, []byte("x"), 0644))
	blocker := filepath.Join(dir, "blocker")
	require.NoError(t, os.WriteFile(blocker, []byte("file, not folder"), 0644))

	d := NewDeleter()
	require.NoError(t, d.Files([]string{kept}))
	d.KeepAt(kept, filepath.Join(blocker, "kept.jpg"))
	d.Commit()
	left, ok := d.KeepFailed(kept)
	require.True(t, ok)
	require.Equal(t, kept+deleteFileSuffix, left)
	require.FileExists(t, left)
}
