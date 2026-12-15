package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/image"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/paths"
	"github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/sqlite"
	"github.com/stashapp/stash/pkg/trash"
)

const trashFolderName = "stashbooru-trash"

// TrashRoot is where the StashBooru trash keeps deleted media: the cache
// folder (or the generated folder when no cache folder is set). It does not
// follow the native delete trash setting, so changing that later does not
// hide existing items.
func TrashRoot(c *config.Config) string {
	for _, base := range []string{c.GetCachePath(), c.GetGeneratedPath()} {
		if base != "" {
			return filepath.Join(base, trashFolderName)
		}
	}
	return ""
}

// TrashStore returns the configured trash, or false when no folder is known.
func TrashStore(c *config.Config) (trash.Store, bool) {
	root := TrashRoot(c)
	return trash.Store{Root: root}, root != ""
}

// ImageTrash records Images as they are destroyed. Call Finish after the
// file deleter has committed or rolled back.
type ImageTrash struct {
	store   trash.Store
	config  *config.Config
	entries []*trash.Entry
	deleter *file.Deleter
	paths   *paths.Paths
}

// NewImageTrash returns a recorder, or nil when the trash is off.
func NewImageTrash(c *config.Config) *ImageTrash {
	if !c.GetTrashEnabled() {
		return nil
	}
	store, ok := TrashStore(c)
	if !ok {
		return nil
	}
	return &ImageTrash{store: store, config: c}
}

// Attach sets the recorder on an Image file deleter when the trash is on.
func (r *ImageTrash) Attach(d *image.FileDeleter) {
	if r != nil {
		d.Trash = r
		r.paths = d.Paths
	}
}

// AttachScene sets the recorder on a Video file deleter when the trash is on.
func (r *ImageTrash) AttachScene(d *scene.FileDeleter) {
	if r != nil {
		d.Trash = r
	}
}

// fits reports whether files moved into the trash fit its size limit. An
// item that cannot fit is deleted as before rather than emptying the trash.
func (r *ImageTrash) fits(kind string, id int, sizes []int64) bool {
	limit := TrashMaxBytes(r.config)
	if limit < 0 {
		return true
	}
	var total int64
	for _, size := range sizes {
		total += size
	}
	if total > limit {
		logger.Infof("%s %d is larger than the trash size limit; deleting it without keeping a copy", kind, id)
		return false
	}
	return true
}

// TrashScene snapshots the Video, saves its cover, and arranges for its
// deleted files to be moved into the trash entry when the deletion commits.
func (r *ImageTrash) TrashScene(ctx context.Context, sc *models.Scene, files []scene.TrashFile, cover []byte, d *scene.FileDeleter) error {
	var sizes []int64
	for _, f := range files {
		if f.Deleted {
			sizes = append(sizes, f.Size)
		}
	}
	if !r.fits("Video", sc.ID, sizes) {
		return nil
	}
	snapshot, err := sqlite.SnapshotSceneForTrash(ctx, sc.ID)
	if err != nil {
		return err
	}
	e, err := r.store.Create(trash.KindScene, sc.ID, sc.GetTitle(), snapshot, time.Now())
	if err != nil {
		return fmt.Errorf("could not save it in the trash folder %s (free space there, or turn the trash off in the Trash options in Settings › Tasks › Trash): %w", r.store.Root, err)
	}
	r.entries = append(r.entries, e)
	r.deleter = d.Deleter
	if len(cover) > 0 {
		if err := r.store.SaveThumbnailData(e, cover); err != nil {
			logger.Debugf("Trash entry %s: no cover: %v", e.ID, err)
		}
	}
	for _, f := range files {
		dest := r.store.AddFile(e, f.Path, f.Size, f.Deleted)
		if f.Deleted {
			d.KeepAt(f.Path, dest)
		}
	}
	return r.store.Save(e)
}

// TrashImage snapshots the Image and arranges for its deleted files to be
// moved into the trash entry when the deletion commits.
func (r *ImageTrash) TrashImage(ctx context.Context, i *models.Image, files []image.TrashFile, d *file.Deleter) error {
	var sizes []int64
	for _, f := range files {
		if f.Deleted {
			sizes = append(sizes, f.Size)
		}
	}
	if !r.fits("Image", i.ID, sizes) {
		return nil
	}
	snapshot, err := sqlite.SnapshotImageForTrash(ctx, i.ID)
	if err != nil {
		return err
	}
	e, err := r.store.Create(trash.KindImage, i.ID, i.GetTitle(), snapshot, time.Now())
	if err != nil {
		return fmt.Errorf("could not save it in the trash folder %s (free space there, or turn the trash off in the Trash options in Settings › Tasks › Trash): %w", r.store.Root, err)
	}
	r.entries = append(r.entries, e)
	r.deleter = d
	if r.paths != nil && i.Checksum != "" {
		// Browsers show the WebP bytes even though the entry names the file
		// thumbnail.jpg. Small originals have no thumbnail; the entry then
		// shows its stored original instead.
		for _, thumb := range r.paths.Generated.GetNativeImageThumbnailPaths(i.Checksum, models.DefaultGthumbWidth) {
			err := r.store.SaveThumbnail(e, thumb)
			if err == nil {
				break
			}
			if !errors.Is(err, fs.ErrNotExist) {
				logger.Debugf("Trash entry %s: no thumbnail: %v", e.ID, err)
				break
			}
		}
	}
	for _, f := range files {
		dest := r.store.AddFile(e, f.Path, f.Size, f.Deleted)
		if f.Deleted {
			d.KeepAt(f.Path, dest)
		}
	}
	return r.store.Save(e)
}

// Finish marks entries ready after a commit, or removes them after a
// rollback, then applies the age and size limits.
func (r *ImageTrash) Finish(committed bool) {
	if r == nil {
		return
	}
	for _, e := range r.entries {
		var err error
		if committed {
			if r.deleter != nil {
				for i := range e.Files {
					if left, ok := r.deleter.KeepFailed(e.Files[i].Original); ok {
						e.Files[i].LeftAt = left
					}
				}
			}
			err = r.store.Finish(e)
		} else {
			err = r.store.Discard(e)
		}
		if err != nil {
			logger.Warnf("Trash entry %s: %v", e.ID, err)
		}
	}
	r.entries = nil
	if committed {
		PurgeTrash(r.config)
	}
}

// PurgeTrash applies the trash's age and size limits.
func PurgeTrash(c *config.Config) {
	store, ok := TrashStore(c)
	if !ok {
		return
	}
	retention := time.Duration(c.GetTrashRetentionDays()) * 24 * time.Hour
	removed, err := store.Purge(time.Now(), retention, TrashMaxBytes(c))
	if err != nil {
		logger.Warnf("Emptying old trash items: %v", err)
	}
	if len(removed) > 0 {
		logger.Infof("Permanently deleted %d old trash item(s)", len(removed))
	}
}

// TrashRestoreResult says what a restore did.
type TrashRestoreResult struct {
	ImageID int      `json:"imageId,omitempty"`
	SceneID int      `json:"sceneId,omitempty"`
	Skipped []string `json:"skipped,omitempty"`
}

// RestoreTrashEntry puts an entry's files back, scans them, and reapplies its
// metadata to the Image the scan creates. It never overwrites a file that is
// already at the original path. The entry is removed once restored.
func (s *Manager) RestoreTrashEntry(ctx context.Context, id string, progress *job.Progress) (*TrashRestoreResult, error) {
	store, ok := TrashStore(s.Config)
	if !ok {
		return nil, errors.New("no trash folder is configured")
	}
	e, err := store.Get(id)
	if err != nil {
		return nil, err
	}
	isScene := e.Kind == trash.KindScene
	if e.Kind != trash.KindImage && !isScene {
		return nil, fmt.Errorf("restoring %s items is not supported", e.Kind)
	}
	if e.State == trash.StatePending && !TrashEntryStale(e, time.Now()) {
		return nil, errors.New("this item is still being deleted")
	}
	var snapshot sqlite.TrashSnapshot
	if err := json.Unmarshal(e.Snapshot, &snapshot); err != nil {
		return nil, fmt.Errorf("reading the saved metadata: %w", err)
	}
	if len(e.Files) == 0 {
		return nil, errors.New("this item has no files to restore")
	}

	// Check every file before moving any.
	for _, f := range e.Files {
		_, err := os.Stat(f.Original)
		switch {
		case f.Stored == "" && err != nil:
			return nil, fmt.Errorf("the file %s is no longer there", f.Original)
		case f.Stored != "" && err == nil:
			return nil, fmt.Errorf("a file already exists at %s; move it away first", f.Original)
		case f.Stored != "" && !errors.Is(err, fs.ErrNotExist):
			return nil, fmt.Errorf("checking %s: %w", f.Original, err)
		}
		if f.Stored != "" {
			if _, err := os.Stat(store.StoredPath(e, f)); err != nil {
				return nil, fmt.Errorf("the trashed copy of %s is missing", f.Original)
			}
		}
	}
	// Never apply the snapshot to an Image that exists now: a kept file that
	// another Image still uses would have its metadata replaced.
	if err := s.Repository.WithReadTxn(ctx, func(ctx context.Context) error {
		for _, f := range e.Files {
			if err := refuseLiveMediaFile(ctx, s.Repository, f.Original); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(e.Files))
	for i := range e.Files {
		f := &e.Files[i]
		paths = append(paths, f.Original)
		if f.Stored == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(f.Original), 0755); err != nil {
			return nil, fmt.Errorf("recreating the folder for %s: %w", f.Original, err)
		}
		if err := fsutil.SafeMove(store.StoredPath(e, *f), f.Original); err != nil {
			return nil, fmt.Errorf("moving %s back: %w", f.Original, err)
		}
		// Record progress so a failed scan can be retried from here.
		f.Stored, f.LeftAt = "", ""
		if err := store.Save(e); err != nil {
			logger.Warnf("Trash entry %s: %v", e.ID, err)
		}
	}

	if err := trashScan(ctx, s, paths, progress); err != nil {
		return nil, fmt.Errorf("the file is back at %s, but the library scan failed: %w", paths[0], err)
	}

	result := &TrashRestoreResult{}
	r := s.Repository
	restore := restoreImageMetadata
	if isScene {
		restore = restoreSceneMetadata
	}
	if err := r.WithTxn(ctx, func(ctx context.Context) error {
		return restore(ctx, r, store, e, &snapshot, paths, result)
	}); err != nil {
		return nil, fmt.Errorf("the file is back at %s, but its metadata was not restored: %w", paths[0], err)
	}
	if err := store.Remove(e.ID); err != nil {
		logger.Warnf("Removing restored trash entry %s: %v", e.ID, err)
	}
	return result, nil
}

// trashScan registers restored files with the library. Tests replace it,
// since a real scan needs ffmpeg and library folders.
var trashScan = func(ctx context.Context, s *Manager, paths []string, progress *job.Progress) error {
	return s.ScanNow(ctx, ScanMetadataInput{
		Paths: paths,
		ScanMetadataOptions: config.ScanMetadataOptions{
			ScanGenerateThumbnails: true,
		},
	}, progress)
}

// trashPendingStale is how long a pending entry may wait for its delete to
// finish; older ones were left by a crash and can be restored or deleted.
const trashPendingStale = time.Hour

// TrashEntryStale reports a pending entry left behind by a crash.
func TrashEntryStale(e *trash.Entry, now time.Time) bool {
	return e.State == trash.StatePending && now.Sub(e.DeletedAt) > trashPendingStale
}

func refuseLiveMediaFile(ctx context.Context, r models.Repository, path string) error {
	f, err := r.File.FindByPath(ctx, path, true)
	if err != nil || f == nil {
		return err
	}
	images, err := r.Image.FindByFileID(ctx, f.Base().ID)
	if err != nil {
		return err
	}
	if len(images) > 0 {
		return fmt.Errorf("%s belongs to Image %d now; restoring would replace its metadata", path, images[0].ID)
	}
	scenes, err := r.Scene.FindByFileID(ctx, f.Base().ID)
	if err != nil {
		return err
	}
	if len(scenes) > 0 {
		return fmt.Errorf("%s belongs to Video %d now; restoring would replace its metadata", path, scenes[0].ID)
	}
	return nil
}

// restoreImageMetadata applies the snapshot to the new Image the scan made
// for the restored files.
func restoreImageMetadata(ctx context.Context, r models.Repository, _ trash.Store, _ *trash.Entry, snapshot *sqlite.TrashSnapshot, paths []string, result *TrashRestoreResult) error {
	for _, path := range paths {
		f, err := r.File.FindByPath(ctx, path, true)
		if err != nil {
			return err
		}
		if f == nil {
			continue
		}
		images, err := r.Image.FindByFileID(ctx, f.Base().ID)
		if err != nil {
			return err
		}
		if len(images) > 0 {
			result.ImageID = images[0].ID
			// The scan may attach the file to an existing Image with the
			// same fingerprint; only a new Image holding just these files
			// may receive the snapshot.
			if err := images[0].LoadFiles(ctx, r.Image); err != nil {
				return err
			}
			for _, other := range images[0].Files.List() {
				if !slices.Contains(paths, other.Base().Path) {
					return fmt.Errorf("the file was added to existing Image %d, so its saved metadata was not applied", images[0].ID)
				}
			}
			break
		}
	}
	if result.ImageID == 0 {
		return fmt.Errorf("the scanner did not register %s; check scan exclusions", paths[0])
	}
	skipped, err := sqlite.RestoreImageFromTrash(ctx, result.ImageID, snapshot)
	result.Skipped = skipped
	return err
}

// restoreSceneMetadata gathers the restored video files into one new Video
// (a scan makes one per distinct file), keeping the old primary file first,
// then applies the snapshot and the saved cover.
func restoreSceneMetadata(ctx context.Context, r models.Repository, store trash.Store, e *trash.Entry, snapshot *sqlite.TrashSnapshot, paths []string, result *TrashRestoreResult) error {
	var fileIDs []models.FileID
	var scenes []*models.Scene
	for _, path := range paths {
		f, err := r.File.FindByPath(ctx, path, true)
		if err != nil {
			return err
		}
		if f == nil {
			continue
		}
		found, err := r.Scene.FindByFileID(ctx, f.Base().ID)
		if err != nil {
			return err
		}
		if len(found) == 0 {
			continue // a funscript, or a file the scan skipped
		}
		fileIDs = append(fileIDs, f.Base().ID)
		for _, sc := range found {
			if err := sc.LoadFiles(ctx, r.Scene); err != nil {
				return err
			}
			for _, other := range sc.Files.List() {
				if !slices.Contains(paths, other.Path) {
					return fmt.Errorf("the file was added to existing Video %d, so its saved metadata was not applied", sc.ID)
				}
			}
			if !slices.ContainsFunc(scenes, func(s *models.Scene) bool { return s.ID == sc.ID }) {
				scenes = append(scenes, sc)
			}
		}
	}
	if len(scenes) == 0 {
		return fmt.Errorf("the scanner did not register %s; check scan exclusions", paths[0])
	}
	target := scenes[0]
	if len(scenes) > 1 {
		if err := r.Scene.AssignFiles(ctx, target.ID, fileIDs[1:]); err != nil {
			return fmt.Errorf("joining the restored files into one Video: %w", err)
		}
		for _, extra := range scenes[1:] {
			if err := r.Scene.Destroy(ctx, extra.ID); err != nil {
				return fmt.Errorf("joining the restored files into one Video: %w", err)
			}
		}
	}
	result.SceneID = target.ID
	skipped, err := sqlite.RestoreSceneFromTrash(ctx, target.ID, snapshot)
	result.Skipped = skipped
	if err != nil {
		return err
	}
	if cover, ok := snapshot.Image["cover_blob"]; ok && !cover.IsNull {
		data, err := store.ThumbnailData(e)
		if err == nil && len(data) > 0 {
			if err := r.Scene.UpdateCover(ctx, target.ID, data); err != nil {
				return fmt.Errorf("restoring the cover: %w", err)
			}
		} else {
			result.Skipped = append(result.Skipped, "cover")
		}
	}
	return nil
}

var (
	_ image.Trasher = (*ImageTrash)(nil)
	_ scene.Trasher = (*ImageTrash)(nil)
)
