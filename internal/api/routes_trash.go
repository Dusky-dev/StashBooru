package api

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/trash"
)

// trashRestoreState remembers running and finished restores for the UI.
var trashRestoreState = struct {
	sync.Mutex
	running map[string]int
	results map[string]trashRestoreOutcome
}{running: map[string]int{}, results: map[string]trashRestoreOutcome{}}

type trashRestoreOutcome struct {
	ImageID int      `json:"imageId,omitempty"`
	SceneID int      `json:"sceneId,omitempty"`
	Skipped []string `json:"skipped,omitempty"`
	Error   string   `json:"error,omitempty"`
}

type trashItem struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	MediaID   int       `json:"mediaId"`
	Title     string    `json:"title"`
	DeletedAt time.Time `json:"deletedAt"`
	State     string    `json:"state"`
	Size      int64     `json:"size"`
	Paths     []string  `json:"paths"`
	FileKept  bool      `json:"fileKept"`
	Preview   bool      `json:"preview"`
	FullSize  bool      `json:"fullSize"`
	Restoring bool      `json:"restoring"`
	Error     string    `json:"error,omitempty"`
}

type trashSettings struct {
	Enabled       bool `json:"enabled"`
	RetentionDays int  `json:"retentionDays"`
	MaxSizeGiB    int  `json:"maxSizeGiB"`
}

type trashStatus struct {
	Settings trashSettings `json:"settings"`
	// LimitBytes is the size limit in force (the cache share or the
	// trash's own setting); -1 is none. Larger items are not kept.
	LimitBytes int64                          `json:"limitBytes"`
	Folder     string                         `json:"folder"`
	Usage      int64                          `json:"usage"`
	Items      []trashItem                    `json:"items"`
	Restored   map[string]trashRestoreOutcome `json:"restored"`
}

type trashRequest struct {
	Action   string         `json:"action"`
	ID       string         `json:"id,omitempty"`
	Settings *trashSettings `json:"settings,omitempty"`
}

func currentTrashSettings(c *config.Config) trashSettings {
	return trashSettings{
		Enabled:       c.GetTrashEnabled(),
		RetentionDays: c.GetTrashRetentionDays(),
		MaxSizeGiB:    c.GetTrashMaxSizeGiB(),
	}
}

func readTrashStatus(c *config.Config) (trashStatus, error) {
	status := trashStatus{Settings: currentTrashSettings(c), LimitBytes: manager.TrashMaxBytes(c), Folder: manager.TrashRoot(c), Items: []trashItem{}}
	store, ok := manager.TrashStore(c)
	if !ok {
		return status, nil
	}
	entries, err := store.List()
	if err != nil {
		return status, err
	}
	trashRestoreState.Lock()
	defer trashRestoreState.Unlock()
	pruneTrashRestoresLocked()
	status.Restored = map[string]trashRestoreOutcome{}
	for id, outcome := range trashRestoreState.results {
		status.Restored[id] = outcome
	}
	for _, e := range entries {
		item := trashItem{
			ID: e.ID, Kind: e.Kind, MediaID: e.MediaID, Title: e.Title, DeletedAt: e.DeletedAt,
			State: e.State, Size: e.Size(), Paths: []string{},
		}
		for _, f := range e.Files {
			item.Paths = append(item.Paths, f.Original)
			if f.Stored == "" {
				item.FileKept = true
			}
		}
		item.Preview = trashImageType(store.PreviewPath(e))
		item.FullSize = trashImageType(store.OriginalPath(e))
		_, item.Restoring = trashRestoreState.running[e.ID]
		if outcome, ok := trashRestoreState.results[e.ID]; ok {
			item.Error = outcome.Error
		}
		status.Usage += item.Size
		status.Items = append(status.Items, item)
	}
	return status, nil
}

func handleTrashGet(w http.ResponseWriter, r *http.Request) {
	c := manager.GetInstance().Config
	if r.URL.Query().Get("settings") == "1" {
		// Settings only, for the delete dialogs: no listing.
		writeVisualSimilarityJSON(w, trashStatus{Settings: currentTrashSettings(c), LimitBytes: manager.TrashMaxBytes(c), Folder: manager.TrashRoot(c), Items: []trashItem{}})
		return
	}
	status, err := readTrashStatus(c)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeVisualSimilarityJSON(w, status)
}

func handleTrashPost(w http.ResponseWriter, r *http.Request) {
	var request trashRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&request); err != nil {
		http.Error(w, "invalid trash request: "+err.Error(), http.StatusBadRequest)
		return
	}
	mgr := manager.GetInstance()
	c := mgr.Config
	store, ok := manager.TrashStore(c)
	if !ok && request.Action != "settings" {
		http.Error(w, "no trash folder is configured", http.StatusBadRequest)
		return
	}

	switch request.Action {
	case "settings":
		s := request.Settings
		if s == nil || s.RetentionDays < 0 || s.MaxSizeGiB < 0 {
			http.Error(w, "retention days and size limit must be 0 or more", http.StatusBadRequest)
			return
		}
		c.SetInterface(config.TrashEnabled, s.Enabled)
		c.SetInterface(config.TrashRetentionDays, s.RetentionDays)
		if !cacheBudgetActive() {
			c.SetInterface(config.TrashMaxSizeGiB, s.MaxSizeGiB)
		}
		if err := c.Write(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		manager.PurgeTrash(c)
	case "delete":
		if trashRestoreRunning(request.ID) {
			http.Error(w, "this item is being restored", http.StatusConflict)
			return
		}
		if e, err := store.Get(request.ID); err != nil {
			trashError(w, err)
			return
		} else if e.State == trash.StatePending && !manager.TrashEntryStale(e, time.Now()) {
			http.Error(w, "this item is still being deleted", http.StatusConflict)
			return
		}
		if err := store.Remove(request.ID); err != nil {
			trashError(w, err)
			return
		}
	case "empty":
		entries, err := store.List()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		for _, e := range entries {
			if (e.State == trash.StatePending && !manager.TrashEntryStale(e, time.Now())) || trashRestoreRunning(e.ID) {
				continue
			}
			if err := store.Remove(e.ID); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
	case "restore":
		if _, err := store.Get(request.ID); err != nil {
			trashError(w, err)
			return
		}
		trashRestoreState.Lock()
		pruneTrashRestoresLocked()
		if _, running := trashRestoreState.running[request.ID]; running {
			trashRestoreState.Unlock()
			http.Error(w, "this item is already being restored", http.StatusConflict)
			return
		}
		delete(trashRestoreState.results, request.ID)
		id := request.ID
		trashRestoreState.running[id] = mgr.JobManager.Add(r.Context(), "Restoring from the trash", job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
			result, err := mgr.RestoreTrashEntry(ctx, id, progress)
			outcome := trashRestoreOutcome{}
			if err != nil {
				outcome.Error = err.Error()
				logger.Errorf("Restoring trash item %s: %v", id, err)
			} else {
				outcome.ImageID, outcome.SceneID, outcome.Skipped = result.ImageID, result.SceneID, result.Skipped
			}
			trashRestoreState.Lock()
			delete(trashRestoreState.running, id)
			trashRestoreState.results[id] = outcome
			trashRestoreState.Unlock()
			return err
		}))
		trashRestoreState.Unlock()
	default:
		http.Error(w, "unsupported trash action", http.StatusBadRequest)
		return
	}
	handleTrashGet(w, r)
}

func trashRestoreRunning(id string) bool {
	trashRestoreState.Lock()
	defer trashRestoreState.Unlock()
	pruneTrashRestoresLocked()
	_, running := trashRestoreState.running[id]
	return running
}

// pruneTrashRestoresLocked forgets restores whose job ended without running
// (cancelled while queued).
func pruneTrashRestoresLocked() {
	jobs := manager.GetInstance().JobManager
	for id, jobID := range trashRestoreState.running {
		j := jobs.GetJob(jobID)
		if j == nil || j.Status == job.StatusFinished || j.Status == job.StatusCancelled || j.Status == job.StatusFailed {
			delete(trashRestoreState.running, id)
		}
	}
}

func trashError(w http.ResponseWriter, err error) {
	if errors.Is(err, trash.ErrNotFound) {
		http.Error(w, "trash item not found", http.StatusNotFound)
		return
	}
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

// trashPreviewMaxBytes caps serving a stored original as a preview when the
// entry has no thumbnail.
const trashPreviewMaxBytes = 25 << 20

// trashImageType reports whether path is an image the browser can show.
func trashImageType(path string) bool {
	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	return path != "" && strings.HasPrefix(contentType, "image/") && !strings.Contains(contentType, "svg")
}

func handleTrashThumbnail(w http.ResponseWriter, r *http.Request) {
	store, ok := manager.TrashStore(manager.GetInstance().Config)
	if !ok {
		http.NotFound(w, r)
		return
	}
	e, err := store.Get(r.URL.Query().Get("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// full=1 serves the trashed file itself, for viewing at full size.
	full := r.URL.Query().Get("full") == "1"
	path := store.PreviewPath(e)
	if full {
		path = store.OriginalPath(e)
	}
	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	if path == "" || !strings.HasPrefix(contentType, "image/") || strings.Contains(contentType, "svg") {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() || (!full && e.Thumbnail == "" && info.Size() > trashPreviewMaxBytes) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, "", info.ModTime(), f)
}
