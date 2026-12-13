package image

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/stashapp/stash/pkg/animation"
	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/file/video"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	_ "golang.org/x/image/webp"
)

var ErrUnsupportedAVIFInZip = errors.New("AVIF images in zip files is unsupported")

// Decorator adds image specific fields to a File.
type Decorator struct {
	FFProbe *ffmpeg.FFProbe
}

func (d *Decorator) Decorate(ctx context.Context, fs models.FS, f models.File) (models.File, error) {
	base := f.Base()
	probePath := ""
	if d.FFProbe != nil {
		probePath = d.FFProbe.Path()
	}
	base.FrameCount = 0
	animationFrameRate := 0.0
	count, inspectErr := animation.Count(ctx, fs, base.Path, probePath)
	if inspectErr != nil {
		logger.Warnf("Could not inspect animation frames for %q: %v", base.Path, inspectErr)
	} else {
		base.FrameCount = count
		if count > 1 {
			animationFrameRate, inspectErr = animation.FrameRate(ctx, fs, base.Path, count)
			if inspectErr != nil {
				logger.Warnf("Could not inspect animation frame rate for %q: %v", base.Path, inspectErr)
			}
		}
	}

	// ignore clips in non-OsFS filesystems as ffprobe cannot read them
	// TODO - copy to temp file if not an OsFS
	if _, isOs := fs.(*file.OsFS); !isOs {
		ext := strings.ToLower(filepath.Ext(base.Path))

		// AVIF images inside zip files are not supported
		if ext == ".avif" {
			return nil, fmt.Errorf("%w: %s", ErrUnsupportedAVIFInZip, base.Path)
		}

		// Go cannot decode JXL from a stream, so extract to a temp file and probe by path
		if ext == ".jxl" {
			return d.decorateViaTempFile(fs, f, animationFrameRate)
		}

		logger.Debugf("assuming ImageFile for non-OsFS file %q", base.Path)
		return decorateFallback(fs, f, animationFrameRate)
	}

	// Still JPEG, PNG and WebP files don't need ffprobe: their headers give
	// the same format and dimensions, without spawning a process per image.
	if inspectErr == nil && base.FrameCount == 1 {
		if ret := decorateStill(fs, base); ret != nil {
			return ret, nil
		}
	}

	probe, err := d.FFProbe.NewVideoFile(base.Path)
	if err != nil {
		logger.Warnf("File %q could not be read with ffprobe: %s, assuming ImageFile", base.Path, err)
		return decorateFallback(fs, f, animationFrameRate)
	}

	// Fallback to catch non-animated avif images that FFProbe detects as video files
	if probe.Bitrate == 0 && probe.VideoCodec == "av1" {
		return &models.ImageFile{
			BaseFile:  base,
			Format:    "avif",
			Width:     probe.Width,
			Height:    probe.Height,
			FrameRate: animationFrameRate,
		}, nil
	}

	isClip := true
	// This list is derived from ffmpegImageThumbnail in pkg/image/thumbnail. If one gets updated, the other should be as well
	for _, item := range []string{"png", "mjpeg", "webp", "bmp", "jpegxl"} {
		if item == probe.VideoCodec {
			isClip = false
		}
	}
	if isClip {
		videoFileDecorator := video.Decorator{FFProbe: d.FFProbe}
		decorated, err := videoFileDecorator.Decorate(ctx, fs, f)
		if vf, ok := decorated.(*models.VideoFile); err == nil && ok && animationFrameRate > 0 {
			// GIF/APNG can be represented as video-backed images. Keep their
			// timing consistent with other animations, including the final hold.
			vf.FrameRate = animationFrameRate
			vf.Duration = float64(base.FrameCount) / animationFrameRate
		}
		return decorated, err
	}

	ret := &models.ImageFile{
		BaseFile:  base,
		Format:    probe.VideoCodec,
		Width:     probe.Width,
		Height:    probe.Height,
		FrameRate: animationFrameRate,
	}

	// FFprobe has a known bug where it returns 0x0 dimensions for some animated WebP files
	// Fall back to image.DecodeConfig in this case.
	// See: https://trac.ffmpeg.org/ticket/4907
	if ret.Width == 0 || ret.Height == 0 {
		logger.Warnf("FFprobe returned invalid dimensions (%dx%d) for %q, trying fallback decoder", ret.Width, ret.Height, base.Path)
		c, format, err := decodeConfig(fs, base.Path)
		if err != nil {
			logger.Warnf("Fallback decoder failed for %q: %s. Proceeding with original FFprobe result", base.Path, err)
		} else {
			ret.Width = c.Width
			ret.Height = c.Height
			// Update format if it differs (fallback decoder may be more accurate)
			if format != "" && format != ret.Format {
				logger.Debugf("Updating format from %q to %q for %q", ret.Format, format, base.Path)
				ret.Format = format
			}
		}
	}

	adjustForOrientation(fs, base.Path, ret)

	return ret, nil
}

func decodeConfig(fs models.FS, path string) (config image.Config, format string, err error) {
	r, err := fs.Open(path)
	if err != nil {
		err = fmt.Errorf("reading image file %q: %w", path, err)
		return
	}
	defer r.Close()

	config, format, err = image.DecodeConfig(r)
	if err != nil {
		err = fmt.Errorf("decoding image file %q: %w", path, err)
		return
	}
	return
}

// stillFormats maps Go image formats to the codec names ffprobe reports for
// them, keyed by the file extensions animation.Count inspects for frames.
// Formats missing here (GIF, AVIF, JXL, HEIC, BMP...) still go to ffprobe.
var stillFormats = map[string]struct {
	codec      string
	extensions []string
}{
	"jpeg": {codec: "mjpeg", extensions: []string{".jpg", ".jpeg", ".jfif", ".jpe"}},
	"png":  {codec: "png", extensions: []string{".png", ".apng"}},
	"webp": {codec: "webp", extensions: []string{".webp"}},
}

// decorateStill reads the format and dimensions of a single-frame image from
// its header. It returns nil when ffprobe should decide instead: the header
// can't be decoded, the format isn't one Go reads, or the extension doesn't
// match the content, in which case the frame count wasn't inspected.
func decorateStill(fs models.FS, base *models.BaseFile) *models.ImageFile {
	ext := strings.ToLower(filepath.Ext(base.Path))
	c, format, err := decodeConfig(fs, base.Path)
	if err != nil || c.Width <= 0 || c.Height <= 0 {
		return nil
	}
	still, ok := stillFormats[format]
	if !ok || !slices.Contains(still.extensions, ext) {
		return nil
	}
	// ffprobe reads any PNG with an animation control chunk as APNG, even
	// one that declares a single frame. Leave those to it for the same result.
	if format == "png" && hasAPNGControl(fs, base.Path) {
		return nil
	}

	ret := &models.ImageFile{
		BaseFile: base,
		Format:   still.codec,
		Width:    c.Width,
		Height:   c.Height,
	}
	adjustForOrientation(fs, base.Path, ret)
	return ret
}

// hasAPNGControl reports whether a PNG has an acTL chunk before its image
// data. It also returns true when the chunks can't be read, to stay cautious.
func hasAPNGControl(fs models.FS, path string) bool {
	r, err := fs.Open(path)
	if err != nil {
		return true
	}
	defer r.Close()
	br := bufio.NewReader(r)
	if _, err := br.Discard(8); err != nil {
		return true
	}
	var header [8]byte
	for {
		if _, err := io.ReadFull(br, header[:]); err != nil {
			return true
		}
		switch string(header[4:]) {
		case "acTL":
			return true
		case "IDAT":
			return false
		}
		// skip the chunk data and its CRC
		if _, err := br.Discard(int(binary.BigEndian.Uint32(header[:4])) + 4); err != nil {
			return true
		}
	}
}

func decorateFallback(fs models.FS, f models.File, frameRate float64) (models.File, error) {
	base := f.Base()
	path := base.Path

	c, format, err := decodeConfig(fs, path)
	if err != nil {
		return f, err
	}

	ret := &models.ImageFile{
		BaseFile:  base,
		Format:    format,
		Width:     c.Width,
		Height:    c.Height,
		FrameRate: frameRate,
	}

	adjustForOrientation(fs, path, ret)

	return ret, nil
}

// decorateViaTempFile extracts a non-OsFS file (e.g. inside a zip) to a temp file so ffprobe can read it by path, for formats like JXL that ffprobe reads but Go cannot decode from a stream.
func (d *Decorator) decorateViaTempFile(fs models.FS, f models.File, frameRate float64) (models.File, error) {
	base := f.Base()

	r, err := fs.Open(base.Path)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	// preserve the extension so ffprobe can detect the format
	tmp, err := os.CreateTemp("", "stash-image-*"+filepath.Ext(base.Path))
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())

	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		return nil, err
	}
	tmp.Close()

	probe, err := d.FFProbe.NewVideoFile(tmp.Name())
	if err != nil {
		return nil, err
	}

	ret := &models.ImageFile{
		BaseFile:  base,
		Format:    probe.VideoCodec,
		Width:     probe.Width,
		Height:    probe.Height,
		FrameRate: frameRate,
	}

	adjustForOrientation(fs, base.Path, ret)

	return ret, nil
}

func (d *Decorator) IsMissingMetadata(ctx context.Context, fs models.FS, f models.File) bool {
	if f.Base().FrameCount == 0 {
		return true
	}
	const (
		unsetString = "unset"
		unsetNumber = -1
	)

	imf, isImage := f.(*models.ImageFile)
	vf, isVideo := f.(*models.VideoFile)

	switch {
	case isImage:
		return imf.Format == unsetString || imf.Width == unsetNumber || imf.Height == unsetNumber || (imf.FrameCount > 1 && imf.FrameRate <= 0)
	case isVideo:
		videoFileDecorator := video.Decorator{FFProbe: d.FFProbe}
		return videoFileDecorator.IsMissingMetadata(ctx, fs, vf)
	default:
		return true
	}
}
