package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/image"
	"github.com/stashapp/stash/pkg/mediaconvert"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/plugin"
	"github.com/stashapp/stash/pkg/plugin/hook"
)

// Booru downloads that were saved, imported and converted twice from the same
// original (Pawchive's December 2026 path change made old posts look new).
// Each pair shares one original MD5 in the conversion history; the older
// image is kept because ratings, galleries and edits are most likely on it.
const booruDownloadDuplicatesStateFile = "booru-download-duplicates-v1.json"
const booruDownloadDuplicatesMaxGroups = 5000

var booruDownloadDuplicatesMu sync.Mutex

type booruDuplicateCopy struct {
	ImageID      int       `json:"imageID"`
	Path         string    `json:"path"`
	ConvertedAt  time.Time `json:"convertedAt"`
	ConversionID string    `json:"conversionID"`
	fileID       models.FileID
	outputMD5    string
}

type booruDuplicateGroup struct {
	OriginalMD5 string               `json:"originalMD5"`
	Keep        booruDuplicateCopy   `json:"keep"`
	Remove      []booruDuplicateCopy `json:"remove"`
	// Suggested is true when every copy has the kept copy's file name apart
	// from its ".converted-<id>" tag: the signature of a re-download. Other
	// groups are the same file saved from different posts, listed unselected.
	Suggested bool `json:"suggested"`
}

type booruDuplicateReport struct {
	Dismissed bool                  `json:"dismissed"`
	Truncated bool                  `json:"truncated"`
	Groups    []booruDuplicateGroup `json:"groups"`
}

type booruDuplicateRequest struct {
	Action string `json:"action"`
	// Remove lists the image IDs the person confirmed; each must still be a
	// newer copy in a group the server finds again.
	Remove []int `json:"remove,omitempty"`
}

type booruDuplicateMergeResult struct {
	ImageID     int                          `json:"imageID"`
	KeepImageID int                          `json:"keepImageID"`
	Added       similarityMetadataCopyCounts `json:"added"`
	Receipts    int                          `json:"receipts"`
	Error       string                       `json:"error,omitempty"`
	Warning     string                       `json:"warning,omitempty"`
}

// booruDuplicateCandidate is one converted Booru download in the history.
type booruDuplicateCandidate struct {
	originalMD5 string
	outputMD5   string
	instance    string
	path        string
	fileID      models.FileID
	createdAt   time.Time
	recordID    string
}

// booruBatchInstance returns the source instance of a Booru download batch
// ("booru-<instance>-<postID>"), or "" for any other conversion.
func booruBatchInstance(batch string) string {
	rest, ok := strings.CutPrefix(batch, "booru-")
	if !ok {
		return ""
	}
	instance, _, ok := strings.Cut(rest, "-")
	if !ok || len(instance) != 64 {
		return ""
	}
	return instance
}

// booruDuplicateCandidates keeps complete image conversions made by Booru
// downloads. Manual and bulk conversions, upscales and videos are never
// grouped, so a deliberate second copy is not offered for removal.
func booruDuplicateCandidates(records []*mediaconvert.Record) []booruDuplicateCandidate {
	ret := []booruDuplicateCandidate{}
	for _, record := range records {
		if record == nil || record.Status != "complete" || record.Before.Image == nil || record.After.Image == nil {
			continue
		}
		instance := booruBatchInstance(record.Batch)
		if instance == "" {
			continue
		}
		before, after := record.Before.File(), record.After.File()
		if before == nil || after == nil {
			continue
		}
		original := before.Base().Fingerprints.GetString("md5")
		if original == "" || after.Base().Path == "" {
			continue
		}
		ret = append(ret, booruDuplicateCandidate{originalMD5: original, outputMD5: after.Base().Fingerprints.GetString("md5"), instance: instance, path: after.Base().Path, fileID: after.Base().ID, createdAt: record.CreatedAt, recordID: record.ID})
	}
	return ret
}

// booruDuplicateImageResolver finds the Stash image whose only file is still
// this conversion's output (same file, same MD5). It returns 0 otherwise.
type booruDuplicateImageResolver func(ctx context.Context, candidate booruDuplicateCandidate) (int, string, error)

// groupBooruDuplicates pairs live images converted from the same original on
// the same site. Two records for one image (convert, restore, convert again)
// are one copy, not a duplicate.
func groupBooruDuplicates(ctx context.Context, candidates []booruDuplicateCandidate, resolve booruDuplicateImageResolver) ([]booruDuplicateGroup, error) {
	type key struct{ md5, instance string }
	byKey := map[key][]booruDuplicateCopy{}
	order := []key{}
	for _, candidate := range candidates {
		imageID, path, err := resolve(ctx, candidate)
		if err != nil {
			return nil, err
		}
		if imageID <= 0 {
			continue
		}
		k := key{candidate.originalMD5, candidate.instance}
		copies := byKey[k]
		found := false
		for i := range copies {
			if copies[i].ImageID == imageID {
				found = true
				// The image's first Booru conversion dates it.
				if candidate.createdAt.Before(copies[i].ConvertedAt) {
					copies[i].ConvertedAt, copies[i].ConversionID = candidate.createdAt, candidate.recordID
				}
			}
		}
		if found {
			continue
		}
		if len(copies) == 0 {
			order = append(order, k)
		}
		byKey[k] = append(copies, booruDuplicateCopy{ImageID: imageID, Path: path, ConvertedAt: candidate.createdAt, ConversionID: candidate.recordID, fileID: candidate.fileID, outputMD5: candidate.outputMD5})
	}
	groups := []booruDuplicateGroup{}
	for _, k := range order {
		copies := byKey[k]
		if len(copies) < 2 {
			continue
		}
		sort.SliceStable(copies, func(i, j int) bool {
			if !copies[i].ConvertedAt.Equal(copies[j].ConvertedAt) {
				return copies[i].ConvertedAt.Before(copies[j].ConvertedAt)
			}
			return copies[i].ImageID < copies[j].ImageID
		})
		group := booruDuplicateGroup{OriginalMD5: k.md5, Keep: copies[0], Remove: copies[1:], Suggested: true}
		for _, item := range group.Remove {
			if convertedStem(item.Path) != convertedStem(group.Keep.Path) {
				group.Suggested = false
			}
		}
		groups = append(groups, group)
	}
	sort.SliceStable(groups, func(i, j int) bool { return groups[i].Keep.Path < groups[j].Keep.Path })
	return groups, nil
}

// convertedStem is a converted file's path without its ".converted-<id>.ext"
// ending, so two conversions of one saved original compare equal.
func convertedStem(path string) string {
	base := filepath.Base(path)
	if i := strings.LastIndex(base, ".converted-"); i > 0 {
		base = base[:i]
	}
	return filepath.Join(filepath.Dir(path), base)
}

func resolveBooruDuplicateImage(ctx context.Context, candidate booruDuplicateCandidate) (int, string, error) {
	return liveBooruDuplicateImage(ctx, manager.GetInstance().Repository, candidate.fileID, candidate.path, candidate.outputMD5)
}

// liveBooruDuplicateImage checks, inside a transaction, that a conversion's
// output is still a single-file, non-archived image with the recorded MD5.
// Filename migration may have renamed it; the file ID stays the same.
func liveBooruDuplicateImage(ctx context.Context, repository models.Repository, fileID models.FileID, path, outputMD5 string) (int, string, error) {
	if fileID <= 0 || outputMD5 == "" {
		return 0, "", nil
	}
	files, err := repository.File.Find(ctx, fileID)
	if err != nil || len(files) != 1 {
		return 0, "", err
	}
	f := files[0].Base()
	if f.ZipFileID != nil || f.Fingerprints.GetString("md5") != outputMD5 {
		return 0, "", nil
	}
	if _, statErr := os.Stat(f.Path); statErr != nil {
		return 0, "", nil
	}
	images, err := repository.Image.FindByFileID(ctx, f.ID)
	if err != nil || len(images) != 1 {
		return 0, "", err
	}
	img := images[0]
	if err := img.LoadFiles(ctx, repository.Image); err != nil {
		return 0, "", err
	}
	if fs := img.Files.List(); len(fs) != 1 || fs[0].Base().ID != f.ID {
		return 0, "", nil
	}
	return img.ID, f.Path, nil
}

func (rs booruBrowserRoutes) downloadDuplicatesDismissed() bool {
	data, err := os.ReadFile(filepath.Join(rs.configPath, booruDownloadDuplicatesStateFile))
	if err != nil || len(data) > 512 {
		return false
	}
	var state struct {
		Dismissed bool `json:"dismissed"`
	}
	return json.Unmarshal(data, &state) == nil && state.Dismissed
}

func (rs booruBrowserRoutes) downloadDuplicatesReport(ctx context.Context) (booruDuplicateReport, error) {
	report := booruDuplicateReport{Dismissed: rs.downloadDuplicatesDismissed(), Groups: []booruDuplicateGroup{}}
	records, err := conversionStore().History()
	if err != nil {
		return report, err
	}
	var groups []booruDuplicateGroup
	// One read transaction for every candidate, not one each.
	err = manager.GetInstance().Repository.WithReadTxn(ctx, func(ctx context.Context) error {
		var err error
		groups, err = groupBooruDuplicates(ctx, booruDuplicateCandidates(records), resolveBooruDuplicateImage)
		return err
	})
	if err != nil {
		return report, err
	}
	groups = verifiedBooruDuplicateGroups(groups, mediaconvert.MD5)
	if len(groups) > booruDownloadDuplicatesMaxGroups {
		groups, report.Truncated = groups[:booruDownloadDuplicatesMaxGroups], true
	}
	report.Groups = groups
	return report, nil
}

// DownloadDuplicates previews the pairs; nothing is changed.
func (rs booruBrowserRoutes) DownloadDuplicates(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	booruDownloadDuplicatesMu.Lock()
	defer booruDownloadDuplicatesMu.Unlock()
	// The report re-hashes every paired file, so ordinary browsing does not
	// pay for it once the question is dismissed. Settings asks with review=1.
	if r.URL.Query().Get("review") != "1" && rs.downloadDuplicatesDismissed() {
		writeVisualSimilarityJSON(w, booruDuplicateReport{Dismissed: true, Groups: []booruDuplicateGroup{}})
		return
	}
	report, err := rs.downloadDuplicatesReport(r.Context())
	if err != nil {
		writeBooruError(w, http.StatusInternalServerError, "duplicates", "Cannot read the conversion history.")
		return
	}
	writeVisualSimilarityJSON(w, report)
}

// repointBooruReceipts moves download receipts from a removed copy to the
// kept one, so the post stays recognised as downloaded. Only receipts for the
// same original are touched. The returned function puts them back, for when
// the copy is not removed after all.
func (rs booruBrowserRoutes) repointBooruReceipts(removedPath, keptPath string, keptID int, keptMD5, originalMD5 string) (int, func() error, error) {
	dir := filepath.Join(rs.configPath, "booru-download-history")
	previous := map[string][]byte{}
	undo := func() error {
		var errs []error
		for name, data := range previous {
			errs = append(errs, rs.writeDownloadReceipt(name, data))
		}
		return errors.Join(errs...)
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return 0, undo, nil
	}
	if err != nil {
		return 0, undo, err
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil || len(data) > 64<<10 {
			continue
		}
		var receipt booruDownloadReceipt
		if json.Unmarshal(data, &receipt) != nil || receipt.Library == nil || receipt.Library.Path != removedPath ||
			(receipt.OriginalMD5 != "" && receipt.OriginalMD5 != originalMD5) {
			continue
		}
		receipt.Library.Path = keptPath
		receipt.Library.ID = strconv.Itoa(keptID)
		receipt.Library.Converted = true
		receipt.OutputMD5 = keptMD5
		updated, err := json.Marshal(receipt)
		if err != nil {
			return count, undo, err
		}
		// Rewritten in place: the receipt keeps its name and asset hash.
		if err := rs.writeDownloadReceipt(entry.Name(), updated); err != nil {
			return count, undo, err
		}
		previous[entry.Name()] = data
		count++
	}
	return count, undo, nil
}

type booruDuplicateRemoval struct {
	group booruDuplicateGroup
	item  booruDuplicateCopy
}

// UpdateDownloadDuplicates handles "dismiss" and "remove". Remove only acts on
// image IDs that the server still finds as newer copies. For each one it
// copies the copy's tags, characters, artists, copyrights, galleries and URLs
// (and its rating, title, details and date where the kept image has none)
// onto the kept image, moves its download receipts, and deletes the copy with
// its file through Stash's normal image delete, which honours the Trash.
func (rs booruBrowserRoutes) UpdateDownloadDuplicates(w http.ResponseWriter, r *http.Request) {
	var request booruDuplicateRequest
	if !readBooruReviewJSON(w, r, &request) {
		return
	}
	booruDownloadDuplicatesMu.Lock()
	defer booruDownloadDuplicatesMu.Unlock()
	switch request.Action {
	case "dismiss":
		data, err := json.Marshal(struct {
			Dismissed bool      `json:"dismissed"`
			At        time.Time `json:"at"`
		}{true, time.Now().UTC()})
		if err == nil {
			err = writeBooruAtomic(rs.configPath, booruDownloadDuplicatesStateFile, data)
		}
		if err != nil {
			writeBooruError(w, http.StatusInternalServerError, "duplicates", "Cannot save the choice.")
			return
		}
		writeVisualSimilarityJSON(w, map[string]bool{"dismissed": true})
		return
	case "remove":
	default:
		writeBooruError(w, http.StatusBadRequest, "duplicates", "Unknown action.")
		return
	}
	if len(request.Remove) == 0 || len(request.Remove) > 1000 {
		writeBooruError(w, http.StatusBadRequest, "duplicates", "Choose between 1 and 1000 copies to remove.")
		return
	}
	// Conversions, restores and filename migration must not move files while
	// copies are checked and removed.
	// Same order as filename migration takes them.
	booruFilenameMigrationMu.Lock()
	defer booruFilenameMigrationMu.Unlock()
	conversionMutations.Lock()
	defer conversionMutations.Unlock()
	report, err := rs.downloadDuplicatesReport(r.Context())
	if err != nil {
		writeBooruError(w, http.StatusInternalServerError, "duplicates", "Cannot read the conversion history.")
		return
	}
	removable := map[int]booruDuplicateRemoval{}
	for _, group := range report.Groups {
		for _, item := range group.Remove {
			removable[item.ImageID] = booruDuplicateRemoval{group, item}
		}
	}
	results := make([]booruDuplicateMergeResult, 0, len(request.Remove))
	seen := map[int]bool{}
	for _, id := range request.Remove {
		if seen[id] {
			continue
		}
		seen[id] = true
		result := booruDuplicateMergeResult{ImageID: id}
		target, ok := removable[id]
		if !ok || target.group.Keep.ImageID == id {
			result.Error = "This image is no longer a newer copy of another download; it was not removed."
			results = append(results, result)
			continue
		}
		result.KeepImageID = target.group.Keep.ImageID
		if result.Added, result.Receipts, err = rs.removeBooruDuplicateImage(r.Context(), target.group, target.item); err != nil {
			result.Error = "Not removed: " + err.Error()
			results = append(results, result)
			continue
		}
		if err := conversionStore().Supersede(target.item.ConversionID, target.group.Keep.ConversionID); err != nil {
			// The image is gone; only the history entry and its cached
			// original are left for the cache limit to clear.
			result.Warning = "Removed, but its conversion history entry was not updated: " + err.Error()
		}
		results = append(results, result)
	}
	writeVisualSimilarityJSON(w, map[string]any{"results": results})
}

// removeBooruDuplicateImage merges the copy into the kept image and deletes
// it, in one transaction; a failure leaves both images as they were. The
// copy's download receipts move only once both files have been checked, and
// move back if it is not removed after all.
func (rs booruBrowserRoutes) removeBooruDuplicateImage(ctx context.Context, group booruDuplicateGroup, item booruDuplicateCopy) (similarityMetadataCopyCounts, int, error) {
	mgr := manager.GetInstance()
	repository := mgr.Repository
	var added similarityMetadataCopyCounts
	fileDeleter := &image.FileDeleter{
		Deleter: file.NewDeleterWithTrash(mgr.Config.GetDeleteTrashPath()),
		Paths:   mgr.Paths,
	}
	imageTrash := manager.NewImageTrash(mgr.Config)
	imageTrash.Attach(fileDeleter)
	var removed *models.Image
	receipts, undoReceipts := 0, func() error { return nil }
	err := repository.WithTxn(ctx, func(ctx context.Context) error {
		// Re-check both images inside the transaction.
		from, err := repository.Image.Find(ctx, item.ImageID)
		if err != nil {
			return err
		}
		to, err := repository.Image.Find(ctx, group.Keep.ImageID)
		if err != nil {
			return err
		}
		if from == nil || to == nil {
			return fmt.Errorf("an image of this pair no longer exists")
		}
		if err := from.LoadFiles(ctx, repository.Image); err != nil {
			return err
		}
		if fs := from.Files.List(); len(fs) != 1 || fs[0].Base().ID != item.fileID || fs[0].Base().ZipFileID != nil {
			return fmt.Errorf("the copy has other files")
		}
		// The file on disk must still be the conversion's output, byte for
		// byte, not something edited since without a rescan.
		current, err := mediaconvert.MD5(from.Files.List()[0].Base().Path)
		if err != nil || current != item.outputMD5 {
			return fmt.Errorf("the copy's file changed since it was converted")
		}
		// The same for the image that stays: never delete an intact copy in
		// favour of one that has changed.
		if err := to.LoadFiles(ctx, repository.Image); err != nil {
			return err
		}
		if fs := to.Files.List(); len(fs) != 1 || fs[0].Base().ID != group.Keep.fileID {
			return fmt.Errorf("the kept image has other files")
		}
		current, err = mediaconvert.MD5(to.Files.List()[0].Base().Path)
		if err != nil || current != group.Keep.outputMD5 {
			return fmt.Errorf("the kept file changed since it was converted")
		}
		if added, err = mergeBooruDuplicateInto(ctx, repository, from, to); err != nil {
			return err
		}
		if receipts, undoReceipts, err = rs.repointBooruReceipts(item.Path, group.Keep.Path, group.Keep.ImageID, group.Keep.outputMD5, group.OriginalMD5); err != nil {
			return fmt.Errorf("could not update its download record: %w", err)
		}
		removed = from
		return mgr.ImageService.Destroy(ctx, from, fileDeleter, true, true, false)
	})
	if err != nil {
		fileDeleter.Rollback()
		imageTrash.Finish(false)
		if undoErr := undoReceipts(); undoErr != nil {
			err = fmt.Errorf("%w; its download record now names the kept image: %w", err, undoErr)
		}
		return added, 0, err
	}
	fileDeleter.Commit()
	imageTrash.Finish(true)
	if mgr.PluginCache != nil && removed != nil {
		yes := true
		mgr.PluginCache.ExecutePostHooks(ctx, removed.ID, hook.ImageDestroyPost, plugin.ImagesDestroyInput{
			ImagesDestroyInput: models.ImagesDestroyInput{Ids: []string{strconv.Itoa(removed.ID)}, DeleteFile: &yes, DeleteGenerated: &yes},
			Checksum:           removed.Checksum,
			Path:               removed.Path,
		}, nil)
	}
	return added, receipts, nil
}

// mergeBooruDuplicateInto adds what only the copy has to the kept image.
// Both are the same post, so nothing on the kept image is replaced.
func mergeBooruDuplicateInto(ctx context.Context, repository models.Repository, from, to *models.Image) (similarityMetadataCopyCounts, error) {
	source, err := similarityMetadataSnapshotInTxn(ctx, repository, from.ID)
	if err != nil {
		return similarityMetadataCopyCounts{}, err
	}
	added, err := copySimilarityMetadataInTxn(ctx, repository, to.ID, source)
	if err != nil {
		return added, err
	}
	for _, img := range []*models.Image{from, to} {
		if err := img.LoadURLs(ctx, repository.Image); err != nil {
			return added, err
		}
		if err := img.LoadGalleryIDs(ctx, repository.Image); err != nil {
			return added, err
		}
	}
	partial := models.NewImagePartial()
	changed := false
	if urls := missingStrings(to.URLs.List(), from.URLs.List()); len(urls) > 0 {
		partial.URLs = &models.UpdateStrings{Values: urls, Mode: models.RelationshipUpdateModeAdd}
		changed = true
	}
	if galleries := missingPositiveIDs(to.GalleryIDs.List(), from.GalleryIDs.List()); len(galleries) > 0 {
		partial.GalleryIDs = &models.UpdateIDs{IDs: galleries, Mode: models.RelationshipUpdateModeAdd}
		changed = true
	}
	if to.Rating == nil && from.Rating != nil {
		partial.Rating = models.NewOptionalInt(*from.Rating)
		changed = true
	}
	if to.Title == "" && from.Title != "" {
		partial.Title = models.NewOptionalString(from.Title)
		changed = true
	}
	if to.Details == "" && from.Details != "" {
		partial.Details = models.NewOptionalString(from.Details)
		changed = true
	}
	if to.Date == nil && from.Date != nil {
		partial.Date = models.NewOptionalDate(*from.Date)
		changed = true
	}
	if from.Organized && !to.Organized {
		partial.Organized = models.NewOptionalBool(true)
		changed = true
	}
	// The same picture viewed twice is one history, not two.
	if from.OCounter > to.OCounter {
		partial.OCounter = models.NewOptionalInt(from.OCounter)
		changed = true
	}
	if to.StudioID == nil && from.StudioID != nil {
		partial.StudioID = models.NewOptionalInt(*from.StudioID)
		changed = true
	}
	if to.Photographer == "" && from.Photographer != "" {
		partial.Photographer = models.NewOptionalString(from.Photographer)
		changed = true
	}
	if to.Code == "" && from.Code != "" {
		partial.Code = models.NewOptionalString(from.Code)
		changed = true
	}
	fromFields, err := repository.Image.GetCustomFields(ctx, from.ID)
	if err != nil {
		return added, err
	}
	if len(fromFields) > 0 {
		toFields, err := repository.Image.GetCustomFields(ctx, to.ID)
		if err != nil {
			return added, err
		}
		missing := map[string]interface{}{}
		for key, value := range fromFields {
			if _, ok := toFields[key]; !ok {
				missing[key] = value
			}
		}
		if len(missing) > 0 {
			partial.CustomFields = models.CustomFieldsInput{Partial: missing}
			changed = true
		}
	}
	if changed {
		if _, err := repository.Image.UpdatePartial(ctx, to.ID, partial); err != nil {
			return added, err
		}
	}
	return added, nil
}

func missingStrings(existing, source []string) []string {
	seen := map[string]bool{}
	for _, value := range existing {
		seen[value] = true
	}
	ret := []string{}
	for _, value := range source {
		if value != "" && !seen[value] {
			seen[value] = true
			ret = append(ret, value)
		}
	}
	return ret
}

// verifiedBooruDuplicateGroups drops copies whose file bytes no longer match
// their conversion output (edited on disk without a rescan), so they are
// never offered for removal. A group whose kept file changed is dropped
// whole. Only files in groups are hashed.
func verifiedBooruDuplicateGroups(groups []booruDuplicateGroup, hash func(string) (string, error)) []booruDuplicateGroup {
	ret := groups[:0]
	for _, group := range groups {
		if current, err := hash(group.Keep.Path); err != nil || current != group.Keep.outputMD5 {
			continue
		}
		kept := group.Remove[:0]
		for _, item := range group.Remove {
			if current, err := hash(item.Path); err == nil && current == item.outputMD5 {
				kept = append(kept, item)
			}
		}
		if len(kept) > 0 {
			group.Remove = kept
			ret = append(ret, group)
		}
	}
	return ret
}
