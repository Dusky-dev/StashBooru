package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stashapp/stash/pkg/mediaconvert"
	"github.com/stashapp/stash/pkg/models"
)

func duplicateRecord(id, batch, status, originalMD5, output string, fileID models.FileID, at time.Time) *mediaconvert.Record {
	before := &models.ImageFile{BaseFile: &models.BaseFile{ID: fileID, Path: strings.SplitN(output, ".converted-", 2)[0] + ".png"}}
	before.SetFingerprint(models.Fingerprint{Type: "md5", Fingerprint: originalMD5})
	after := &models.ImageFile{BaseFile: &models.BaseFile{ID: fileID, Path: output}}
	after.SetFingerprint(models.Fingerprint{Type: "md5", Fingerprint: "out-" + id})
	return &mediaconvert.Record{ID: id, Batch: batch, Status: status, CreatedAt: at, Before: mediaconvert.Snapshot{Image: before}, After: mediaconvert.Snapshot{Image: after}}
}

func TestBooruDownloadDuplicateGroups(t *testing.T) {
	instance := strings.Repeat("a", 64)
	other := strings.Repeat("b", 64)
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	records := []*mediaconvert.Record{
		// The bug: one post saved and converted twice.
		duplicateRecord("old", "booru-"+instance+"-a1", "complete", "md5-1", "/lib/post.converted-36ffd146.jxl", 1, day),
		duplicateRecord("new", "booru-"+instance+"-a1", "complete", "md5-1", "/lib/post.converted-2eb18486.jxl", 2, day.AddDate(0, 0, 20)),
		// Restore then convert again: the same image twice is one copy.
		duplicateRecord("again", "booru-"+instance+"-a1", "complete", "md5-1", "/lib/post.converted-99999999.jxl", 1, day.AddDate(0, 0, 25)),
		// Same file from another post, under another name.
		duplicateRecord("repost1", "booru-"+instance+"-a2", "complete", "md5-2", "/lib/first.converted-11111111.jxl", 3, day),
		duplicateRecord("repost2", "booru-"+instance+"-a3", "complete", "md5-2", "/lib/showcase.converted-22222222.jxl", 4, day.AddDate(0, 0, 1)),
		// Different site, manual conversion, restored record: never grouped.
		duplicateRecord("site", "booru-"+other+"-a1", "complete", "md5-1", "/lib/x.converted-33333333.jxl", 5, day),
		duplicateRecord("manual", "manual-batch", "complete", "md5-1", "/lib/y.converted-44444444.jxl", 6, day),
		duplicateRecord("restored", "booru-"+instance+"-a1", "restored", "md5-1", "/lib/z.converted-55555555.jxl", 7, day),
	}
	candidates := booruDuplicateCandidates(records)
	if len(candidates) != 6 {
		t.Fatalf("got %d candidates", len(candidates))
	}
	imageByFile := map[models.FileID]int{1: 10, 2: 20, 3: 30, 4: 40, 5: 50}
	resolve := func(_ context.Context, c booruDuplicateCandidate) (int, string, error) {
		return imageByFile[c.fileID], c.path, nil
	}
	groups, err := groupBooruDuplicates(context.Background(), candidates, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 {
		t.Fatalf("got %d groups: %+v", len(groups), groups)
	}
	byKeep := map[int]booruDuplicateGroup{}
	for _, g := range groups {
		byKeep[g.Keep.ImageID] = g
	}
	bug := byKeep[10]
	if len(bug.Remove) != 1 || bug.Remove[0].ImageID != 20 || !bug.Suggested || bug.Keep.ConversionID != "old" {
		t.Fatalf("re-download pair wrong: %+v", bug)
	}
	repost := byKeep[30]
	if len(repost.Remove) != 1 || repost.Remove[0].ImageID != 40 || repost.Suggested {
		t.Fatalf("repost pair wrong: %+v", repost)
	}
	// An image that is gone (resolver returns 0) leaves no pair.
	delete(imageByFile, 2)
	groups, _ = groupBooruDuplicates(context.Background(), candidates, resolve)
	for _, g := range groups {
		if g.Keep.ImageID == 10 {
			t.Fatal("pair kept after its copy was deleted")
		}
	}
}

func TestBooruBatchInstance(t *testing.T) {
	instance := strings.Repeat("c", 64)
	for batch, want := range map[string]string{
		"booru-" + instance + "-a123": instance,
		"booru-short-a1":              "",
		"manual":                      "",
		"booru-" + instance:           "",
	} {
		if got := booruBatchInstance(batch); got != want {
			t.Errorf("%s: %q", batch, got)
		}
	}
	if convertedStem("/lib/a.b.converted-12345678.jxl") != convertedStem("/lib/a.b.converted-87654321.jxl") ||
		convertedStem("/lib/a.converted-12345678.jxl") == convertedStem("/lib/b.converted-12345678.jxl") {
		t.Fatal("converted stem")
	}
}

func TestBooruDuplicateReceiptsMoveToKeptCopy(t *testing.T) {
	root := t.TempDir()
	rs := booruBrowserRoutes{configPath: t.TempDir()}
	kept := filepath.Join(root, "post.converted-36ffd146.jxl")
	removed := filepath.Join(root, "post.converted-2eb18486.jxl")
	if err := os.WriteFile(kept, []byte("kept"), 0600); err != nil {
		t.Fatal(err)
	}
	keptMD5, _ := mediaconvert.MD5(kept)
	dir := filepath.Join(rs.configPath, "booru-download-history")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, receipt booruDownloadReceipt) {
		data, err := json.Marshal(receipt)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.json", booruDownloadReceipt{AssetHash: "h", OriginalMD5: "md5-1", OutputMD5: "x", Library: &booruLibraryResult{Path: removed, Converted: true}})
	write("b.json", booruDownloadReceipt{OriginalMD5: "md5-other", Library: &booruLibraryResult{Path: removed}})
	write("c.json", booruDownloadReceipt{OriginalMD5: "md5-1", Library: &booruLibraryResult{Path: kept}})
	before, _ := os.ReadFile(filepath.Join(dir, "a.json"))
	count, undo, err := rs.repointBooruReceipts(removed, kept, 7, keptMD5, "md5-1")
	if err != nil || count != 1 {
		t.Fatal(count, err)
	}
	var got booruDownloadReceipt
	data, _ := os.ReadFile(filepath.Join(dir, "a.json"))
	if json.Unmarshal(data, &got) != nil || got.Library.Path != kept || got.Library.ID != "7" || got.OutputMD5 != keptMD5 || got.AssetHash != "h" {
		t.Fatalf("receipt not moved: %+v", got)
	}
	data, _ = os.ReadFile(filepath.Join(dir, "b.json"))
	if json.Unmarshal(data, &got) != nil || got.Library.Path != removed {
		t.Fatal("receipt for another original changed")
	}
	// A removal that fails afterwards puts the receipt back as it was.
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if data, _ = os.ReadFile(filepath.Join(dir, "a.json")); string(data) != string(before) {
		t.Fatalf("receipt not restored: %s", data)
	}
}

// A dismissed question must not cost a library scan on every Booru visit.
// The report itself needs a manager, which this test does not set up.
func TestBooruDuplicatesDismissedSkipsReport(t *testing.T) {
	rs := booruBrowserRoutes{configPath: t.TempDir()}
	if err := os.WriteFile(filepath.Join(rs.configPath, booruDownloadDuplicatesStateFile), []byte(`{"dismissed":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	rs.DownloadDuplicates(w, httptest.NewRequest("GET", "/booru-browser/download-duplicates", nil))
	var report booruDuplicateReport
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &report) != nil || !report.Dismissed || len(report.Groups) != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestMergeMissingStrings(t *testing.T) {
	got := missingStrings([]string{"a", "b"}, []string{"b", "c", "", "c"})
	if len(got) != 1 || got[0] != "c" {
		t.Fatal(got)
	}
}

func TestBooruDuplicateGroupsSkipChangedFiles(t *testing.T) {
	kept := func(id int, path string) booruDuplicateCopy {
		return booruDuplicateCopy{ImageID: id, Path: path, outputMD5: "k"}
	}
	groups := []booruDuplicateGroup{
		{Keep: kept(1, "/k1"), Remove: []booruDuplicateCopy{{ImageID: 2, Path: "/a", outputMD5: "x"}}},
		{Keep: kept(3, "/k2"), Remove: []booruDuplicateCopy{{ImageID: 4, Path: "/b", outputMD5: "y"}, {ImageID: 5, Path: "/c", outputMD5: "z"}}},
		// The kept file changed: its intact copy must not be offered.
		{Keep: kept(6, "/k3"), Remove: []booruDuplicateCopy{{ImageID: 7, Path: "/b", outputMD5: "y"}}},
	}
	disk := map[string]string{"/k1": "k", "/k2": "k", "/k3": "edited", "/a": "edited", "/b": "y", "/c": "z"}
	got := verifiedBooruDuplicateGroups(groups, func(path string) (string, error) { return disk[path], nil })
	if len(got) != 1 || got[0].Keep.ImageID != 3 || len(got[0].Remove) != 2 {
		t.Fatalf("%+v", got)
	}
}
