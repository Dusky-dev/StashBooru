//go:build integration

package manager

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/sqlite"
	"github.com/stretchr/testify/require"
)

// backupLibrary is a purgeLibrary with direct access to its database.
type backupLibrary struct {
	*purgeLibrary
	db *sql.DB
}

func newBackupLibrary(t *testing.T) *backupLibrary {
	l := newPurgeLibrary(t)
	cfg := l.mgr.Config
	cfg.SetInterface(config.BackupDirectoryPath, filepath.Join(filepath.Dir(l.a), "backups"))
	cfg.SetInterface(config.GalleryExtensions, []string{"zip"})
	cfg.SetInterface(config.CreateGalleriesFromFolders, true)
	db := l.mgr.Database
	db.SetBlobStoreOptions(sqlite.BlobStoreOptions{UseDatabase: true})
	l.mgr.SceneService = &scene.Service{File: db.File, Repository: db.Scene, MarkerRepository: db.SceneMarker, PluginCache: l.mgr.PluginCache, Paths: l.mgr.Paths, Config: cfg}

	raw, err := sql.Open("sqlite3", "file:"+cfg.GetDatabasePath()+"?_busy_timeout=5000&_fk=true")
	require.NoError(t, err)
	t.Cleanup(func() { raw.Close() })
	return &backupLibrary{purgeLibrary: l, db: raw}
}

func (l *backupLibrary) exec(query string, args ...any) int {
	l.t.Helper()
	res, err := l.db.Exec(query, args...)
	require.NoError(l.t, err, query)
	id, err := res.LastInsertId()
	require.NoError(l.t, err)
	return int(id)
}

func (l *backupLibrary) value(query string, args ...any) (ret string) {
	l.t.Helper()
	require.NoError(l.t, l.db.QueryRow(query, args...).Scan(&ret), query)
	return ret
}

// dump reads every row in the database, except for what changes on its own.
func (l *backupLibrary) dump() string {
	l.t.Helper()
	rows, err := l.db.Query(`SELECT name FROM sqlite_master WHERE type = 'table'
AND name NOT LIKE 'sqlite_%' AND name NOT LIKE '%embedding%' AND name != 'schema_migrations' ORDER BY name`)
	require.NoError(l.t, err)
	var tables []string
	for rows.Next() {
		var name string
		require.NoError(l.t, rows.Scan(&name))
		tables = append(tables, name)
	}
	require.NoError(l.t, rows.Close())

	var ret []string
	for _, table := range tables {
		rows, err := l.db.Query("SELECT * FROM " + table)
		require.NoError(l.t, err)
		columns, err := rows.Columns()
		require.NoError(l.t, err)
		for rows.Next() {
			values := make([]any, len(columns))
			pointers := make([]any, len(columns))
			for i := range values {
				pointers[i] = &values[i]
			}
			require.NoError(l.t, rows.Scan(pointers...))
			line := table
			for i, c := range columns {
				if c == "missing_since" || (c == "id" && (table == "galleries_chapters" || table == "scene_markers")) || c == "scene_marker_id" || (table == "visual_stacks" && (c == "version" || c == "updated_at")) {
					continue
				}
				line += fmt.Sprintf(" %s=%v", c, values[i])
			}
			ret = append(ret, line)
		}
		require.NoError(l.t, rows.Close())
	}
	sort.Strings(ret)
	return strings.Join(ret, "\n")
}

// keepTime runs remove, and then gives the library folder its old modification
// time. The folder stays, so the scan would record the new one.
func (l *backupLibrary) keepTime(remove func()) {
	l.t.Helper()
	info, err := os.Stat(l.a)
	require.NoError(l.t, err)
	// so that everything a run changes gets a different time
	time.Sleep(1100 * time.Millisecond)
	remove()
	require.NoError(l.t, os.Chtimes(l.a, info.ModTime(), info.ModTime()))
}

func (l *backupLibrary) backups() []*MaintenanceBackup {
	l.t.Helper()
	ret, err := l.mgr.MaintenanceBackups()
	require.NoError(l.t, err)
	return ret
}

func (l *backupLibrary) restore(id string) {
	l.t.Helper()
	require.NoError(l.t, l.run(job.MakeJobExec(func(ctx context.Context, p *job.Progress) error {
		return l.mgr.restoreMaintenanceBackup(ctx, newMaintenanceBackups(l.mgr.Config), id, p)
	})))
}

// tagged returns the title and Tags of the Image at path.
func (l *backupLibrary) tagged(path string) string {
	l.t.Helper()
	return l.value(`SELECT COALESCE(title, '') || ':' || COALESCE((SELECT GROUP_CONCAT(t.name) FROM images_tags it INNER JOIN tags t ON t.id = it.tag_id WHERE it.image_id = i.id), '')
FROM images i WHERE id = ?`, l.imageAt(path))
}

func (l *backupLibrary) addTag(name string) int {
	return l.exec("INSERT INTO tags (name, created_at, updated_at) VALUES (?, '2024-01-01T00:00:00Z', '2024-01-01T00:00:00Z')", name)
}

func TestMaintenanceBackupRestoresEverything(t *testing.T) {
	l := newBackupLibrary(t)
	inFolder, other := filepath.Join(l.a, "set", "1.png"), filepath.Join(l.a, "set", "2.png")
	kept, copyOfKept := filepath.Join(l.b, "kept.png"), filepath.Join(l.a, "copy.png")
	zipPath, video := filepath.Join(l.a, "book.zip"), filepath.Join(l.a, "clip.mp4")
	l.write(inFolder, 10)
	l.write(other, 11)
	l.write(kept, 12)
	l.write(copyOfKept, 12)
	l.write(filepath.Join(l.a, "tmp.png"), 13)
	data, err := os.ReadFile(filepath.Join(l.a, "tmp.png"))
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(l.a, "tmp.png")))
	f, err := os.Create(zipPath)
	require.NoError(t, err)
	w := zip.NewWriter(f)
	e, err := w.Create("in/x.png")
	require.NoError(t, err)
	_, err = e.Write(data)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	require.NoError(t, f.Close())
	require.NoError(t, exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=red:s=64x64:d=1", video).Run())
	l.scan()

	img, img2, zipImg := l.imageAt(inFolder), l.imageAt(other), l.imageAt(filepath.Join(zipPath, "in", "x.png"))
	require.NotZero(t, zipImg)
	require.Equal(t, l.imageAt(kept), l.imageAt(copyOfKept))
	sceneID := l.value("SELECT id FROM scenes")
	gallery := l.value("SELECT id FROM galleries WHERE folder_id = (SELECT id FROM folders WHERE path = ?)", filepath.Dir(inFolder))
	zipGallery := l.value("SELECT gallery_id FROM galleries_files")

	const now = "2024-01-01T00:00:00Z"
	tag, tag2 := l.addTag("one"), l.addTag("two")
	artist := l.exec("INSERT INTO studios (name, created_at, updated_at) VALUES ('artist', ?, ?)", now, now)
	performer := l.exec("INSERT INTO performers (name, created_at, updated_at) VALUES ('character', ?, ?)", now, now)
	group := l.exec("INSERT INTO groups (name, created_at, updated_at) VALUES ('collection', ?, ?)", now, now)
	copyright := l.exec("INSERT INTO copyrights (name, created_at, updated_at) VALUES ('copyright', ?, ?)", now, now)
	l.exec("UPDATE images SET title = 'Title', rating = 80, organized = 1, o_counter = 3, date = '2020-05-06', date_precision = 1, details = 'd', code = 'c', photographer = 'p', studio_id = ?, created_at = ?, updated_at = ? WHERE id = ?", artist, now, now, img)
	for _, id := range []int{img, img2, zipImg} {
		l.exec("INSERT INTO images_tags (image_id, tag_id) VALUES (?, ?)", id, tag)
	}
	l.exec("INSERT INTO image_urls (image_id, position, url) VALUES (?, 0, 'https://a.example'), (?, 1, 'https://b.example')", img, img)
	l.exec("INSERT INTO performers_images (image_id, performer_id) VALUES (?, ?)", img, performer)
	l.exec("INSERT INTO images_artists (image_id, studio_id, position) VALUES (?, ?, 0)", img, artist)
	l.exec("INSERT INTO images_copyrights (image_id, copyright_id) VALUES (?, ?)", img, copyright)
	l.exec("INSERT INTO image_primary_copyrights (image_id, copyright_id) VALUES (?, ?)", img, copyright)
	l.exec("INSERT INTO image_custom_fields (image_id, field, value) VALUES (?, 'n', 7)", img)
	stack := l.exec("INSERT INTO visual_stacks (title) VALUES ('stack')")
	l.exec("INSERT INTO visual_stack_members (stack_id, image_id, position, label, representative) VALUES (?, ?, 0, 'first', 0), (?, ?, 1, 'second', 1)", stack, img, stack, img2)
	l.exec("UPDATE galleries SET title = 'Set', rating = 60, code = 'g' WHERE id = ?", gallery)
	l.exec("UPDATE galleries_images SET cover = 1 WHERE image_id = ?", img2)
	l.exec("INSERT INTO galleries_tags (gallery_id, tag_id) VALUES (?, ?), (?, ?)", gallery, tag2, zipGallery, tag)
	l.exec("INSERT INTO gallery_urls (gallery_id, position, url) VALUES (?, 0, 'https://g.example')", gallery)
	l.exec("INSERT INTO performers_galleries (gallery_id, performer_id) VALUES (?, ?)", gallery, performer)
	l.exec("INSERT INTO gallery_custom_fields (gallery_id, field, value) VALUES (?, 'f', 'v')", gallery)
	l.exec("INSERT INTO galleries_chapters (title, image_index, gallery_id, created_at, updated_at) VALUES ('ch', 1, ?, ?, ?)", gallery, now, now)
	l.exec("INSERT INTO blobs (checksum, blob) VALUES ('d41d8cd98f00b204e9800998ecf8427e', x'0102')")
	l.exec("UPDATE scenes SET title = 'Video', rating = 40, play_duration = 1.5, resume_time = 0.5 WHERE id = ?", sceneID)
	l.exec("INSERT INTO scenes_tags (scene_id, tag_id) VALUES (?, ?)", sceneID, tag2)
	l.exec("INSERT INTO scenes_o_dates (scene_id, o_date) VALUES (?, ?), (?, ?), (?, ?)", sceneID, now, sceneID, now, sceneID, "2024-02-01T00:00:00Z")
	l.exec("INSERT INTO scenes_view_dates (scene_id, view_date) VALUES (?, ?)", sceneID, now)
	l.exec("INSERT INTO scenes_galleries (scene_id, gallery_id) VALUES (?, ?)", sceneID, gallery)
	l.exec("INSERT INTO groups_scenes (scene_id, group_id, scene_index) VALUES (?, ?, 4)", sceneID, group)
	marker := l.exec("INSERT INTO scene_markers (title, seconds, primary_tag_id, scene_id, created_at, updated_at) VALUES ('m', 0.5, ?, ?, ?, ?)", tag, sceneID, now, now)
	l.exec("INSERT INTO scene_markers_tags (scene_marker_id, tag_id) VALUES (?, ?)", marker, tag2)
	require.NoError(t, l.mgr.Repository.WithTxn(context.Background(), func(ctx context.Context) error {
		return l.mgr.Repository.Scene.UpdateCover(ctx, 1, []byte("a cover"))
	}))
	l.exec("DELETE FROM blobs WHERE checksum = 'd41d8cd98f00b204e9800998ecf8427e'")
	// the file that stays becomes the primary one
	l.exec("UPDATE images_files SET `primary` = (file_id = (SELECT id FROM files WHERE basename = 'kept.png')) WHERE image_id = ?", l.imageAt(kept))
	before := l.dump()

	away := filepath.Join(filepath.Dir(l.a), "away")
	require.NoError(t, os.Mkdir(away, 0755))
	l.keepTime(func() {
		l.move(filepath.Dir(inFolder), filepath.Join(away, "set"))
		for _, p := range []string{copyOfKept, zipPath, video} {
			l.move(p, filepath.Join(away, filepath.Base(p)))
		}
	})
	keptID := l.imageAt(kept)
	keptUpdated := l.value("SELECT CAST(updated_at AS TEXT) FROM images WHERE id = ?", keptID)
	require.NoError(t, l.clean())
	// this one stays, but was updated since it lost a copy
	l.exec("UPDATE images SET updated_at = ? WHERE id = ?", keptUpdated, keptID)
	require.Zero(t, l.imageAt(inFolder))
	require.Equal(t, "0", l.value("SELECT COUNT(*) FROM visual_stacks"))
	require.Equal(t, "0", l.value("SELECT COUNT(*) FROM scenes"))
	require.Equal(t, "0", l.value("SELECT COUNT(*) FROM galleries_files"))

	b := l.backups()
	require.Len(t, b, 1)
	require.Equal(t, maintenanceTaskVerify, b[0].Task)
	require.Equal(t, 3, b[0].Images)
	require.Equal(t, 1, b[0].Scenes)
	require.Equal(t, 2, b[0].Galleries)
	require.True(t, strings.HasSuffix(b[0].ID, ".gz"))

	// twice, since restoring again must not change anything
	for range 2 {
		l.restore(b[0].ID)
		require.Equal(t, before, l.dump())
	}
	require.Equal(t, 0, l.backups()[0].Restored.Restored)
	require.Equal(t, 6, l.backups()[0].Restored.Present)
	require.Equal(t, "0", l.value("SELECT COUNT(*) FROM pragma_foreign_key_check"))

	// with the files back, a scan and a clean leave everything alone
	l.move(filepath.Join(away, "set"), filepath.Dir(inFolder))
	for _, p := range []string{copyOfKept, zipPath, video} {
		l.move(filepath.Join(away, filepath.Base(p)), p)
	}
	require.NoError(t, l.clean())
	require.Equal(t, img, l.imageAt(inFolder))
	require.Equal(t, "Title:one", l.tagged(inFolder))
	require.Equal(t, "0", l.value("SELECT COUNT(*) FROM files WHERE missing_since IS NOT NULL"))
	require.Len(t, l.backups(), 1, "a run that removes nothing leaves no backup")
}

func TestMaintenanceBackupRestoresOntoRescannedFiles(t *testing.T) {
	l := newBackupLibrary(t)
	back, moved := filepath.Join(l.a, "back.png"), filepath.Join(l.a, "sub", "moved.png")
	replaced, edited := filepath.Join(l.a, "replaced.png"), filepath.Join(l.a, "edited.png")
	for i, p := range []string{back, moved, replaced, edited} {
		l.write(p, 10+i)
	}
	l.scan()
	tag, tag2 := l.addTag("old"), l.addTag("new")
	for _, p := range []string{back, moved, replaced, edited} {
		l.exec("UPDATE images SET title = ?, rating = 20 WHERE id = ?", filepath.Base(p), l.imageAt(p))
		l.exec("INSERT INTO images_tags (image_id, tag_id) VALUES (?, ?)", l.imageAt(p), tag)
	}

	away := filepath.Join(filepath.Dir(l.a), "away")
	for _, p := range []string{back, moved, replaced, edited} {
		l.move(p, filepath.Join(away, filepath.Base(p)))
	}
	require.NoError(t, l.clean())
	require.Len(t, l.backups(), 1)

	// the files come back, and are scanned before the restore
	time.Sleep(1100 * time.Millisecond) // times are stored in seconds
	newPlace := filepath.Join(l.b, "elsewhere", "moved.png")
	l.move(filepath.Join(away, "back.png"), back)
	l.move(filepath.Join(away, "edited.png"), edited)
	l.move(filepath.Join(away, "moved.png"), newPlace)
	l.write(replaced, 99)
	l.scan()
	l.exec("UPDATE images SET title = 'mine' WHERE id = ?", l.imageAt(edited))
	l.exec("INSERT INTO images_tags (image_id, tag_id) VALUES (?, ?)", l.imageAt(edited), tag2)

	l.restore(l.backups()[0].ID)
	require.Equal(t, "back.png:old", l.tagged(back))
	require.Equal(t, "moved.png:old", l.tagged(newPlace))
	require.Zero(t, l.imageAt(moved))
	require.Equal(t, ":", l.tagged(replaced), "a different picture must not get the old one's details")
	require.Contains(t, []string{"mine:new,old", "mine:old,new"}, l.tagged(edited), "newer edits stay")
	require.Equal(t, "20", l.value("SELECT rating FROM images WHERE id = ?", l.imageAt(edited)))
	// the fourth is the Gallery of the folder "sub"
	r := l.backups()[0].Restored
	require.Equal(t, []int{4, 0, 1}, []int{r.Restored, r.Present, r.Replaced})
}

func TestMaintenanceBackupKeepsFiveRuns(t *testing.T) {
	l := newBackupLibrary(t)
	for i := range keptMaintenanceBackups + 2 {
		p := filepath.Join(l.a, fmt.Sprintf("%d.png", i))
		l.write(p, 10+i)
		l.scan()
		require.NoError(t, os.Remove(p))
		if i%2 == 0 {
			require.NoError(t, l.clean())
		} else {
			require.NoError(t, l.run(l.verifyJob(file.VerifyOptions{})))
			require.NoError(t, l.run(l.purgeJob()))
		}
		require.Zero(t, l.imageAt(p))
	}
	b := l.backups()
	require.Len(t, b, keptMaintenanceBackups)
	require.True(t, b[0].CreatedAt.After(b[4].CreatedAt))

	l.mgr.Config.SetInterface(config.BackupBeforeMaintenance, false)
	p := filepath.Join(l.a, "off.png")
	l.write(p, 50)
	l.scan()
	require.NoError(t, os.Remove(p))
	require.NoError(t, l.clean())
	require.Zero(t, l.imageAt(p))
	require.Equal(t, b[0].ID, l.backups()[0].ID)
}

func TestNothingIsRemovedWithoutItsMaintenanceBackup(t *testing.T) {
	l := newBackupLibrary(t)
	p := filepath.Join(l.a, "x.png")
	l.write(p, 10)
	l.scan()
	require.NoError(t, os.Remove(p))

	// the backup folder cannot be created
	blocked := filepath.Join(filepath.Dir(l.a), "file")
	require.NoError(t, os.WriteFile(blocked, nil, 0644))
	good := l.mgr.Config.GetBackupDirectoryPath()
	l.mgr.Config.SetInterface(config.BackupDirectoryPath, filepath.Join(blocked, "backups"))
	require.ErrorContains(t, l.clean(), "nothing was removed")
	require.NotZero(t, l.imageAt(p))
	l.mgr.Config.SetInterface(config.BackupDirectoryPath, good)

	// the backup cannot be written once the run has started
	full := l.verifyJob(file.VerifyOptions{PurgeMissing: true})
	full.scanFirst = func(ctx context.Context, progress *job.Progress) (file.PurgeGuard, error) {
		r := ctx.Value(removedEntriesKey{}).(*removedEntries)
		name := r.file.Name()
		require.NoError(t, r.file.Close())
		var err error
		r.file, err = os.Open(name) // read-only
		return newMissingGuard(l.mgr.Config, nil), err
	}
	require.ErrorContains(t, l.run(full), "stopped removing entries")
	require.NotZero(t, l.imageAt(p))
	require.Empty(t, l.backups())

	// the scan fails
	failed := l.verifyJob(file.VerifyOptions{PurgeMissing: true})
	failed.scanFirst = func(context.Context, *job.Progress) (file.PurgeGuard, error) { return nil, errors.New("scan failed") }
	require.ErrorContains(t, l.run(failed), "scan failed")
	require.Empty(t, l.backups())
}

func TestFullBackupChecksMaintenanceBackups(t *testing.T) {
	l := newBackupLibrary(t)
	p, q := filepath.Join(l.a, "sub", "x.png"), filepath.Join(l.a, "y.png")
	l.write(p, 10)
	l.write(q, 11)
	l.scan()
	l.exec("INSERT INTO images_tags (image_id, tag_id) VALUES (?, ?)", l.imageAt(p), l.addTag("t"))
	_, first, err := l.mgr.BackupDatabase(false, false)
	require.NoError(t, err)

	require.NoError(t, os.RemoveAll(filepath.Dir(p)))
	require.NoError(t, l.clean())
	b := l.backups()
	require.Len(t, b, 1)
	require.NotNil(t, b[0].FullBackup)
	require.Equal(t, first, *b[0].FullBackup)
	require.Nil(t, b[0].Check)

	// the check must leave the full backup as it was
	path := filepath.Join(t.TempDir(), "copy.sqlite")
	require.NoError(t, l.mgr.Database.Backup(path))
	hash := func() [32]byte {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		return sha256.Sum256(data)
	}
	before := hash()
	require.NoError(t, l.mgr.checkFullBackup(path, "copy"))
	require.Equal(t, before, hash())
	files, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	require.Len(t, files, 1)
	check := l.backups()[0].Check
	require.NotNil(t, check)
	require.Nil(t, check.Error)
	require.Equal(t, "copy", check.FullBackup)

	// a database that lost a column, as after an upgrade
	changed, err := sql.Open("sqlite3", path)
	require.NoError(t, err)
	_, err = changed.Exec("ALTER TABLE files DROP COLUMN frame_count")
	require.NoError(t, err)
	require.NoError(t, changed.Close())
	require.NoError(t, l.mgr.checkFullBackup(path, "changed"))
	check = l.backups()[0].Check
	require.NotNil(t, check.Error)
	require.Contains(t, *check.Error, "frame_count")

	// a damaged one
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	for i := 8192; i < len(data)-4096; i++ {
		data[i] = 0xff
	}
	require.NoError(t, os.WriteFile(path, data, 0644))
	require.Error(t, l.mgr.checkFullBackup(path, "damaged"))

	// an interrupted run leaves a readable backup
	id := l.backups()[0].ID
	require.NoError(t, exec.Command("gzip", "-d", filepath.Join(l.mgr.Config.GetBackupDirectoryPath(), id)).Run())
	plain := filepath.Join(l.mgr.Config.GetBackupDirectoryPath(), strings.TrimSuffix(id, ".gz"))
	out, err := os.OpenFile(plain, os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = out.WriteString(`{"file":{"row":`)
	require.NoError(t, err)
	require.NoError(t, out.Close())
	b = l.backups()
	require.Len(t, b, 1)
	require.Equal(t, 1, b[0].Images)
	l.restore(b[0].ID)
	require.Equal(t, ":t", l.tagged(p))

	_, err = l.mgr.RestoreMaintenanceBackup(context.Background(), "../purge.sqlite")
	require.ErrorContains(t, err, "not found")
}

func TestRemovedEntriesCoverEveryTable(t *testing.T) {
	l := newBackupLibrary(t)
	require.NoError(t, l.mgr.Repository.WithReadTxn(context.Background(), func(ctx context.Context) error {
		tables, err := sqlite.UnclassifiedRemovedTables(ctx)
		require.Empty(t, tables)
		return err
	}))
}

func TestMaintenanceBackupKeepsCopiesTogether(t *testing.T) {
	l := newBackupLibrary(t)
	first, last := filepath.Join(l.a, "1.png"), filepath.Join(l.a, "2.png")
	l.write(first, 10)
	l.write(last, 10)
	l.scan()
	id := l.imageAt(first)
	require.Equal(t, id, l.imageAt(last))
	l.exec("UPDATE images SET title = 'both', date = '2020-01-01', date_precision = 2 WHERE id = ?", id)
	away := filepath.Join(filepath.Dir(l.a), "away.png")
	l.move(first, away)
	require.NoError(t, os.Remove(last))
	require.NoError(t, l.clean())
	backup := l.backups()[0].ID

	// a different picture has the place of one, and the other was scanned again
	time.Sleep(1100 * time.Millisecond)
	for _, swap := range []bool{false, true} {
		t.Run(fmt.Sprint(swap), func(t *testing.T) {
			back, other := first, last
			if swap {
				back, other = last, first
			}
			data, err := os.ReadFile(away)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(back, data, 0644))
			l.write(other, 50)
			l.scan()
			l.exec("UPDATE images SET date = '2024-06-15', date_precision = 0 WHERE id = ?", l.imageAt(back))
			l.restore(backup)
			require.Equal(t, "both:", l.tagged(back))
			require.Equal(t, ":", l.tagged(other))
			require.Equal(t, "2024-06-15 0", l.value("SELECT CAST(date AS TEXT) || ' ' || date_precision FROM images WHERE id = ?", l.imageAt(back)))

			// clear the library for the next order
			require.NoError(t, os.Remove(back))
			require.NoError(t, os.Remove(other))
			l.mgr.Config.SetInterface(config.BackupBeforeMaintenance, false)
			require.NoError(t, l.clean())
			time.Sleep(1100 * time.Millisecond)
		})
	}
}

func TestMaintenanceBackupOntoOlderDatabase(t *testing.T) {
	l := newBackupLibrary(t)
	p := filepath.Join(l.a, "sub", "x.png")
	l.write(p, 10)
	l.scan()
	cat, bird := l.addTag("cat"), l.addTag("bird")
	l.exec("INSERT INTO images_tags (image_id, tag_id) VALUES (?, ?), (?, ?)", l.imageAt(p), cat, l.imageAt(p), bird)
	require.NoError(t, os.RemoveAll(filepath.Dir(p)))
	require.NoError(t, l.clean())

	// in the other database, a different Tag has the ID, and one has a new ID
	l.exec("DELETE FROM tags")
	l.exec("INSERT INTO tags (id, name, created_at, updated_at) VALUES (?, 'dog', '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z')", cat)
	l.exec("INSERT INTO tags (id, name, created_at, updated_at) VALUES (99, 'bird', '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z')")
	l.restore(l.backups()[0].ID)
	require.Equal(t, ":bird", l.tagged(p))
}

func TestMaintenanceBackupRestoreCanBeInterrupted(t *testing.T) {
	l := newBackupLibrary(t)
	p := filepath.Join(l.a, "set", "x.png")
	l.write(p, 10)
	l.scan()
	before := l.dump()
	l.keepTime(func() { require.NoError(t, os.RemoveAll(filepath.Dir(p))) })
	require.NoError(t, l.clean())
	b := l.backups()[0]

	for passes := range sqlite.RemovedPasses {
		r := &sqlite.RemovedRestorer{RemovedAt: b.CreatedAt}
		for pass := range passes + 1 {
			_, err := newMaintenanceBackups(l.mgr.Config).read(b.ID, func(rec *sqlite.RemovedRecord) error {
				return l.mgr.Repository.WithTxn(context.Background(), func(ctx context.Context) error { return r.Restore(ctx, pass, rec) })
			})
			require.NoError(t, err)
		}
	}
	l.restore(b.ID)
	require.Equal(t, before, l.dump())
}

func TestFailedRemovalLeavesNoMaintenanceBackup(t *testing.T) {
	l := newBackupLibrary(t)
	p := filepath.Join(l.a, "x.png")
	l.write(p, 10)
	l.scan()
	require.NoError(t, os.Remove(p))
	l.exec("CREATE TRIGGER no_delete BEFORE DELETE ON files BEGIN SELECT RAISE(ABORT, 'refused'); END")
	require.NoError(t, l.clean())
	require.NotZero(t, l.imageAt(p))
	require.Empty(t, l.backups())

	l.exec("DROP TRIGGER no_delete")
	require.NoError(t, l.clean())
	require.Zero(t, l.imageAt(p))
	require.Len(t, l.backups(), 1)
}
