package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stashapp/stash/internal/manager/config"
)

func setUpscalingSwitch(t *testing.T, value interface{}) {
	t.Helper()
	c := config.InitializeEmpty()
	ui := map[string]interface{}{}
	if value != nil {
		ui[upscalingEnabledKey] = value
	}
	c.SetUIConfiguration(ui)
}

func TestUpscalingSwitchGatesNewUpscalesOnly(t *testing.T) {
	post := func(handler http.HandlerFunc, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
		return w
	}
	replace := `{"action":"replace","targets":[{"kind":"image","id":1}]}`

	for _, value := range []interface{}{nil, false, "true"} {
		setUpscalingSwitch(t, value)
		if w := post(handleImageUpscalePost, `{}`); w.Code != http.StatusForbidden {
			t.Fatalf("switch %v: upscale got %d, want 403", value, w.Code)
		}
		if w := post(handleImageUpscaleRestorePost, replace); w.Code != http.StatusForbidden {
			t.Fatalf("switch %v: replace got %d, want 403", value, w.Code)
		}
		// The restore, recover, configure and cancel actions are not gated.
	}

	setUpscalingSwitch(t, true)
	// Past the switch, the empty request fails validation instead.
	if w := post(handleImageUpscalePost, `{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("switch on: upscale got %d, want 400", w.Code)
	}
}

func TestUpscalingPreviouslyUsed(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "media-upscaling.json")
	none := func() (int, error) { return 0, nil }
	some := func() (int, error) { return 2, nil }

	saved := mediaUpscalingEnvironment
	t.Cleanup(func() { mediaUpscalingEnvironment = saved })
	mediaUpscalingEnvironment = mediaUpscalingEnvironmentState{baseline: map[string]environmentBaseline{}}

	if upscalingPreviouslyUsed(missing, none) {
		t.Fatal("fresh library reported as used")
	}
	if !upscalingPreviouslyUsed(missing, some) {
		t.Fatal("restore backups not detected")
	}
	mediaUpscalingEnvironment.baseline["STASH_WAIFU2X"] = environmentBaseline{value: "/opt/waifu2x", set: true}
	if !upscalingPreviouslyUsed(missing, none) {
		t.Fatal("environment worker path not detected")
	}
	mediaUpscalingEnvironment.baseline["STASH_WAIFU2X"] = environmentBaseline{}
	if err := os.WriteFile(missing, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if !upscalingPreviouslyUsed(missing, none) {
		t.Fatal("saved upscaler paths not detected")
	}
}
