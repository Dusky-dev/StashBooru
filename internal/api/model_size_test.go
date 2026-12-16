package api

import (
	"net/http/httptest"
	"testing"
)

func TestParseModelSize(t *testing.T) {
	for query, want := range map[string]string{"": modelSizeFull, "?size=full": modelSizeFull, "?size=half": modelSizeHalf} {
		got, err := parseModelSize(httptest.NewRequest("POST", "/image/visual-similarity/download"+query, nil))
		if err != nil || got != want {
			t.Errorf("parseModelSize(%q) = %q, %v; want %q", query, got, err, want)
		}
	}
	if _, err := parseModelSize(httptest.NewRequest("POST", "/image/visual-similarity/download?size=tiny", nil)); err == nil {
		t.Error("parseModelSize accepted an unknown size")
	}
}
