package image

import (
	"testing"

	"github.com/stashapp/stash/pkg/models"
)

func TestReuseOriginalAsThumbnail(t *testing.T) {
	file := func(format string, w, h int, size int64) models.File {
		return &models.ImageFile{
			BaseFile: &models.BaseFile{Size: size},
			Format:   format,
			Width:    w,
			Height:   h,
		}
	}
	for _, tc := range []struct {
		name string
		f    models.File
		max  int
		want bool
	}{
		{"small jpeg", file("mjpeg", 640, 480, 100_000), 640, true},
		{"small jpeg (Go name)", file("jpeg", 640, 480, 100_000), 640, true},
		{"apng", file("apng", 100, 100, 1_000), 640, false},
		{"small png", file("png", 300, 300, 50_000), 640, true},
		{"small webp", file("webp", 640, 640, 256*1024), 640, true},
		{"too wide", file("jpeg", 641, 100, 50_000), 640, false},
		{"too tall", file("jpeg", 100, 641, 50_000), 640, false},
		{"too heavy", file("png", 600, 600, 256*1024+1), 640, false},
		{"gif", file("gif", 100, 100, 1_000), 640, false},
		{"jxl", file("jxl", 100, 100, 1_000), 640, false},
		{"unknown size", file("jpeg", 100, 100, 0), 640, false},
		{"reuse off", file("jpeg", 100, 100, 1_000), 0, false},
		{"larger override", file("jpeg", 1000, 800, 200_000), 1280, true},
		{"video", &models.VideoFile{BaseFile: &models.BaseFile{Size: 1_000}, Width: 100, Height: 100}, 640, false},
		{"nil", nil, 640, false},
	} {
		if got := ReuseOriginalAsThumbnail(tc.f, tc.max); got != tc.want {
			t.Errorf("%s: got %v; want %v", tc.name, got, tc.want)
		}
	}
}
