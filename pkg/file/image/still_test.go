package image

import (
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/models"
)

func writeStill(t *testing.T, name string, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		img.Set(x, x%h, color.RGBA{R: 200, A: 255})
	}
	path := filepath.Join(t.TempDir(), name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	switch filepath.Ext(name) {
	case ".png":
		err = png.Encode(f, img)
	default:
		err = jpeg.Encode(f, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// noProbe makes any ffprobe call fail, so a result proves the header path ran.
var noProbe = ffmpeg.NewFFProbe("/nonexistent/ffprobe")

func TestDecorateStillSkipsFFProbe(t *testing.T) {
	for _, tc := range []struct {
		name, format string
	}{
		{"a.jpg", "mjpeg"},
		{"a.JPEG", "mjpeg"},
		{"a.png", "png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeStill(t, tc.name, 64, 48)
			d := Decorator{FFProbe: noProbe}
			got, err := d.Decorate(context.Background(), &file.OsFS{}, &models.BaseFile{Path: path})
			if err != nil {
				t.Fatal(err)
			}
			imf, ok := got.(*models.ImageFile)
			if !ok {
				t.Fatalf("unexpected type %T", got)
			}
			if imf.Format != tc.format || imf.Width != 64 || imf.Height != 48 || imf.FrameCount != 1 {
				t.Fatalf("got format=%q %dx%d frames=%d", imf.Format, imf.Width, imf.Height, imf.FrameCount)
			}
		})
	}
}

func TestDecorateStillLeavesMismatchedExtensionToFFProbe(t *testing.T) {
	// PNG content with a .jpg name: the frame count was never inspected, so
	// it could be an APNG. The header path must not claim it.
	path := writeStill(t, "a.png", 8, 8)
	renamed := filepath.Join(filepath.Dir(path), "a.jpg")
	if err := os.Rename(path, renamed); err != nil {
		t.Fatal(err)
	}
	if ret := decorateStill(&file.OsFS{}, &models.BaseFile{Path: renamed}); ret != nil {
		t.Fatalf("expected nil, got %+v", ret)
	}
}

func TestDecorateStillMatchesFFProbe(t *testing.T) {
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe required")
	}
	paths := []string{writeStill(t, "b.jpg", 640, 360), writeStill(t, "b.png", 33, 17)}
	if ff, err := exec.LookPath("ffmpeg"); err == nil {
		webp := filepath.Join(t.TempDir(), "b.webp")
		if exec.Command(ff, "-v", "quiet", "-i", paths[0], webp).Run() == nil {
			paths = append(paths, webp)
		}
	}
	p := ffmpeg.NewFFProbe(probe)
	for _, path := range paths {
		want, err := p.NewVideoFile(path)
		if err != nil {
			t.Fatal(err)
		}
		got := decorateStill(&file.OsFS{}, &models.BaseFile{Path: path})
		if got == nil {
			t.Fatalf("%s: header path declined", path)
		}
		if got.Format != want.VideoCodec || got.Width != want.Width || got.Height != want.Height {
			t.Fatalf("%s: header %q %dx%d, ffprobe %q %dx%d", path, got.Format, got.Width, got.Height, want.VideoCodec, want.Width, want.Height)
		}
	}
}

func TestDecorateStillLeavesSingleFrameAPNGToFFProbe(t *testing.T) {
	path := writeStill(t, "a.png", 8, 8)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// insert an acTL chunk declaring 1 frame right after IHDR
	ihdrEnd := 8 + 8 + 13 + 4
	actl := []byte{0, 0, 0, 8, 'a', 'c', 'T', 'L', 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0}
	apng := append(append(append([]byte{}, data[:ihdrEnd]...), actl...), data[ihdrEnd:]...)
	if err := os.WriteFile(path, apng, 0o644); err != nil {
		t.Fatal(err)
	}
	if hasAPNGControl(&file.OsFS{}, path) == false {
		t.Fatal("acTL not detected")
	}
	if ret := decorateStill(&file.OsFS{}, &models.BaseFile{Path: path}); ret != nil {
		t.Fatalf("expected nil, got %+v", ret)
	}
	plain := writeStill(t, "b.png", 8, 8)
	if hasAPNGControl(&file.OsFS{}, plain) {
		t.Fatal("plain PNG reported as APNG")
	}
}
