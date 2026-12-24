package api

import (
	"context"
	"crypto/md5" //nolint:gosec // Media identity, not security.
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/booru"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/mediaconvert"
)

type booruDownloadSettings struct {
	JPEGToJXL        bool     `json:"jpegToJXL,omitempty"` // Legacy preference, migrated to converter defaults.
	Convert          bool     `json:"convert"`
	ImportTags       bool     `json:"importTags"`
	AutoTagImages    bool     `json:"autoTagImages"`
	AutoTagSources   []string `json:"autoTagSources,omitempty"`
	AutoTagCamie     bool     `json:"autoTagCamie"`
	AutoTagEva02     bool     `json:"autoTagEva02"`
	DefaultDirectory string   `json:"defaultDirectory"`
	FilenameTemplate string   `json:"filenameTemplate,omitempty"`
	MaxFileSizeMiB   int      `json:"maxFileSizeMiB"`
	Roots            []string `json:"roots,omitempty"`
}

const (
	booruDefaultFileSizeMiB = 256
	booruHardMaxFileSizeMiB = 512
)

func normalizeBooruFileSizeMiB(value int) (int, error) {
	if value == 0 { // Existing configurations have no size field.
		return booruDefaultFileSizeMiB, nil
	}
	if value < 16 || value > booruHardMaxFileSizeMiB {
		return 0, fmt.Errorf("file size limit must be between 16 and %d MiB", booruHardMaxFileSizeMiB)
	}
	return value, nil
}

// Require both source ID and instance: an alias of the same site is not
// automatically authorized, and changing an ID, engine, or URL revokes opt-in.
func booruAutoTagSourceKey(source booru.Source) string {
	return source.ID + ":" + source.Instance()
}

func (settings booruDownloadSettings) autoTagsSource(source booru.Source) bool {
	return settings.AutoTagImages && (settings.AutoTagCamie || settings.AutoTagEva02) &&
		slices.Contains(settings.AutoTagSources, booruAutoTagSourceKey(source))
}

func (settings booruDownloadSettings) validateAutoTagSources(sources []booru.Source) error {
	if len(settings.AutoTagSources) > 64 {
		return fmt.Errorf("select at most 64 auto-tagging sources")
	}
	seen := map[string]bool{}
	for _, instance := range settings.AutoTagSources {
		valid := false
		for _, source := range sources {
			if booruAutoTagSourceKey(source) == instance {
				valid = true
				break
			}
		}
		if !valid || seen[instance] {
			return fmt.Errorf("auto-tagging source is unavailable, changed or duplicated; refresh sources")
		}
		seen[instance] = true
	}
	if settings.AutoTagImages {
		if len(settings.AutoTagSources) == 0 {
			return fmt.Errorf("select at least one booru source for automatic image tagging")
		}
		if !settings.AutoTagCamie && !settings.AutoTagEva02 {
			return fmt.Errorf("enable Camie or EVA02 for automatic image tagging")
		}
	}
	return nil
}

// A separately saved Booru template remains an override for legacy download
// receipts. Without one, all new downloads use the same validated layout as
// Image display headings. Invalid UI input never reaches filesystem rendering.
func effectiveBooruFilenameTemplate(override string, ui map[string]interface{}) string {
	if override != "" {
		return override
	}
	layout, _ := ui["imageFilenameLayout"].(string)
	if layout != "" && booru.ValidateFilenameTemplate(layout) == nil {
		return layout
	}
	return ""
}

var booruDownloadSettingsMu sync.Mutex

func (rs booruBrowserRoutes) downloadSettings() (booruDownloadSettings, error) {
	value := booruDownloadSettings{MaxFileSizeMiB: booruDefaultFileSizeMiB, AutoTagCamie: true}
	data, err := os.ReadFile(filepath.Join(rs.configPath, "booru-downloads.json"))
	if errors.Is(err, os.ErrNotExist) {
		if rs.libraryRoots != nil {
			value.Roots = rs.libraryRoots()
		}
		return value, nil
	}
	if err != nil || len(data) > 8192 {
		return value, fmt.Errorf("cannot read download settings")
	}
	err = json.Unmarshal(data, &value)
	if err == nil {
		err = booru.ValidateFilenameTemplate(value.FilenameTemplate)
	}
	if err != nil {
		return value, err
	}
	value.Convert = value.Convert || value.JPEGToJXL
	value.JPEGToJXL = false
	value.MaxFileSizeMiB, err = normalizeBooruFileSizeMiB(value.MaxFileSizeMiB)
	if err != nil {
		return value, err
	}
	if rs.libraryRoots != nil {
		value.Roots = rs.libraryRoots()
	}
	return value, err
}
func (rs booruBrowserRoutes) DownloadSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	value, err := rs.downloadSettings()
	if err != nil {
		writeBooruError(w, 500, "settings", "Cannot load download settings.")
		return
	}
	var sharedFilenameLayout string
	if rs.uiConfig != nil {
		sharedFilenameLayout = effectiveBooruFilenameTemplate("", rs.uiConfig())
	}
	writeVisualSimilarityJSON(w, struct {
		booruDownloadSettings
		SharedFilenameLayout string `json:"sharedFilenameLayout,omitempty"`
	}{
		booruDownloadSettings: value,
		SharedFilenameLayout:  sharedFilenameLayout,
	})
}
func (rs booruBrowserRoutes) UpdateDownloadSettings(w http.ResponseWriter, r *http.Request) {
	var value booruDownloadSettings
	if !readBooruReviewJSON(w, r, &value) {
		return
	}
	if err := booru.ValidateFilenameTemplate(value.FilenameTemplate); err != nil {
		writeBooruError(w, 400, "filename", err.Error())
		return
	}
	limit, err := normalizeBooruFileSizeMiB(value.MaxFileSizeMiB)
	if err != nil {
		writeBooruError(w, 400, "size", err.Error())
		return
	}
	value.MaxFileSizeMiB = limit
	sources, err := rs.sources()
	if err != nil {
		writeBooruError(w, 500, "settings", "Cannot read booru sources.")
		return
	}
	if err := value.validateAutoTagSources(sources); err != nil {
		writeBooruError(w, 400, "auto-tag", err.Error())
		return
	}
	if value.DefaultDirectory != "" {
		dir, err := rs.destination(value.DefaultDirectory)
		if err != nil {
			writeBooruError(w, 400, "directory", err.Error())
			return
		}
		value.DefaultDirectory = dir
	}
	value.Convert = value.Convert || value.JPEGToJXL
	value.JPEGToJXL = false
	value.Roots = nil
	booruDownloadSettingsMu.Lock()
	defer booruDownloadSettingsMu.Unlock()
	data, err := json.Marshal(value)
	if err != nil {
		writeBooruError(w, 500, "settings", "Cannot encode download settings.")
		return
	}
	if err := writeBooruAtomic(rs.configPath, "booru-downloads.json", data); err != nil {
		writeBooruError(w, 500, "settings", "Cannot save download settings.")
		return
	}
	writeVisualSimilarityJSON(w, value)
}
func writeBooruAtomic(dir, name string, data []byte) error {
	f, err := os.CreateTemp(dir, ".booru-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = f.Chmod(0600); err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}

// booruArchiveMemberID identifies one file inside a post's archive. It must not
// depend on the media key, which changes when the server restarts: the same
// file would then be saved a second time.
func booruArchiveMemberID(source booru.Source, archiveID string, file booruArchiveFile) string {
	identity := sha256.Sum256([]byte("archive\x00" + source.Instance() + "\x00" + archiveID + "\x00" + strconv.Itoa(file.Index) + "\x00" + file.Name))
	return "a" + hex.EncodeToString(identity[:16])
}

type booruDownloadRequest struct {
	Key         string `json:"key"`
	Convert     bool   `json:"convert"`
	Cancel      int    `json:"cancel,omitempty"`
	Token       string `json:"token,omitempty"`
	Destination string `json:"destination,omitempty"`
	Computer    bool   `json:"computer,omitempty"`
	ArchiveFile *int   `json:"archiveFile,omitempty"`
}
type booruDownloadState struct {
	JobID       int                 `json:"jobID"`
	Token       string              `json:"token"`
	Status      string              `json:"status"`
	FinishedAt  time.Time           `json:"-"` // Set at the terminal status transition.
	Error       string              `json:"error,omitempty"`
	URL         string              `json:"url,omitempty"`
	Filename    string              `json:"filename,omitempty"`
	OriginalMD5 string              `json:"originalMD5,omitempty"`
	OutputMD5   string              `json:"outputMD5,omitempty"`
	Converted   bool                `json:"converted"`
	Library     *booruLibraryResult `json:"library,omitempty"`
	SavedPath   string              `json:"savedPath,omitempty"`
}

var booruDownloads = struct {
	sync.Mutex
	jobs map[int]*booruDownloadState
}{jobs: map[int]*booruDownloadState{}}

const booruDownloadJobLimit = 100

// Called while holding booruDownloads.Mutex. Keep running and queued jobs;
// reclaim the oldest completed, failed or cancelled status when at capacity.
// Evicting a status does not cancel its native job or delete its saved file.
func reclaimBooruDownloadSlot(states map[int]*booruDownloadState, limit int) bool {
	if limit <= 0 {
		return false
	}
	for len(states) >= limit {
		oldestID := -1
		var oldestTime time.Time
		for id, state := range states {
			if state == nil {
				continue
			}
			switch state.Status {
			case "complete", "failed", "cancelled":
				if oldestID < 0 || state.FinishedAt.Before(oldestTime) ||
					(state.FinishedAt.Equal(oldestTime) && id < oldestID) {
					oldestID, oldestTime = id, state.FinishedAt
				}
			}
		}
		if oldestID < 0 {
			return false // All slots are occupied by active downloads.
		}
		delete(states, oldestID)
	}
	return true
}

func (rs booruBrowserRoutes) DownloadStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, _ := strconv.Atoi(r.URL.Query().Get("jobID"))
	var native *job.Job
	if rs.jobs != nil {
		native = rs.jobs.GetJob(id)
	}
	booruDownloads.Lock()
	defer booruDownloads.Unlock()
	state := booruDownloads.jobs[id]
	if state != nil && native != nil && native.Status == job.StatusCancelled {
		state.Status, state.Error = "cancelled", "Download cancelled."
		if state.FinishedAt.IsZero() {
			state.FinishedAt = time.Now()
		}
	}
	if state == nil || state.Token != r.URL.Query().Get("token") {
		writeBooruError(w, 404, "download", "Download expired or the server restarted. Start it again.")
		return
	}
	writeVisualSimilarityJSON(w, state)
}

func (rs booruBrowserRoutes) StartDownload(w http.ResponseWriter, r *http.Request) {
	var input booruDownloadRequest
	if !readBooruReviewJSON(w, r, &input) {
		return
	}
	if rs.jobs == nil || rs.downloads == nil {
		writeBooruError(w, 503, "download", "Download service is unavailable.")
		return
	}
	if input.Cancel > 0 {
		booruDownloads.Lock()
		state := booruDownloads.jobs[input.Cancel]
		booruDownloads.Unlock()
		if state == nil || state.Token != input.Token {
			writeBooruError(w, 404, "download", "Download not found.")
			return
		}
		rs.jobs.CancelJob(input.Cancel)
		booruDownloads.Lock()
		if state.Status == "queued" {
			state.Status, state.Error = "cancelled", "Download cancelled."
			state.FinishedAt = time.Now()
		}
		booruDownloads.Unlock()
		writeVisualSimilarityJSON(w, map[string]bool{"cancelled": true})
		return
	}
	source, post, ok := rs.mediaSnapshot(input.Key)
	if !ok {
		writeBooruError(w, 410, "expired", "Post expired or its source changed. Refresh the search.")
		return
	}

	preferences, err := rs.downloadSettings()
	if err != nil {
		writeBooruError(w, 500, "settings", "Cannot read download settings.")
		return
	}
	// Freeze the effective template for this job and its durable receipt.
	preferences.FilenameTemplate = effectiveBooruFilenameTemplate(
		preferences.FilenameTemplate, config.GetInstance().GetUIConfiguration(),
	)
	post.ImportTags = preferences.ImportTags && !input.Computer
	shouldAutoTag := !input.Computer && preferences.autoTagsSource(source)
	maxFileBytes := int64(preferences.MaxFileSizeMiB) << 20
	if post.OriginalURL == "" || post.Bytes > maxFileBytes {
		writeBooruError(w, 400, "download", fmt.Sprintf("Original unavailable or larger than the %d MiB download limit.", preferences.MaxFileSizeMiB))
		return
	}
	if input.ArchiveFile != nil {
		if *input.ArchiveFile < 0 || *input.ArchiveFile >= booruArchiveMaxFiles ||
			!supportedBooruArchiveFormat(post.Format) {
			writeBooruError(w, 400, "archive", "Invalid archive file selection.")
			return
		}
		if source.ApprovedMediaURL(post.OriginalURL) != post.OriginalURL || post.Bytes > maxFileBytes {
			writeBooruError(w, 400, "archive", "Archive source is no longer allowed or exceeds the preview limit.")
			return
		}
	}
	flash := input.ArchiveFile == nil && strings.EqualFold(post.Format, "swf")
	if flash && !input.Computer {
		writeBooruError(w, 400, "media", "SWF originals can be downloaded for a Flash emulator.")
		return
	}
	// A saved "convert" preference is kept while conversion is turned off, so
	// a download to this computer must not be refused for it. Downloads to
	// Stash check the switch when they run and import the original.
	if input.Computer && input.Convert && !conversionEnabled() {
		input.Convert = false
	}
	destination := ""
	if !input.Computer {
		if input.Destination == "" {
			input.Destination = preferences.DefaultDirectory
		}
		var err error
		destination, err = rs.destination(input.Destination)
		if err != nil {
			writeBooruError(w, 400, "directory", err.Error())
			return
		}
		if rs.importFile == nil {
			writeBooruError(w, 503, "import", "Native import is unavailable.")
			return
		}
	} else if input.Convert {
		writeBooruError(w, 400, "convert", "Conversion uses Stash's converter defaults after importing. Choose Download to Stash.")
		return
	}
	state := &booruDownloadState{Status: "queued", Token: mediaconvert.NewID()}
	booruDownloads.Lock()
	if !reclaimBooruDownloadSlot(booruDownloads.jobs, booruDownloadJobLimit) {
		booruDownloads.Unlock()
		writeBooruError(w, 429, "download", "100 downloads are still queued or running. Wait for one to finish or cancel a job.")
		return
	}
	// Hold the state lock through registration so the dispatcher cannot race JobID.
	id := rs.jobs.Add(r.Context(), "Booru download: "+source.ID+" #"+post.ID, job.MakeJobExec(func(ctx context.Context, progress *job.Progress) (retErr error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		set := func(status string) { booruDownloads.Lock(); state.Status = status; booruDownloads.Unlock() }
		set("downloading")
		rs.lookUpSnapshotTypes(ctx, input.Key, 10*time.Second)
		if _, typed, ok := rs.mediaSnapshot(input.Key); ok {
			post.Tags = typed.Tags
		}
		defer func() {
			booruDownloads.Lock()
			defer booruDownloads.Unlock()
			switch {
			case ctx.Err() != nil:
				state.Status, state.Error = "cancelled", "Download cancelled or timed out."
			case retErr != nil:
				state.Status, state.Error = "failed", retErr.Error()
			default:
				state.Status = "complete"
			}
			state.FinishedAt = time.Now()
		}()
		var archiveBytes []byte
		var archiveFormat string
		var selected booruArchiveFile
		if input.ArchiveFile != nil {
			archiveFormat = strings.ToLower(post.Format)
			data, err := rs.loadBooruArchive(r.WithContext(ctx), input.Key)
			if err != nil {
				return fmt.Errorf("archive could not be fetched: %w", err)
			}
			listing, _, err := openBooruArchiveEntriesWithLimit(data, archiveFormat, maxFileBytes)
			if err != nil {
				return err
			}
			found := false
			for _, item := range listing.Files {
				if item.Index == *input.ArchiveFile {
					selected, found = item, true
					break
				}
			}
			if !found {
				return fmt.Errorf("selected archive entry is not supported")
			}
			archiveBytes = data
			// A distinct stable receipt and output name for each archive member,
			// rather than overwriting or deduplicating against the parent archive.
			post.ID = booruArchiveMemberID(source, post.ID, selected)
			post.Filename = filepath.Base(selected.Name)
			post.Bytes = int64(selected.Bytes)
			post.MD5 = ""
			post.Format = selected.Format
		}
		if !input.Computer {
			receipt := rs.reusableDownloadReceipt(destination, source, post, input.Convert, preferences.FilenameTemplate)
			if receipt != nil {
				path, _ := receipt.fileForRetry()
				converted := receipt.Library != nil && receipt.Library.Converted
				booruDownloads.Lock()
				state.SavedPath = path
				state.OriginalMD5, state.OutputMD5 = receipt.OriginalMD5, receipt.OutputMD5
				booruDownloads.Unlock()
				set("importing")
				if input.Convert && !converted {
					set("importing/converting")
				}
				imported, err := rs.importFile(ctx, path, source, rs.withArchiveCreatorNames(ctx, source, post), input.Convert && !converted, progress)
				if err != nil {
					return fmt.Errorf("saved file still needs import or conversion: %w", err)
				}
				imported.Converted = imported.Converted || converted
				if shouldAutoTag && !receipt.AutoTagged && imported.Kind == "image" {
					set("auto-tagging")
					receipt.AutoTagged = rs.autoTagDownloadedImage(ctx, preferences, &imported)
				}
				receipt.Library = &imported
				receipt.addPage(post.PostURL)
				receipt.Convert = input.Convert
				if imported.Path != "" {
					receipt.OutputMD5, _ = mediaconvert.MD5(imported.Path)
				}
				if err := rs.saveDownloadReceipt(*receipt); err != nil {
					return fmt.Errorf("import recovered but its receipt could not be updated")
				}
				booruDownloads.Lock()
				state.Library = &imported
				state.Converted = imported.Converted
				state.SavedPath = imported.Path
				state.OriginalMD5, state.OutputMD5 = receipt.OriginalMD5, receipt.OutputMD5
				booruDownloads.Unlock()
				return nil
			}
		}
		dir, err := os.MkdirTemp("", "stash-booru-download-*")
		if err != nil {
			return fmt.Errorf("cannot stage download")
		}
		defer os.RemoveAll(dir)
		original := filepath.Join(dir, "original")
		f, err := os.OpenFile(original, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return fmt.Errorf("cannot stage original")
		}
		var info booru.MediaInfo
		if input.ArchiveFile != nil {
			_, open, archiveErr := openBooruArchiveEntriesWithLimit(archiveBytes, archiveFormat, maxFileBytes)
			if archiveErr != nil {
				_ = f.Close()
				return archiveErr
			}
			var decoded []byte
			decoded, info.ContentType, err = readBooruArchiveStreamWithLimit(ctx, func() (io.ReadCloser, error) {
				return open(selected.Index)
			}, selected, maxFileBytes)
			if err == nil {
				_, err = f.Write(decoded)
				if err == nil {
					checksum := md5.Sum(decoded) //nolint:gosec // Content fingerprint.
					info.MD5 = hex.EncodeToString(checksum[:])
					info.Extension = selected.Format
					info.Bytes = int64(len(decoded))
				}
			}
		} else {
			info, err = rs.client.FetchMedia(ctx, source, booru.MediaRequest{
				URL: post.OriginalURL, Limit: maxFileBytes, ExpectedBytes: post.Bytes,
				ExpectedMD5: post.MD5, AllowSWF: flash && input.Computer,
			}, f)
			if err == nil && flash && info.Extension != "swf" {
				err = fmt.Errorf("provider did not return an SWF original")
			}
		}
		if err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return fmt.Errorf("cannot save original")
		}
		path := original + "." + info.Extension
		if err = os.Rename(original, path); err != nil {
			return fmt.Errorf("cannot stage original")
		}
		outputMD5 := info.MD5
		converted := false

		if err = ctx.Err(); err != nil {
			return err
		}
		if !input.Computer {
			// Stage in the destination filesystem, then publish without replacing any
			// existing file. A durable receipt permits retry after scan/conversion errors.
			valid, validateErr := rs.destination(destination)
			if validateErr != nil || valid != destination {
				return fmt.Errorf("destination changed while downloading; file was not published")
			}
			saved, saveErr := rs.publishTemplatedBooruFile(ctx, path, destination, source, post, info.MD5, info.Extension, preferences.FilenameTemplate)
			if saveErr != nil {
				return saveErr
			}
			booruDownloads.Lock()
			state.SavedPath = saved
			booruDownloads.Unlock()
			receipt := booruDownloadReceipt{Source: source.Public(), Post: post, OriginalMD5: info.MD5, SavedPath: saved, Convert: input.Convert, Directory: destination, Template: preferences.FilenameTemplate, DownloadedAt: time.Now().UTC().Format(time.RFC3339)}
			if err := rs.saveDownloadReceipt(receipt); err != nil {
				return fmt.Errorf("file saved, but receipt could not be written; retry native scan for %s", saved)
			}
			set("importing")
			if input.Convert {
				set("importing/converting")
			}
			imported, importErr := rs.importFile(ctx, saved, source, rs.withArchiveCreatorNames(ctx, source, post), input.Convert, progress)
			booruDownloads.Lock()
			state.Library = &imported
			state.Converted = imported.Converted
			state.Filename = filepath.Base(imported.Path)
			booruDownloads.Unlock()
			if importErr == nil && shouldAutoTag && imported.Kind == "image" {
				set("auto-tagging")
				receipt.AutoTagged = rs.autoTagDownloadedImage(ctx, preferences, &imported)
			}
			if imported.Path != "" {
				receipt.Library = &imported
				receipt.OutputMD5, _ = mediaconvert.MD5(imported.Path)
				if saveErr := rs.saveDownloadReceipt(receipt); saveErr != nil {
					return fmt.Errorf("file imported, but receipt update failed; original remains in Stash")
				}
			}
			if importErr != nil {
				return fmt.Errorf("file saved in Stash; import/conversion needs retry: %w", importErr)
			}
			booruDownloads.Lock()
			state.OriginalMD5, state.OutputMD5 = info.MD5, receipt.OutputMD5
			booruDownloads.Unlock()
			return nil
		}
		// Native DownloadStore owns this completed file; partial/staged files are
		// always removed. Nothing is imported or marked in-library by an export.
		exported, err := os.CreateTemp("", "stash-booru-export-*."+info.Extension)
		if err != nil {
			return fmt.Errorf("cannot prepare download")
		}
		exportPath := exported.Name()
		if err = exported.Close(); err == nil {
			err = os.Rename(path, exportPath)
		}
		if err != nil {
			os.Remove(exportPath)
			return fmt.Errorf("cannot prepare download")
		}
		key, err := rs.downloads.RegisterFile(exportPath, info.ContentType, false)
		if err != nil {
			os.Remove(exportPath)
			return fmt.Errorf("cannot register download")
		}
		rs.downloads.ExpireFile(key, time.Hour)
		filename := source.ID + "-" + post.ID + "." + info.Extension
		booruDownloads.Lock()
		state.URL = "downloads/" + key + "/" + filename
		state.Filename, state.OriginalMD5, state.OutputMD5, state.Converted = filename, info.MD5, outputMD5, converted
		booruDownloads.Unlock()
		progress.SetTotal(1)
		progress.Increment()
		return nil
	}))
	state.JobID = id
	booruDownloads.jobs[id] = state
	booruDownloads.Unlock()
	time.AfterFunc(time.Hour, func() {
		rs.jobs.CancelJob(id)
		booruDownloads.Lock()
		defer booruDownloads.Unlock()
		delete(booruDownloads.jobs, id)
	})
	writeVisualSimilarityJSON(w, map[string]any{"jobID": id, "token": state.Token})
}
