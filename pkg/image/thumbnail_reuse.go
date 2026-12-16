package image

import "github.com/stashapp/stash/pkg/models"

// MaxReusedOriginalBytes caps the size of an original that is shown as its
// own thumbnail. A small but heavy original (for example a 600 px PNG of
// several hundred KB) still gets a generated thumbnail, so grids stay light.
const MaxReusedOriginalBytes = 256 * 1024

// ReuseOriginalAsThumbnail reports whether f is small enough to be shown as
// its own thumbnail instead of writing a resized copy to the cache. Only
// static JPEG, PNG and WebP originals qualify, because every browser can show
// them; callers must exclude animated sources. maxSize 0 turns reuse off.
func ReuseOriginalAsThumbnail(f models.File, maxSize int) bool {
	if maxSize <= 0 || f == nil {
		return false
	}
	imageFile, ok := f.(*models.ImageFile)
	if !ok {
		return false // video-backed images still need a poster frame
	}
	switch imageFile.Format {
	case "mjpeg", "jpeg", "png", formatWebP: // scan stores ffprobe codec names
	default:
		return false
	}
	if imageFile.Width <= 0 || imageFile.Height <= 0 || imageFile.Width > maxSize || imageFile.Height > maxSize {
		return false
	}
	size := imageFile.Base().Size
	return size > 0 && size <= MaxReusedOriginalBytes
}
