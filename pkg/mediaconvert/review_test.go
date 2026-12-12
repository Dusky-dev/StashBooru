package mediaconvert

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSavingsThresholdBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name   string
		policy SavingsThresholds
		before int64
		after  int64
		pass   bool
	}{
		{"disabled minima still require savings", SavingsThresholds{}, 100, 99, true},
		{"larger", SavingsThresholds{}, 100, 101, false},
		{"equal", SavingsThresholds{}, 100, 100, false},
		{"zero input", SavingsThresholds{}, 0, 1, false},
		{"zero output", SavingsThresholds{}, 100, 0, false},
		{"bytes boundary", SavingsThresholds{MinimumSavedBytes: 20}, 100, 80, true},
		{"bytes below", SavingsThresholds{MinimumSavedBytes: 21}, 100, 80, false},
		{"percent boundary", SavingsThresholds{MinimumSavedPercent: 20}, 100, 80, true},
		{"percent below", SavingsThresholds{MinimumSavedPercent: 20.01}, 100, 80, false},
		{"both boundary", SavingsThresholds{20, 20}, 100, 80, true},
		{"only bytes pass", SavingsThresholds{20, 21}, 100, 80, false},
		{"only percent passes", SavingsThresholds{21, 20}, 100, 80, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.policy.Reason(tc.before, tc.after); (got == "") != tc.pass {
				t.Fatalf("eligibility=%v, reason=%q", tc.pass, got)
			}
		})
	}
}

func reviewSnapshot(t *testing.T, repo *memoryRepository) []byte {
	t.Helper()
	data, err := json.Marshal(repo.f)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func assertNoActivation(t *testing.T, s Store, repo *memoryRepository, before []byte, source string) {
	t.Helper()
	current, err := json.Marshal(repo.f)
	if err != nil || string(current) != string(before) {
		t.Fatalf("native file metadata changed: %v", err)
	}
	data, err := os.ReadFile(repo.f.Base().Path)
	if err != nil || string(data) != source {
		t.Fatalf("source changed: %v", err)
	}
	records, err := s.History()
	if err != nil || len(records) != 0 {
		t.Fatalf("estimates must not create restore/history entries: %v, %v", records, err)
	}
	backups, err := filepath.Glob(filepath.Join(s.Root, "*.original"))
	if err != nil || len(backups) > 0 {
		t.Fatalf("estimate consumed original backup: %v", backups)
	}
}

func TestSavingsGatePrecedesBackupAndCannotBeOverridden(t *testing.T) {
	for _, tc := range []struct {
		name   string
		output string
		policy SavingsThresholds
	}{
		{"larger", strings.Repeat("large", 100), SavingsThresholds{}},
		{"minimum", "compressed", SavingsThresholds{MinimumSavedBytes: 1000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, repo, client, original := fixture(t, tc.output, false)
			before := reviewSnapshot(t, repo)
			record, err := s.ConvertWithSavings(context.Background(), 12, "batch", client, Options{Format: "jxl", AllowLarger: true}, Format{Extension: "jxl"}, tc.policy)
			if err != nil || record.Status != "skipped" || record.Cached {
				t.Fatalf("compression must skip before backup: %+v, %v", record, err)
			}
			current := reviewSnapshot(t, repo)
			data, err := os.ReadFile(repo.f.Base().Path)
			if err != nil || string(data) != original || string(current) != string(before) {
				t.Fatal("skipped conversion changed source metadata")
			}
			if _, err := os.Stat(s.backup(record.ID)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("skipped conversion created a backup")
			}
			stats := Summarize([]*Record{record})
			if stats.Skipped != 1 || stats.Converted != 0 || stats.SavedBytes != 0 || stats.CacheBytes != 0 {
				t.Fatalf("skipped is not realized savings: %+v", stats)
			}
		})
	}
	// Existing upscaling activation retains its separate intentional-larger policy.
	s, _, client, _ := fixture(t, strings.Repeat("large", 100), false)
	record, err := s.Convert(context.Background(), 12, "upscale", client, Options{Format: "jxl", Upscaler: "waifu2x", AllowLarger: true}, Format{Extension: "jxl"})
	if err != nil || record.Status != "complete" {
		t.Fatalf("compression policy leaked into upscaling: %+v, %v", record, err)
	}
}

func TestZeroByteInputIsNotSampled(t *testing.T) {
	s, repo, client, _ := fixture(t, "compressed", false)
	if err := os.Truncate(repo.f.Base().Path, 0); err != nil {
		t.Fatal(err)
	}
	repo.f.Base().Size = 0
	if _, err := s.MeasureSample(context.Background(), 12, client, Options{}, Format{}, SavingsThresholds{}); err == nil || !strings.Contains(err.Error(), "zero-byte") {
		t.Fatalf("zero-byte input: %v", err)
	}
}

func TestEstimateDiscardsOutput(t *testing.T) {
	s, repo, client, original := fixture(t, "compressed", false)
	before := reviewSnapshot(t, repo)
	sample, err := s.MeasureSample(context.Background(), 12, client, Options{Format: "jxl"},
		Format{ID: "jxl", Family: "image", Extension: "jxl"}, SavingsThresholds{})
	if err != nil || sample.Status != "verified" || sample.Result.Size != 10 {
		t.Fatalf("estimate measurement: %+v, %v", sample, err)
	}
	entries, err := os.ReadDir(s.estimateDir())
	if err != nil || len(entries) != 0 {
		t.Fatalf("estimate left temporary output: %v, %v", entries, err)
	}
	assertNoActivation(t, s, repo, before, original)

	sample, err = s.MeasureSample(context.Background(), 12, client, Options{Format: "jxl"},
		Format{ID: "jxl", Family: "image", Extension: "jxl"}, SavingsThresholds{MinimumSavedBytes: 1 << 20})
	if err != nil || sample.Status != "skipped" || sample.Reason == "" {
		t.Fatalf("savings minimum must mark the sample skipped: %+v, %v", sample, err)
	}
}

func TestCancelledEstimateCleansPartialOutput(t *testing.T) {
	s, repo, _, original := fixture(t, "compressed", false)
	before := reviewSnapshot(t, repo)
	started, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		payload, _ := json.Marshal(Result{Width: 64, Height: 64, Frames: 1, Size: 10, Format: "jxl", Signature: "fixture-v1"})
		w.Header().Set("X-Stash-Conversion", base64.StdEncoding.EncodeToString(payload))
		w.Header().Set("Content-Length", "10")
		w.Header().Set("X-Stash-Content-MD5", strings.Repeat("0", 32))
		_, _ = w.Write([]byte("x"))
		w.(http.Flusher).Flush()
		close(started)
		<-release
	}))
	defer server.Close()
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { <-started; cancel() }()
	if _, err := s.MeasureSample(ctx, 12, Client{URL: server.URL}, Options{Format: "jxl"}, Format{ID: "jxl", Family: "image", Extension: "jxl"}, SavingsThresholds{}); err == nil {
		t.Fatal("cancelled estimate succeeded")
	}
	entries, err := os.ReadDir(s.estimateDir())
	if err != nil || len(entries) != 0 {
		t.Fatalf("cancelled partial output retained: %v, %v", entries, err)
	}
	assertNoActivation(t, s, repo, before, original)
}

func TestRecoverRemovesLegacyTrialsAndKeepsRestoreCache(t *testing.T) {
	s, repo, client, original := fixture(t, "compressed", false)
	record, err := s.Convert(context.Background(), 12, "batch", client, Options{Format: "jxl"}, Format{Extension: "jxl"})
	if err != nil || record.Status != "complete" || !record.Cached {
		t.Fatalf("convert: %+v, %v", record, err)
	}
	legacy := filepath.Join(s.Root, "trials", strings.Repeat("1", 32))
	if err := os.MkdirAll(legacy, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "output.jxl"), []byte("old trial"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Recover(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Root, "trials")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("saved trial outputs from earlier versions were not removed")
	}
	if err := s.Restore(context.Background(), record.ID); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(repo.f.Base().Path)
	if err != nil || string(data) != original {
		t.Fatalf("restore after removing trials: %v", err)
	}
}

func TestEstimateStratificationWeightedSavingsAndUncertainty(t *testing.T) {
	candidates := []SampleCandidate{
		{Key: "still-small", Input: "png", Size: 100}, {Key: "still-big", Input: "png", Size: 900},
		{Key: "animation", Input: "gif", Animated: true, Size: 1000}, {Key: "video", Input: "mp4", Animated: true, Size: 20 * 1024 * 1024},
	}
	sample := SelectEstimateSample(candidates, 3)
	strata := map[string]bool{}
	for _, c := range sample {
		strata[c.Stratum()] = true
	}
	if len(strata) != 3 || reflect.DeepEqual(sample, candidates[:3]) {
		t.Fatal("sample must cover formats, animation and size strata")
	}
	measurements := []EstimateMeasurement{
		{Candidate: candidates[0], OutputBytes: 50, Eligible: true},
		{Candidate: candidates[1], OutputBytes: 900}, // skipped => zero realized savings
		{Candidate: candidates[2], OutputBytes: 500, Eligible: true},
		{Candidate: candidates[3], OutputBytes: candidates[3].Size},
	}
	estimate := SummarizeEstimate(candidates, measurements)
	if !estimate.Covered || estimate.EstimatedSavedBytes != 550 || estimate.ObservedLowBytes != 500 || estimate.ObservedHighBytes != 1000 {
		t.Fatalf("weighted, eligible-only estimate: %+v", estimate)
	}
	measurements[2].Error = "unsupported animation"
	estimate = SummarizeEstimate(candidates, measurements)
	if estimate.Covered || estimate.EstimatedSavedBytes != 0 {
		t.Fatal("failed stratum projected whole-selection savings")
	}
	estimate = SummarizeEstimate(candidates, measurements[:2])
	if estimate.Covered || estimate.EstimatedSavedBytes != 0 {
		t.Fatal("uncovered strata projected whole-selection savings")
	}
}
