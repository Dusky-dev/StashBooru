package mediaconvert

import (
	"context"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stashapp/stash/pkg/models"
)

// fakeDJXL installs a djxl that writes the bytes of file rebuilt to its output.
func fakeDJXL(t *testing.T, rebuilt string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake djxl is a shell script")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "djxl")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncat \"$FAKE_DJXL_OUTPUT\" > \"$2\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_DJXL_OUTPUT", rebuilt)
	old := djxlCommand
	djxlCommand = script
	t.Cleanup(func() { djxlCommand = old })
}

// jpegFixture is fixture() with a JPEG source.
// jpegOriginal is a JPEG fixture's bytes and a copy of them outside the library.
type jpegOriginal struct {
	contents, copyPath string
}

func jpegFixture(t *testing.T) (Store, *memoryRepository, Client, jpegOriginal) {
	t.Helper()
	s, repo, client, original := fixture(t, "compressed", false)
	png := repo.f.Base().Path
	jpg := filepath.Join(filepath.Dir(png), "source.jpg")
	if err := os.Rename(png, jpg); err != nil {
		t.Fatal(err)
	}
	repo.f.Base().Path, repo.f.Base().Basename = jpg, "source.jpg"
	copyOfOriginal := filepath.Join(t.TempDir(), "original.jpg")
	if err := os.WriteFile(copyOfOriginal, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	return s, repo, client, jpegOriginal{contents: original, copyPath: copyOfOriginal}
}

func TestLosslessJPEGConversionKeepsNoCachedOriginal(t *testing.T) {
	s, repo, client, orig := jpegFixture(t)
	original := orig.contents
	fakeDJXL(t, orig.copyPath)
	sourcePath := repo.f.Base().Path

	r := convertFixture(t, s, client)
	if r.Status != "complete" || !r.Cached || !r.ReconstructJPEG {
		t.Fatalf("unexpected conversion: %+v", r)
	}
	if _, err := os.Stat(s.backup(r.ID)); !os.IsNotExist(err) {
		t.Fatal("rebuildable original should not be kept in the restore cache")
	}
	history, _ := s.History()
	if got := Summarize(history).CacheBytes; got != 0 {
		t.Fatalf("CacheBytes = %d, want 0", got)
	}
	if used, _ := s.RestoreCacheBytes(); used != 0 {
		t.Fatalf("RestoreCacheBytes = %d, want 0", used)
	}

	// A zero cache limit must not forget that the original can be rebuilt.
	if err := s.Configure(Config{CacheLimitBytes: 0, FormatDefaults: DefaultFormatDefaults()}); err != nil {
		t.Fatal(err)
	}
	if err := s.Trim(); err != nil {
		t.Fatal(err)
	}
	if err := s.TrimVersions(); err != nil {
		t.Fatal(err)
	}
	if r, _ = s.Record(r.ID); !r.Cached {
		t.Fatal("trimming dropped a rebuildable original")
	}

	if err := s.Configure(Config{CacheLimitBytes: 1 << 30, FormatDefaults: DefaultFormatDefaults()}); err != nil {
		t.Fatal(err)
	}
	if err := s.ToggleRestore(context.Background(), r.ID); err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(sourcePath)
	if err != nil || string(actual) != original || repo.f.Base().Path != sourcePath {
		t.Fatal("original not rebuilt in place")
	}

	// Converting back again drops the cached original once more.
	if err := s.ToggleRestore(context.Background(), r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.backup(r.ID)); !os.IsNotExist(err) {
		t.Fatal("original copy left in the cache after re-applying the conversion")
	}
	steps, err := s.RestoreCachedOriginal(context.Background(), 12)
	if err != nil || steps != 1 || repo.f.Base().Path != sourcePath {
		t.Fatalf("RestoreCachedOriginal: %d %v", steps, err)
	}
}

func TestMismatchedRebuildKeepsCachedOriginal(t *testing.T) {
	s, _, client, _ := jpegFixture(t)
	wrong := filepath.Join(t.TempDir(), "wrong.jpg")
	if err := os.WriteFile(wrong, []byte("not the original"), 0600); err != nil {
		t.Fatal(err)
	}
	fakeDJXL(t, wrong)

	r := convertFixture(t, s, client)
	if r.ReconstructJPEG || !r.Cached {
		t.Fatalf("lossy output marked rebuildable: %+v", r)
	}
	if !matches(s.backup(r.ID), r.Before.File().Base().Fingerprints.GetString("md5")) {
		t.Fatal("original must stay in the restore cache")
	}
}

func TestRestoreWithoutDJXLFailsSafely(t *testing.T) {
	s, repo, client, orig := jpegFixture(t)
	fakeDJXL(t, orig.copyPath)
	r := convertFixture(t, s, client)
	convertedPath := repo.f.Base().Path

	djxlCommand = filepath.Join(t.TempDir(), "missing-djxl")
	if err := s.ToggleRestore(context.Background(), r.ID); err == nil {
		t.Fatal("restore succeeded without djxl")
	}
	if repo.f.Base().Path != convertedPath || !matches(convertedPath, r.After.File().Base().Fingerprints.GetString("md5")) {
		t.Fatal("failed restore changed the active file")
	}
}

func TestPNGConversionNeverTriesRebuild(t *testing.T) {
	s, _, client, _ := fixture(t, "compressed", false)
	fakeDJXL(t, "/nonexistent")
	if r := convertFixture(t, s, client); r.ReconstructJPEG {
		t.Fatal("PNG source marked rebuildable")
	}
}

func TestReconstructJPEGWithRealTools(t *testing.T) {
	if _, err := exec.LookPath("cjxl"); err != nil {
		t.Skip("cjxl not installed")
	}
	if _, err := exec.LookPath("djxl"); err != nil {
		t.Skip("djxl not installed")
	}
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for i := range img.Pix {
		img.Pix[i] = byte(i * 7)
	}
	src := filepath.Join(dir, "in.jpg")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	f.Close()
	sum, _ := MD5(src)

	lossless := filepath.Join(dir, "lossless.jxl")
	lossy := filepath.Join(dir, "lossy.jxl")
	for out, args := range map[string][]string{lossless: {"-d", "0"}, lossy: {"-d", "1", "--lossless_jpeg=0"}} {
		if b, err := exec.Command("cjxl", append([]string{src, out}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("cjxl: %v %s", err, b)
		}
	}
	file := &models.ImageFile{BaseFile: &models.BaseFile{Path: src}}
	if !canReconstructOriginal(context.Background(), file, lossless, dir, sum) {
		t.Error("lossless JPEG recompression did not rebuild the original")
	}
	if canReconstructOriginal(context.Background(), file, lossy, dir, sum) {
		t.Error("lossy JXL reported as rebuildable")
	}
}
