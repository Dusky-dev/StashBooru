package config

import "testing"

func TestExperimentalQualityFallbackAndBounds(t *testing.T) {
	for _, tc := range []struct {
		value interface{}
		want  int
	}{
		{nil, 70}, {"garbage", 70}, {float64(-1), 70},
		{float64(101), 70}, {float64(35), 35}, {95, 95},
	} {
		got := experimentalQuality(map[string]interface{}{"thumbnailImageQuality": tc.value}, "thumbnailImageQuality", 70)
		if got != tc.want {
			t.Errorf("quality(%v) = %d; want %d", tc.value, got, tc.want)
		}
	}
}

func TestImageThumbnailDefaultsAndOverrides(t *testing.T) {
	c := InitializeEmpty()
	if got := c.GetImageThumbnailFormat(); got != "webp" {
		t.Fatalf("default format = %q; want webp", got)
	}
	if got := c.GetThumbnailReuseOriginalMax(); got != 640 {
		t.Fatalf("default reuse max = %d; want 640", got)
	}

	// Overrides are ignored until the experimental switch is on.
	c.SetUIConfiguration(map[string]interface{}{
		"thumbnailImageFormat":   "jpg",
		"thumbnailImageReuseMax": float64(0),
	})
	if got := c.GetImageThumbnailFormat(); got != "webp" {
		t.Fatalf("format with switch off = %q; want webp", got)
	}
	if got := c.GetThumbnailReuseOriginalMax(); got != 640 {
		t.Fatalf("reuse max with switch off = %d; want 640", got)
	}

	for _, tc := range []struct {
		value interface{}
		want  int
	}{
		{float64(0), 0}, {float64(320), 320}, {float64(1280), 1280},
		{float64(100), 640}, {float64(330), 640}, {float64(4000), 640}, {"x", 640}, {nil, 640},
	} {
		c.SetUIConfiguration(map[string]interface{}{
			"thumbnailImageEnabled":  true,
			"thumbnailImageFormat":   "jpg",
			"thumbnailImageReuseMax": tc.value,
		})
		if got := c.GetImageThumbnailFormat(); got != "jpg" {
			t.Fatalf("format with switch on = %q; want jpg", got)
		}
		if got := c.GetThumbnailReuseOriginalMax(); got != tc.want {
			t.Errorf("reuse max(%v) = %d; want %d", tc.value, got, tc.want)
		}
	}

	c.SetUIConfiguration(map[string]interface{}{"thumbnailImageEnabled": true})
	if got := c.GetImageThumbnailFormat(); got != "webp" {
		t.Fatalf("format with switch on and none chosen = %q; want webp", got)
	}
}
