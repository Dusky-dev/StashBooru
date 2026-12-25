//go:build integration

package manager

import (
	"archive/zip"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/file"
	stashimage "github.com/stashapp/stash/pkg/image"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/models/paths"
	"github.com/stashapp/stash/pkg/plugin"
	"github.com/stashapp/stash/pkg/sqlite"
	_ "github.com/stashapp/stash/pkg/sqlite/migrations"
	"github.com/stretchr/testify/require"
)

// purgeLibrary is a real library with two folders, a and b.
type purgeLibrary struct {
	t    *testing.T
	mgr  *Manager
	a, b string
}

func newPurgeLibrary(t *testing.T) *purgeLibrary {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	probePath, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe unavailable")
	}

	base := t.TempDir()
	l := &purgeLibrary{t: t, a: filepath.Join(base, "a"), b: filepath.Join(base, "b")}
	config.InitializeEmpty()
	cfg := config.GetInstance()
	cfg.SetConfigFile(filepath.Join(base, "config.yml"))
	cfg.SetInterface(config.Stash, []string{l.a, l.b})
	cfg.SetInterface(config.ImageExtensions, []string{"png"})
	cfg.SetInterface(config.VideoExtensions, []string{"mp4"})

	db := sqlite.NewDatabase()
	require.NoError(t, db.Open(filepath.Join(base, "purge.sqlite")))
	cfg.SetInterface(config.Database, filepath.Join(base, "purge.sqlite"))
	jobs := job.NewManager()
	l.mgr = &Manager{
		Config: cfg, Database: db, Repository: db.Repository(), JobManager: jobs,
		FFMpeg: ffmpeg.NewEncoder(ffmpegPath), FFProbe: ffmpeg.NewFFProbe(probePath),
		PluginCache: plugin.NewCache(cfg), Paths: &paths.Paths{}, scanSubs: &subscriptionManager{},
		ImageService: &stashimage.Service{File: db.File, Repository: db.Image},
	}
	generated := paths.NewPaths(filepath.Join(base, "generated"), filepath.Join(base, "blobs"))
	l.mgr.Paths = &generated
	previous := instance
	instance = l.mgr
	t.Cleanup(func() {
		jobs.Stop()
		instance = previous
		require.NoError(t, db.Close())
	})

	// a file that stays put, so that neither folder is ever empty
	l.write(filepath.Join(l.a, "stays.png"), 1)
	l.write(filepath.Join(l.b, "stays.png"), 2)
	return l
}

// write creates an image whose contents depend on seed.
func (l *purgeLibrary) write(path string, seed int) {
	l.t.Helper()
	require.NoError(l.t, os.MkdirAll(filepath.Dir(path), 0755))
	img := image.NewRGBA(image.Rect(0, 0, 8+seed, 8))
	img.Set(0, 0, color.RGBA{R: uint8(seed), A: 255})
	f, err := os.Create(path)
	require.NoError(l.t, err)
	require.NoError(l.t, png.Encode(f, img))
	require.NoError(l.t, f.Close())
}

func (l *purgeLibrary) move(from, to string) {
	l.t.Helper()
	require.NoError(l.t, os.MkdirAll(filepath.Dir(to), 0755))
	require.NoError(l.t, os.Rename(from, to))
}

// run waits for a queued job and returns its error.
func (l *purgeLibrary) run(exec job.JobExec) error {
	l.t.Helper()
	done := make(chan error, 1)
	l.mgr.JobManager.Add(context.Background(), "test", job.MakeJobExec(func(ctx context.Context, p *job.Progress) error {
		err := errors.New("job panicked")
		defer func() { done <- err }()
		err = exec.Execute(ctx, p)
		return err
	}))
	select {
	case err := <-done:
		return err
	case <-time.After(30 * time.Second):
		l.t.Fatal("job did not finish")
		return nil
	}
}

func (l *purgeLibrary) scan() {
	l.t.Helper()
	require.NoError(l.t, l.run(job.MakeJobExec(func(ctx context.Context, p *job.Progress) error {
		return l.mgr.ScanNow(ctx, ScanMetadataInput{}, p)
	})))
}

func (l *purgeLibrary) verifyJob(options file.VerifyOptions) *verifyJob {
	return &verifyJob{
		verifier: &file.Verifier{
			FS: &file.OsFS{}, Repository: file.NewRepository(l.mgr.Repository),
			PurgeHandlers: []file.PurgeHandler{&purgeHandler{}},
		},
		repository: l.mgr.Repository, options: options,
		scanSubs: l.mgr.scanSubs, scanFirst: l.mgr.scanBeforePurge,
	}
}

func (l *purgeLibrary) clean(paths ...string) error {
	l.t.Helper()
	return l.run(l.verifyJob(file.VerifyOptions{Paths: paths, PurgeMissing: true}))
}

// imageAt returns the ID of the image at path, or 0.
func (l *purgeLibrary) imageAt(path string) (id int) {
	l.t.Helper()
	require.NoError(l.t, l.mgr.Repository.WithReadTxn(context.Background(), func(ctx context.Context) error {
		f, err := l.mgr.Repository.File.FindByPath(ctx, path, true)
		if err != nil || f == nil {
			return err
		}
		images, err := l.mgr.Repository.Image.FindByFileID(ctx, f.Base().ID)
		if err != nil {
			return err
		}
		require.Len(l.t, images, 1)
		id = images[0].ID
		return nil
	}))
	return id
}

func (l *purgeLibrary) folderKnown(path string) (known bool) {
	l.t.Helper()
	require.NoError(l.t, l.mgr.Repository.WithReadTxn(context.Background(), func(ctx context.Context) error {
		f, err := l.mgr.Repository.Folder.FindByPath(ctx, path, true)
		known = f != nil
		return err
	}))
	return known
}

func TestCleanKeepsMovedFilesAndRemovesDeletedOnes(t *testing.T) {
	l := newPurgeLibrary(t)
	moved, renamed, deleted := filepath.Join(l.a, "moved.png"), filepath.Join(l.a, "sub", "old.png"), filepath.Join(l.a, "deleted.png")
	l.write(moved, 10)
	l.write(renamed, 11)
	l.write(deleted, 12)
	l.scan()
	movedID, renamedID := l.imageAt(moved), l.imageAt(renamed)
	require.NotZero(t, movedID)
	require.NotZero(t, renamedID)

	l.move(moved, filepath.Join(l.b, "moved.png"))
	l.move(renamed, filepath.Join(l.b, "other", "new.png"))
	require.NoError(t, os.Remove(filepath.Dir(renamed)))
	require.NoError(t, os.Remove(deleted))

	// only folder a is cleaned, while the files moved to b
	require.NoError(t, l.clean(l.a))

	require.Equal(t, movedID, l.imageAt(filepath.Join(l.b, "moved.png")))
	require.Equal(t, renamedID, l.imageAt(filepath.Join(l.b, "other", "new.png")))
	require.Zero(t, l.imageAt(moved))
	require.Zero(t, l.imageAt(deleted))
	require.NotZero(t, l.imageAt(filepath.Join(l.a, "stays.png")))
}

func TestCleanKeepsUnreachableLibraryFolder(t *testing.T) {
	for name, emptyMount := range map[string]bool{"missing": false, "empty mount point": true} {
		t.Run(name, func(t *testing.T) {
			l := newPurgeLibrary(t)
			inB, deleted := filepath.Join(l.b, "sub", "x.png"), filepath.Join(l.a, "deleted.png")
			l.write(inB, 10)
			l.write(deleted, 11)
			l.scan()
			id := l.imageAt(inB)
			require.NotZero(t, id)

			require.NoError(t, os.Remove(deleted))
			l.move(l.b, l.b+"-unplugged")
			if emptyMount {
				require.NoError(t, os.Mkdir(l.b, 0755))
			}
			require.NoError(t, l.clean())

			require.Equal(t, id, l.imageAt(inB))
			require.True(t, l.folderKnown(filepath.Dir(inB)))
			require.True(t, l.folderKnown(l.b))
			require.Zero(t, l.imageAt(deleted), "the reachable folder is still cleaned")
		})
	}
}

func TestCleanKeepsEntriesBehindBrokenLink(t *testing.T) {
	l := newPurgeLibrary(t)
	drive := filepath.Join(filepath.Dir(l.a), "drive")
	l.write(filepath.Join(drive, "sub", "x.png"), 10)
	link := filepath.Join(l.a, "link")
	if err := os.Symlink(drive, link); err != nil {
		t.Skip("symlinks unavailable")
	}
	l.scan()
	linked := filepath.Join(link, "sub", "x.png")
	id := l.imageAt(linked)
	require.NotZero(t, id)

	l.move(drive, drive+"-unplugged")
	require.NoError(t, l.clean())
	require.Equal(t, id, l.imageAt(linked))
	require.True(t, l.folderKnown(link))

	// removing the link itself is a real removal
	require.NoError(t, os.Remove(link))
	require.NoError(t, l.clean())
	require.Zero(t, l.imageAt(linked))
	require.False(t, l.folderKnown(link))
}

func TestCleanKeepsEntryWhenItsNewLocationCannotBeRead(t *testing.T) {
	l := newPurgeLibrary(t)
	old, deleted := filepath.Join(l.a, "sub", "x.png"), filepath.Join(l.a, "sub", "deleted.png")
	l.write(old, 10)
	l.write(deleted, 200)
	l.scan()
	id := l.imageAt(old)
	require.NotZero(t, id)

	info, err := os.Stat(old)
	require.NoError(t, err)
	deletedInfo, err := os.Stat(deleted)
	require.NoError(t, err)
	require.NotEqual(t, info.Size(), deletedInfo.Size())
	require.NoError(t, os.RemoveAll(filepath.Dir(old)))
	// a broken video fails to scan, standing in for any file that cannot be read
	require.NoError(t, os.WriteFile(filepath.Join(l.b, "x.mp4"), make([]byte, info.Size()), 0644))

	require.NoError(t, l.clean())
	require.Equal(t, id, l.imageAt(old))
	require.True(t, l.folderKnown(filepath.Dir(old)))
	require.Zero(t, l.imageAt(deleted))
}

func TestPurgeMissingFindsMovedAndReturnedFilesFirst(t *testing.T) {
	l := newPurgeLibrary(t)
	moved, returned, deleted := filepath.Join(l.a, "moved.png"), filepath.Join(l.a, "returned.png"), filepath.Join(l.a, "deleted.png")
	for i, p := range []string{moved, returned, deleted} {
		l.write(p, 10+i)
	}
	inB := filepath.Join(l.b, "x.png")
	l.write(inB, 20)
	l.scan()
	movedID, returnedID, inBID := l.imageAt(moved), l.imageAt(returned), l.imageAt(inB)

	l.move(moved, filepath.Join(l.a, "new", "moved.png"))
	l.move(returned, returned+".away")
	require.NoError(t, os.Remove(deleted))
	l.move(l.b, l.b+"-unplugged")
	// marks all of them missing without removing anything
	require.NoError(t, l.run(l.verifyJob(file.VerifyOptions{})))
	l.move(returned+".away", returned)

	require.NoError(t, l.run(l.purgeJob()))
	require.Equal(t, movedID, l.imageAt(filepath.Join(l.a, "new", "moved.png")))
	require.Equal(t, returnedID, l.imageAt(returned))
	require.Equal(t, inBID, l.imageAt(inB))
	require.Zero(t, l.imageAt(deleted))
}

func (l *purgeLibrary) purgeJob() *purgeMissingJob {
	return &purgeMissingJob{
		purger:     &file.MissingPurger{Repository: file.NewRepository(l.mgr.Repository), PurgeHandlers: []file.PurgeHandler{&purgeHandler{}}},
		repository: l.mgr.Repository, scanSubs: l.mgr.scanSubs, scanFirst: l.mgr.scanBeforePurge,
	}
}

func TestCleanKeepsDriveMountedInsideLibraryFolder(t *testing.T) {
	l := newPurgeLibrary(t)
	disk, emptied := filepath.Join(l.a, "disk1"), filepath.Join(l.a, "emptied")
	onDisk := filepath.Join(disk, "sub", "x.png")
	l.write(onDisk, 10)
	l.write(filepath.Join(emptied, "x.png"), 11)
	l.scan()
	id := l.imageAt(onDisk)
	require.NotZero(t, id)

	l.move(disk, filepath.Join(filepath.Dir(l.a), "unplugged"))
	require.NoError(t, os.Mkdir(disk, 0755))
	before := time.Now().Add(-24 * time.Hour)
	require.NoError(t, os.Chtimes(disk, before, before))
	require.NoError(t, os.Remove(filepath.Join(emptied, "x.png")))

	require.NoError(t, l.clean())
	require.Equal(t, id, l.imageAt(onDisk))
	require.True(t, l.folderKnown(filepath.Dir(onDisk)))
	require.Zero(t, l.imageAt(filepath.Join(emptied, "x.png")), "a folder the user emptied is cleaned")
}

func TestPurgeMissingKeepsContentsOfMovedAndReturnedZips(t *testing.T) {
	l := newPurgeLibrary(t)
	l.mgr.Config.SetInterface(config.GalleryExtensions, []string{"zip"})
	writeZip := func(path string, seed int) {
		src := filepath.Join(t.TempDir(), "x.png")
		l.write(src, seed)
		data, err := os.ReadFile(src)
		require.NoError(t, err)
		f, err := os.Create(path)
		require.NoError(t, err)
		w := zip.NewWriter(f)
		e, err := w.Create("in/x.png")
		require.NoError(t, err)
		_, err = e.Write(data)
		require.NoError(t, err)
		require.NoError(t, w.Close())
		require.NoError(t, f.Close())
	}
	moved, touched, broken := filepath.Join(l.a, "moved.zip"), filepath.Join(l.a, "touched.zip"), filepath.Join(l.a, "broken.zip")
	deleted := filepath.Join(l.a, "deleted.zip")
	inside := func(p string) string { return filepath.Join(p, "in", "x.png") }
	ids := map[string]int{}
	for i, p := range []string{moved, touched, broken, deleted} {
		writeZip(p, 10+i)
	}
	l.scan()
	for _, p := range []string{moved, touched, broken, deleted} {
		ids[p] = l.imageAt(inside(p))
		require.NotZero(t, ids[p])
		l.move(p, p+".away")
	}
	require.NoError(t, l.run(l.verifyJob(file.VerifyOptions{})))

	newPath := filepath.Join(l.b, "new", "moved.zip")
	l.move(moved+".away", newPath)
	l.move(touched+".away", touched)
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(touched, later, later))
	l.move(broken+".away", broken)
	require.NoError(t, os.WriteFile(broken, []byte("not a zip"), 0644))

	// the second run no longer sees the zips as newly returned
	for i := 0; i < 2; i++ {
		require.NoError(t, l.run(l.purgeJob()))
		require.Equal(t, ids[moved], l.imageAt(inside(newPath)))
		require.Equal(t, ids[touched], l.imageAt(inside(touched)))
		require.Equal(t, ids[broken], l.imageAt(inside(broken)))
		require.Zero(t, l.imageAt(inside(deleted)))
	}
}

// A file that is there again when it is about to be removed must stay, even
// if the scan could not update its entry.
func TestPurgeMissingKeepsPresentFiles(t *testing.T) {
	l := newPurgeLibrary(t)
	path := filepath.Join(l.a, "x.png")
	l.write(path, 10)
	l.scan()
	l.move(path, path+".away")
	require.NoError(t, l.run(l.verifyJob(file.VerifyOptions{})))
	l.move(path+".away", path)

	noScan := func(context.Context, *job.Progress) (file.PurgeGuard, error) {
		return newMissingGuard(l.mgr.Config, nil), nil
	}
	j := l.purgeJob()
	j.scanFirst = noScan
	require.NoError(t, l.run(j))
	require.NotZero(t, l.imageAt(path))

	// unless it is now excluded from the library
	l.mgr.Config.SetInterface(config.ImageExclude, []string{"x\\.png$"})
	require.NoError(t, l.run(j))
	require.Zero(t, l.imageAt(path))
}

func TestPurgeStopsWhenScanFailsOrIsCancelled(t *testing.T) {
	l := newPurgeLibrary(t)
	deleted := filepath.Join(l.a, "deleted.png")
	l.write(deleted, 10)
	l.scan()
	require.NoError(t, os.Remove(deleted))
	require.NoError(t, l.run(l.verifyJob(file.VerifyOptions{})))

	purge := func(scan scanFirstFunc) *purgeMissingJob {
		j := l.purgeJob()
		j.scanFirst = scan
		return j
	}
	failed := func(context.Context, *job.Progress) (file.PurgeGuard, error) { return nil, errors.New("scan failed") }
	verify := l.verifyJob(file.VerifyOptions{PurgeMissing: true})
	verify.scanFirst = failed
	require.Error(t, l.run(verify))
	require.Error(t, l.run(purge(failed)))
	require.NotZero(t, l.imageAt(deleted))

	// a real scan without ffmpeg fails too
	encoder := l.mgr.FFMpeg
	l.mgr.FFMpeg = nil
	require.ErrorContains(t, l.run(purge(l.mgr.scanBeforePurge)), "nothing was removed")
	l.mgr.FFMpeg = encoder
	require.NotZero(t, l.imageAt(deleted))

	// cancelling during the scan
	started := make(chan struct{})
	finished := make(chan struct{})
	id := l.mgr.JobManager.Add(context.Background(), "test", job.MakeJobExec(func(ctx context.Context, p *job.Progress) error {
		defer close(finished)
		return purge(func(ctx context.Context, p *job.Progress) (file.PurgeGuard, error) {
			close(started)
			<-ctx.Done()
			return l.mgr.scanBeforePurge(ctx, p)
		}).Execute(ctx, p)
	}))
	<-started
	l.mgr.JobManager.CancelJob(id)
	<-finished
	require.NotZero(t, l.imageAt(deleted))
}

func TestScanProblems(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "broken")
	require.NoError(t, os.Symlink(filepath.Join(dir, "nowhere"), link))

	var p scanProblems
	p.walkError(filepath.Join(dir, "lost+found"), os.ErrPermission)
	p.walkError(filepath.Join(dir, "$RECYCLE.BIN"), os.ErrPermission)
	p.walkError(link, os.ErrNotExist)
	require.NoError(t, p.err)
	p.walkError(filepath.Join(dir, "private"), os.ErrPermission)
	require.ErrorIs(t, p.err, os.ErrPermission)
}
