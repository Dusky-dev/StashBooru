package paths

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/logger"
)

const thumbDirDepth int = 2
const thumbDirLength int = 2 // thumbDirDepth * thumbDirLength must be smaller than the length of checksum

type generatedPaths struct {
	Screenshots        string
	Thumbnails         string
	Vtt                string
	Markers            string
	Transcodes         string
	Downloads          string
	Tmp                string
	InteractiveHeatmap string
}

func newGeneratedPaths(path string) *generatedPaths {
	gp := generatedPaths{}
	gp.Screenshots = filepath.Join(path, "screenshots")
	gp.Thumbnails = filepath.Join(path, "thumbnails")
	gp.Vtt = filepath.Join(path, "vtt")
	gp.Markers = filepath.Join(path, "markers")
	gp.Transcodes = filepath.Join(path, "transcodes")
	gp.Downloads = filepath.Join(path, "download_stage")
	gp.Tmp = filepath.Join(path, "tmp")
	gp.InteractiveHeatmap = filepath.Join(path, "interactive_heatmaps")
	return &gp
}

func (gp *generatedPaths) GetTmpPath(fileName string) string {
	return filepath.Join(gp.Tmp, fileName)
}

// TempFile creates a temporary file using os.CreateTemp.
// It is the equivalent of calling os.CreateTemp using Tmp and pattern.
func (gp *generatedPaths) TempFile(pattern string) (*os.File, error) {
	if err := gp.EnsureTmpDir(); err != nil {
		logger.Warnf("Could not ensure existence of a temporary directory: %v", err)
	}
	return os.CreateTemp(gp.Tmp, pattern)
}

func (gp *generatedPaths) EnsureTmpDir() error {
	return fsutil.EnsureDir(gp.Tmp)
}

func (gp *generatedPaths) EmptyTmpDir() error {
	return fsutil.EmptyDir(gp.Tmp)
}

func (gp *generatedPaths) RemoveTmpDir() error {
	return fsutil.RemoveDir(gp.Tmp)
}

func (gp *generatedPaths) TempDir(pattern string) (string, error) {
	if err := gp.EnsureTmpDir(); err != nil {
		logger.Warnf("Could not ensure existence of a temporary directory: %v", err)
	}
	ret, err := os.MkdirTemp(gp.Tmp, pattern)
	if err != nil {
		return "", err
	}

	if err = fsutil.EmptyDir(ret); err != nil {
		logger.Warnf("could not recursively empty dir: %v", err)
	}

	return ret, nil
}

func (gp *generatedPaths) GetThumbnailPath(checksum string, width int) string {
	fname := fmt.Sprintf("%s_%d.jpg", checksum, width)
	return filepath.Join(gp.Thumbnails, fsutil.GetIntraDir(checksum, thumbDirDepth, thumbDirLength), fname)
}

func (gp *generatedPaths) GetClipPreviewPath(checksum string, width int) string {
	fname := fmt.Sprintf("%s_%d.webm", checksum, width)
	return filepath.Join(gp.Thumbnails, fsutil.GetIntraDir(checksum, thumbDirDepth, thumbDirLength), fname)
}

// Cache keys include format and quality so switching settings never serves
// bytes with a stale extension or silently reuses a different quality.
func (gp *generatedPaths) GetThumbnailPathForEncoding(checksum string, width int, format string, quality int) string {
	if format == "jpg" && quality == 70 {
		return gp.GetThumbnailPath(checksum, width)
	}
	if format != "webp" && format != "jxl" && format != "avif" {
		format = "jpg"
	}
	fname := fmt.Sprintf("%s_%d_q%d.%s", checksum, width, quality, format)
	return filepath.Join(gp.Thumbnails, fsutil.GetIntraDir(checksum, thumbDirDepth, thumbDirLength), fname)
}

// GetNativeImageThumbnailPaths lists the native (non-experimental) image
// thumbnails an image can have, newest default first: WebP since 1.54.0, and
// the JPEG written by earlier versions or when WebP encoding failed.
func (gp *generatedPaths) GetNativeImageThumbnailPaths(checksum string, width int) []string {
	return []string{
		gp.GetThumbnailPathForEncoding(checksum, width, "webp", 70),
		gp.GetThumbnailPath(checksum, width),
	}
}

func (gp *generatedPaths) GetClipPreviewPathForEncoding(checksum string, width int, format string, quality int) string {
	if format == "webm" && quality == 75 {
		return gp.GetClipPreviewPath(checksum, width)
	}
	if format != "mp4" {
		format = "webm"
	}
	fname := fmt.Sprintf("%s_%d_q%d.%s", checksum, width, quality, format)
	return filepath.Join(gp.Thumbnails, fsutil.GetIntraDir(checksum, thumbDirDepth, thumbDirLength), fname)
}

func (gp *generatedPaths) GetAnimatedThumbnailPathForEncoding(checksum string, width int, quality int) string {
	fname := fmt.Sprintf("%s_%d_anim_q%d.webp", checksum, width, quality)
	return filepath.Join(gp.Thumbnails, fsutil.GetIntraDir(checksum, thumbDirDepth, thumbDirLength), fname)
}

// Experimental keys must never alias the native JPG/WebM cache, even when
// the user selects native-like codec/quality values. This lets "Keep old"
// restore the exact pre-experiment thumbnails by simply disabling the feature.
func (gp *generatedPaths) GetExperimentalThumbnailPath(checksum string, width int, format string, quality int) string {
	if format != "jpg" && format != "webp" && format != "jxl" && format != "avif" {
		format = "jpg"
	}
	fname := fmt.Sprintf("%s_%d_exp_q%d.%s", checksum, width, quality, format)
	return filepath.Join(gp.Thumbnails, fsutil.GetIntraDir(checksum, thumbDirDepth, thumbDirLength), fname)
}

func (gp *generatedPaths) GetExperimentalClipPreviewPath(checksum string, width int, format string, quality int) string {
	if format != "webm" && format != "mp4" {
		format = "webm"
	}
	fname := fmt.Sprintf("%s_%d_exp_q%d.%s", checksum, width, quality, format)
	return filepath.Join(gp.Thumbnails, fsutil.GetIntraDir(checksum, thumbDirDepth, thumbDirLength), fname)
}

// A profile key identifies the requested maximum resolution, format and
// adaptive limits, not the per-image output choice. The actual encoded image
// may be smaller or use a different quality when adaptive mode is enabled.
func (gp *generatedPaths) GetExperimentalThumbnailProfilePath(checksum string, width int, format string, quality int, mode string, minimum int, budget int) string {
	if mode != "adaptive" {
		return gp.GetExperimentalThumbnailPath(checksum, width, format, quality)
	}
	if format != "jpg" && format != "webp" && format != "jxl" && format != "avif" {
		format = "jpg"
	}
	fname := fmt.Sprintf("%s_%d_exp_aq%d_m%d_b%d.%s", checksum, width, quality, minimum, budget, format)
	return filepath.Join(gp.Thumbnails, fsutil.GetIntraDir(checksum, thumbDirDepth, thumbDirLength), fname)
}
