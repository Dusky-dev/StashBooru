package config

// Experimental encoding settings live in the existing persisted UI map, but
// are always validated by the server before being applied to media generation.
func experimentalQuality(settings map[string]interface{}, key string, fallback int) int {
	var quality int
	switch value := settings[key].(type) {
	case int:
		quality = value
	case int64:
		quality = int(value)
	case float64:
		quality = int(value)
	default:
		return fallback
	}
	if quality < 10 || quality > 100 {
		return fallback
	}
	return quality
}

func (i *Config) IsExperimentalImageThumbnailEnabled() bool {
	value, _ := i.GetUIConfiguration()["thumbnailImageEnabled"].(bool)
	return value
}

func (i *Config) IsExperimentalClipPreviewEnabled() bool {
	value, _ := i.GetUIConfiguration()["thumbnailVideoEnabled"].(bool)
	return value
}

func (i *Config) IsExperimentalAnimatedThumbnailEnabled() bool {
	value, _ := i.GetUIConfiguration()["thumbnailAnimatedEnabled"].(bool)
	return value
}

func (i *Config) GetAnimatedThumbnailQuality() int {
	return experimentalQuality(i.GetUIConfiguration(), "thumbnailAnimatedQuality", 70)
}

// DefaultImageThumbnailFormat is used unless the experimental thumbnail
// switch is on and selects another format. WebP thumbnails are about a third
// smaller than JPEG at the same quality and every supported browser shows them.
const DefaultImageThumbnailFormat = "webp"

// DefaultThumbnailReuseOriginalMax is the largest original, in pixels on its
// longest side, that is served as its own thumbnail instead of being copied
// into the thumbnail cache.
const DefaultThumbnailReuseOriginalMax = 640

func (i *Config) GetImageThumbnailFormat() string {
	if !i.IsExperimentalImageThumbnailEnabled() {
		return DefaultImageThumbnailFormat
	}

	value, _ := i.GetUIConfiguration()["thumbnailImageFormat"].(string)
	switch value {
	case "jpg", "webp", "jxl", "avif":
		return value
	default:
		return DefaultImageThumbnailFormat
	}
}

// GetThumbnailReuseOriginalMax returns the largest original (longest side, in
// pixels) that is shown as its own thumbnail. 0 means thumbnails are always
// generated. Only the experimental thumbnail switch can change the default.
func (i *Config) GetThumbnailReuseOriginalMax() int {
	if !i.IsExperimentalImageThumbnailEnabled() {
		return DefaultThumbnailReuseOriginalMax
	}
	value := experimentalInt(i.GetUIConfiguration(), "thumbnailImageReuseMax", DefaultThumbnailReuseOriginalMax)
	if value == 0 {
		return 0
	}
	if value < 160 || value > 1280 || value%80 != 0 {
		return DefaultThumbnailReuseOriginalMax
	}
	return value
}

func (i *Config) GetImageThumbnailQuality() int {
	if !i.IsExperimentalImageThumbnailEnabled() {
		return 70
	}
	return experimentalQuality(i.GetUIConfiguration(), "thumbnailImageQuality", 70)
}

func (i *Config) GetClipPreviewFormat() string {
	if !i.IsExperimentalClipPreviewEnabled() {
		return "webm"
	}
	value, _ := i.GetUIConfiguration()["thumbnailVideoFormat"].(string)
	if value == "mp4" {
		return "mp4"
	}
	return "webm"
}

func (i *Config) GetClipPreviewQuality() int {
	if !i.IsExperimentalClipPreviewEnabled() {
		return 75
	}
	return experimentalQuality(i.GetUIConfiguration(), "thumbnailVideoQuality", 75)
}

func experimentalResolution(settings map[string]interface{}, key string) int {
	width := experimentalInt(settings, key, 320)
	if width < 320 || width > 640 || width%80 != 0 {
		return 320
	}
	return width
}

func experimentalInt(settings map[string]interface{}, key string, fallback int) int {
	switch v := settings[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return fallback
	}
}

func (i *Config) GetExperimentalThumbnailResolution() int {
	return experimentalResolution(i.GetUIConfiguration(), "thumbnailImageResolution")
}

func (i *Config) GetExperimentalAnimatedThumbnailResolution() int {
	return experimentalResolution(i.GetUIConfiguration(), "thumbnailAnimatedResolution")
}

func (i *Config) GetExperimentalThumbnailMode() string {
	mode, _ := i.GetUIConfiguration()["thumbnailImageMode"].(string)
	if mode == "adaptive" {
		return "adaptive"
	}
	return "fixed"
}

func (i *Config) GetExperimentalThumbnailMinQuality() int {
	q := experimentalQuality(i.GetUIConfiguration(), "thumbnailImageMinQuality", 55)
	maxQ := i.GetImageThumbnailQuality()
	if q > maxQ {
		return maxQ
	}
	return q
}

func (i *Config) GetExperimentalThumbnailBudget() int {
	pct := experimentalInt(i.GetUIConfiguration(), "thumbnailImageBudget", 100)
	if pct < 50 || pct > 150 || pct%10 != 0 {
		return 100
	}
	return pct
}
