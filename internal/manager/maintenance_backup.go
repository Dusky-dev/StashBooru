package manager

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sqlite"
	"github.com/stashapp/stash/pkg/txn"
)

// A maintenance backup holds the entries that one Verify files or Purge missing
// run removed from the database. It is a file with one JSON document per line:
// a header, and then a sqlite.RemovedRecord for every removal. It is written
// uncompressed while the run is going, so that nothing is lost if it is
// interrupted, and is compressed at the end.

const (
	keptMaintenanceBackups = 5

	maintenanceBackupInfix  = ".maintenance."
	maintenanceBackupExt    = ".jsonl"
	maintenanceBackupFormat = 1

	// maintenanceBackupState holds what is known about the backups in a
	// folder. The backups can be listed and restored without it.
	maintenanceBackupState = ".stashbooru-maintenance-backups.json"

	backupTimeFormat = "20060102_150405"
)

type maintenanceBackupHeader struct {
	Format        int       `json:"format"`
	Task          string    `json:"task"`
	CreatedAt     time.Time `json:"created_at"`
	SchemaVersion uint      `json:"schema_version"`
	// FullBackup is the newest full database backup at the time.
	FullBackup string `json:"full_backup,omitempty"`
}

// MaintenanceBackup describes a saved run.
type MaintenanceBackup struct {
	ID            string    `json:"id"`
	Task          string    `json:"task"`
	CreatedAt     time.Time `json:"createdAt"`
	SchemaVersion int       `json:"schemaVersion"`
	FullBackup    *string   `json:"fullBackup"`

	Files     int `json:"files"`
	Images    int `json:"images"`
	Scenes    int `json:"scenes"`
	Galleries int `json:"galleries"`

	Check    *MaintenanceBackupCheck   `json:"check"`
	Restored *MaintenanceBackupRestore `json:"restored"`
}

// MaintenanceBackupCheck is the result of trying a restore onto a full backup.
type MaintenanceBackupCheck struct {
	CheckedAt  time.Time `json:"checkedAt"`
	FullBackup string    `json:"fullBackup"`
	Error      *string   `json:"error"`
}

// MaintenanceBackupRestore says what the last restore did.
type MaintenanceBackupRestore struct {
	RestoredAt time.Time `json:"restoredAt"`
	Restored   int       `json:"restored"`
	Present    int       `json:"present"`
	Replaced   int       `json:"replaced"`
}

func (b *MaintenanceBackup) count(rec *sqlite.RemovedRecord) {
	if rec.File != nil {
		b.Files++
	}
	b.Images += len(rec.Images)
	b.Scenes += len(rec.Scenes)
	b.Galleries += len(rec.Galleries)
}

// maintenanceBackups gives access to the backups in the backup folder.
type maintenanceBackups struct {
	dir string
	// base is the file name of the database, which starts every backup's name
	base string
}

// maintenanceBackupStateMu guards the state files.
var maintenanceBackupStateMu sync.Mutex

func newMaintenanceBackups(c *config.Config) maintenanceBackups {
	return maintenanceBackups{
		dir:  c.GetBackupDirectoryPathOrDefault(),
		base: filepath.Base(c.GetDatabasePath()),
	}
}

func (m maintenanceBackups) path(id string) string {
	return filepath.Join(m.dir, id)
}

// ids lists the backups, oldest first.
func (m maintenanceBackups) ids() ([]string, error) {
	return m.match(regexp.QuoteMeta(m.base+maintenanceBackupInfix) + `\d{8}_\d{6}` + regexp.QuoteMeta(maintenanceBackupExt) + `(\.gz)?`)
}

func (m maintenanceBackups) match(pattern string) ([]string, error) {
	entries, err := os.ReadDir(m.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	re := regexp.MustCompile("^" + pattern + "$")
	var ret []string
	for _, e := range entries {
		if !e.IsDir() && re.MatchString(e.Name()) {
			ret = append(ret, e.Name())
		}
	}
	slices.Sort(ret)
	return ret, nil
}

// lastFullBackup returns the name of the newest full backup, or "".
func (m maintenanceBackups) lastFullBackup() string {
	names, err := m.match(regexp.QuoteMeta(m.base) + `\.\d+\.\d{8}_\d{6}(\.zip)?`)
	if err != nil || len(names) == 0 {
		return ""
	}
	// the schema version comes before the time
	taken := func(name string) string {
		name = strings.TrimSuffix(name, ".zip")
		return name[len(name)-len(backupTimeFormat):]
	}
	return slices.MaxFunc(names, func(a, b string) int { return strings.Compare(taken(a), taken(b)) })
}

func (m maintenanceBackups) readState() map[string]*MaintenanceBackup {
	ret := map[string]*MaintenanceBackup{}
	data, err := os.ReadFile(m.path(maintenanceBackupState))
	if err == nil {
		err = json.Unmarshal(data, &ret)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		logger.Warnf("Ignoring unreadable maintenance backup details: %v", err)
	}
	return ret
}

// updateState changes what is recorded about the backups.
func (m maintenanceBackups) updateState(fn func(state map[string]*MaintenanceBackup)) error {
	maintenanceBackupStateMu.Lock()
	defer maintenanceBackupStateMu.Unlock()

	state := m.readState()
	fn(state)
	for id := range state {
		if _, err := os.Stat(m.path(id)); errors.Is(err, fs.ErrNotExist) {
			delete(state, id)
		}
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	tmp := m.path(maintenanceBackupState + ".tmp")
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, m.path(maintenanceBackupState))
}

// list describes the backups, newest first.
func (m maintenanceBackups) list() ([]*MaintenanceBackup, error) {
	ids, err := m.ids()
	if err != nil {
		return nil, err
	}
	state := m.readState()
	var found []*MaintenanceBackup
	ret := make([]*MaintenanceBackup, 0, len(ids))
	for _, id := range ids {
		b := state[id]
		if b == nil {
			// left by an interrupted run, or copied here
			if b, err = m.describe(id); err != nil {
				logger.Warnf("Ignoring unreadable maintenance backup %s: %v", id, err)
				continue
			}
			if strings.HasSuffix(id, ".gz") {
				found = append(found, b)
			}
		}
		ret = append(ret, b)
	}
	if len(found) > 0 {
		if err := m.updateState(func(state map[string]*MaintenanceBackup) {
			for _, b := range found {
				if state[b.ID] == nil {
					state[b.ID] = b
				}
			}
		}); err != nil {
			logger.Warnf("Could not save maintenance backup details: %v", err)
		}
	}
	slices.Reverse(ret)
	return ret, nil
}

func (m maintenanceBackups) describe(id string) (*MaintenanceBackup, error) {
	ret := &MaintenanceBackup{ID: id}
	h, err := m.read(id, func(rec *sqlite.RemovedRecord) error {
		ret.count(rec)
		return nil
	})
	if err != nil {
		return nil, err
	}
	ret.setHeader(h)
	return ret, nil
}

func (b *MaintenanceBackup) setHeader(h *maintenanceBackupHeader) {
	b.Task = h.Task
	b.CreatedAt = h.CreatedAt
	b.SchemaVersion = int(h.SchemaVersion)
	if h.FullBackup != "" {
		b.FullBackup = &h.FullBackup
	}
}

// read calls fn for every record of a backup.
func (m maintenanceBackups) read(id string, fn func(rec *sqlite.RemovedRecord) error) (*maintenanceBackupHeader, error) {
	f, err := os.Open(m.path(id))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	interrupted := true
	var r io.Reader = f
	if strings.HasSuffix(id, ".gz") {
		interrupted = false
		gz, err := gzip.NewReader(bufio.NewReader(f))
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		r = gz
	}

	d := json.NewDecoder(r)
	var h maintenanceBackupHeader
	if err := d.Decode(&h); err != nil {
		return nil, err
	}
	if h.Format != maintenanceBackupFormat {
		return nil, fmt.Errorf("it was made by a different version of StashBooru (format %d)", h.Format)
	}
	for {
		var rec sqlite.RemovedRecord
		err := d.Decode(&rec)
		if errors.Is(err, io.EOF) {
			return &h, nil
		}
		if errors.Is(err, io.ErrUnexpectedEOF) && interrupted {
			// the last line was not finished, so its removal never happened
			return &h, nil
		}
		if err != nil {
			return nil, err
		}
		if err := fn(&rec); err != nil {
			return nil, err
		}
	}
}

// removedEntries saves the entries that a run is about to remove. All of its
// methods do nothing on nil, which is used when the setting is off.
type removedEntries struct {
	backups  maintenanceBackups
	info     MaintenanceBackup
	file     *os.File
	size     int64
	records  int
	snapshot sqlite.RemovedSnapshotter

	// err is the first failure. Nothing may be removed after it.
	err  error
	stop context.CancelFunc
}

type removedEntriesKey struct{}

// saveRemovedEntries starts a maintenance backup, unless it is turned off. The
// returned context makes purgeHandler write to it, and is cancelled if that
// fails. The caller must call finish.
func (s *Manager) saveRemovedEntries(ctx context.Context, task string) (context.Context, *removedEntries, error) {
	if !s.Config.GetBackupBeforeMaintenance() {
		return ctx, nil, nil
	}

	backups := newMaintenanceBackups(s.Config)
	r := &removedEntries{
		backups:  backups,
		snapshot: sqlite.RemovedSnapshotter{SceneCover: s.Repository.Scene.GetCover},
	}
	if err := r.create(task, s.Database.Version()); err != nil {
		return ctx, nil, fmt.Errorf("nothing was removed, because the maintenance backup could not be created: %w", err)
	}

	ctx, r.stop = context.WithCancel(ctx)
	return context.WithValue(ctx, removedEntriesKey{}, r), r, nil
}

func (r *removedEntries) create(task string, schemaVersion uint) error {
	if err := fsutil.EnsureDir(r.backups.dir); err != nil {
		return err
	}
	h := maintenanceBackupHeader{
		Format: maintenanceBackupFormat, Task: task, SchemaVersion: schemaVersion,
		FullBackup: r.backups.lastFullBackup(), CreatedAt: time.Now().Truncate(time.Second),
	}
	for {
		id := r.backups.base + maintenanceBackupInfix + h.CreatedAt.Format(backupTimeFormat) + maintenanceBackupExt
		if _, err := os.Stat(r.backups.path(id + ".gz")); err == nil {
			h.CreatedAt = h.CreatedAt.Add(time.Second)
			continue
		}
		f, err := os.OpenFile(r.backups.path(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if errors.Is(err, fs.ErrExist) {
			h.CreatedAt = h.CreatedAt.Add(time.Second)
			continue
		}
		if err != nil {
			return err
		}
		r.file = f
		r.info.ID = id
		break
	}
	r.info.setHeader(&h)
	if err := r.write(h); err != nil {
		r.discard()
		return err
	}
	return nil
}

func (r *removedEntries) write(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	n, err := r.file.Write(append(data, '\n'))
	if err != nil {
		// leave out the incomplete line
		r.truncate(r.size)
		return err
	}
	r.size += int64(n)
	return nil
}

// truncate leaves out everything written after size.
func (r *removedEntries) truncate(size int64) {
	err := r.file.Truncate(size)
	if err == nil {
		_, err = r.file.Seek(size, io.SeekStart)
	}
	if err != nil {
		logger.Warnf("Could not shorten maintenance backup: %v", err)
	}
	r.size = size
}

// save writes what read returns. It must succeed before anything is deleted.
func (r *removedEntries) save(ctx context.Context, read func(ctx context.Context) (*sqlite.RemovedRecord, error)) error {
	if r == nil {
		return nil
	}
	if r.err != nil {
		return r.err
	}
	before := r.size
	rec, err := read(ctx)
	if err == nil {
		err = r.write(rec)
	}
	if err != nil {
		if ctx.Err() == nil {
			r.err = err
			r.stop()
		}
		return fmt.Errorf("saving it to the maintenance backup: %w", err)
	}
	txn.AddPostCommitHook(ctx, func(context.Context) {
		r.records++
		r.info.count(rec)
	})
	txn.AddPostRollbackHook(ctx, func(context.Context) {
		// it was not removed after all
		r.truncate(before)
		r.snapshot.Forget(rec)
	})
	return nil
}

func saveRemovedFile(ctx context.Context, id models.FileID) error {
	r, _ := ctx.Value(removedEntriesKey{}).(*removedEntries)
	return r.save(ctx, func(ctx context.Context) (*sqlite.RemovedRecord, error) { return r.snapshot.File(ctx, int(id)) })
}

func saveRemovedFolder(ctx context.Context, id models.FolderID) error {
	r, _ := ctx.Value(removedEntriesKey{}).(*removedEntries)
	return r.save(ctx, func(ctx context.Context) (*sqlite.RemovedRecord, error) { return r.snapshot.Folder(ctx, int(id)) })
}

func saveRemovedGallery(ctx context.Context, id int) error {
	r, _ := ctx.Value(removedEntriesKey{}).(*removedEntries)
	return r.save(ctx, func(ctx context.Context) (*sqlite.RemovedRecord, error) { return r.snapshot.Gallery(ctx, id) })
}

func (r *removedEntries) discard() {
	r.file.Close()
	if err := os.Remove(r.file.Name()); err != nil {
		logger.Warnf("Could not remove empty maintenance backup: %v", err)
	}
}

// finish completes the backup, and removes the oldest ones. A run that removed
// nothing leaves no backup. It returns an error if entries could not be saved.
func (r *removedEntries) finish() error {
	if r == nil {
		return nil
	}
	r.stop()

	if r.records == 0 {
		r.discard()
	} else {
		if err := r.compress(); err != nil {
			// the uncompressed file is just as good
			logger.Warnf("Could not compress maintenance backup %s: %v", r.info.ID, err)
		}
		if err := r.backups.updateState(func(state map[string]*MaintenanceBackup) { state[r.info.ID] = &r.info }); err != nil {
			logger.Warnf("Could not save maintenance backup details: %v", err)
		}
		logger.Infof("Saved the removed entries (%d images, %d videos, %d galleries) to maintenance backup %s", r.info.Images, r.info.Scenes, r.info.Galleries, r.backups.path(r.info.ID))
		r.backups.prune()
	}

	if r.err != nil {
		return fmt.Errorf("stopped removing entries, because they could not be saved to the maintenance backup: %w", r.err)
	}
	return nil
}

func (r *removedEntries) compress() error {
	plain := r.file.Name()
	if err := errors.Join(r.file.Sync(), r.file.Close()); err != nil {
		return err
	}
	in, err := os.Open(plain)
	if err != nil {
		return err
	}
	defer in.Close()

	// the name does not match a backup's until it is complete
	tmp := plain + ".gz.tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(out)
	_, err = io.Copy(gz, in)
	err = errors.Join(err, gz.Close(), out.Sync(), out.Close())
	if err == nil {
		err = os.Rename(tmp, plain+".gz")
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}

	r.info.ID += ".gz"
	in.Close()
	return os.Remove(plain)
}

func (m maintenanceBackups) prune() {
	ids, err := m.ids()
	if err != nil {
		logger.Warnf("Could not list maintenance backups: %v", err)
		return
	}
	for len(ids) > keptMaintenanceBackups {
		if err := os.Remove(m.path(ids[0])); err != nil {
			logger.Warnf("Could not remove old maintenance backup: %v", err)
		} else {
			logger.Infof("Removed old maintenance backup %s", ids[0])
		}
		ids = ids[1:]
	}
}

// MaintenanceBackups lists the maintenance backups, newest first.
func (s *Manager) MaintenanceBackups() ([]*MaintenanceBackup, error) {
	return newMaintenanceBackups(s.Config).list()
}

// RestoreMaintenanceBackup starts a job that puts the entries of a maintenance
// backup back into the database.
func (s *Manager) RestoreMaintenanceBackup(ctx context.Context, id string) (int, error) {
	backups := newMaintenanceBackups(s.Config)
	ids, err := backups.ids()
	if err != nil {
		return 0, err
	}
	if !slices.Contains(ids, id) {
		return 0, fmt.Errorf("maintenance backup %q not found", id)
	}
	return s.JobManager.Add(ctx, "Restoring removed entries...", job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
		return s.restoreMaintenanceBackup(ctx, backups, id, progress)
	})), nil
}

func (s *Manager) restoreMaintenanceBackup(ctx context.Context, backups maintenanceBackups, id string, progress *job.Progress) error {
	r := &sqlite.RemovedRestorer{SetSceneCover: s.Repository.Scene.UpdateCover}

	records := 0
	h, err := backups.read(id, func(*sqlite.RemovedRecord) error {
		records++
		return nil
	})
	if err != nil {
		return fmt.Errorf("reading maintenance backup: %w", err)
	}
	r.RemovedAt = h.CreatedAt
	progress.SetTotal(records * sqlite.RemovedPasses)

	// Records are restored in batches, so that the database is not locked for
	// long. The restore can be run again if it is interrupted.
	const batchSize = 100
	restore := func(pass int, batch []*sqlite.RemovedRecord) error {
		if job.IsCancelled(ctx) {
			return context.Canceled
		}
		if err := s.Repository.WithTxn(ctx, func(ctx context.Context) error {
			for _, rec := range batch {
				if err := r.Restore(ctx, pass, rec); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		progress.AddProcessed(len(batch))
		return nil
	}

	err = func() error {
		for pass := range sqlite.RemovedPasses {
			var batch []*sqlite.RemovedRecord
			if _, err := backups.read(id, func(rec *sqlite.RemovedRecord) error {
				batch = append(batch, rec)
				if len(batch) < batchSize {
					return nil
				}
				full := batch
				batch = nil
				return restore(pass, full)
			}); err != nil {
				return err
			}
			if err := restore(pass, batch); err != nil {
				return err
			}
		}
		return s.Repository.WithTxn(ctx, r.Finish)
	}()

	s.scanSubs.notify()
	if job.IsCancelled(ctx) {
		logger.Info("Stopping due to user request")
		return nil
	}
	if err != nil {
		return fmt.Errorf("restoring removed entries: %w", err)
	}

	for _, skipped := range r.Skipped {
		logger.Infof("Not restored, because it no longer exists: %s", skipped)
	}
	logger.Infof("Restored %d removed entries. %d were in the library already, and %d were left out because a different file has their path now", r.Result.Restored, r.Result.Present, r.Result.Replaced)

	if err := backups.updateState(func(state map[string]*MaintenanceBackup) {
		if b := state[id]; b != nil {
			b.Restored = &MaintenanceBackupRestore{RestoredAt: time.Now(), Restored: r.Result.Restored, Present: r.Result.Present, Replaced: r.Result.Replaced}
		}
	}); err != nil {
		logger.Warnf("Could not save maintenance backup details: %v", err)
	}
	return nil
}

// checkFullBackup returns an error if the new full backup at path is damaged.
// It then tries to restore every maintenance backup onto it, and records the
// results. The full backup is not changed.
func (s *Manager) checkFullBackup(path, name string) error {
	ctx := context.Background()
	backups := newMaintenanceBackups(s.Config)
	list, err := backups.list()
	if err != nil {
		logger.Warnf("Could not list maintenance backups: %v", err)
	}

	logger.Infof("Checking the new database backup, and %d maintenance backups against it", len(list))
	results, err := sqlite.CheckBackup(ctx, path, len(list), func(ctx context.Context, i int) error {
		r := &sqlite.RemovedRestorer{RemovedAt: list[i].CreatedAt}
		for pass := range sqlite.RemovedPasses {
			if _, err := backups.read(list[i].ID, func(rec *sqlite.RemovedRecord) error { return r.Restore(ctx, pass, rec) }); err != nil {
				return err
			}
		}
		return r.Finish(ctx)
	})
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return nil
	}

	if err := backups.updateState(func(state map[string]*MaintenanceBackup) {
		for i, b := range list {
			check := &MaintenanceBackupCheck{CheckedAt: time.Now(), FullBackup: name}
			if results[i] != nil {
				msg := results[i].Error()
				check.Error = &msg
				logger.Warnf("Maintenance backup %s cannot be restored onto database backup %s: %v", b.ID, name, results[i])
			}
			if state[b.ID] == nil {
				state[b.ID] = b
			}
			state[b.ID].Check = check
		}
	}); err != nil {
		logger.Warnf("Could not save the results of the maintenance backup check: %v", err)
	}
	return nil
}
