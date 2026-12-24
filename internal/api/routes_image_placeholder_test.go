package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/assert"
)

// The Booru browser falls back to the site's preview when a downloaded file is
// gone, so it must get an error instead of the placeholder drawing.
func TestServeImagePlaceholderCanBeRefused(t *testing.T) {
	get := func(query string) int {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/image/1/thumbnail"+query, nil)
		imageRoutes{}.serveImage(w, r, &models.Image{Files: models.NewRelatedFiles(nil)}, true)
		return w.Code
	}
	assert.Equal(t, http.StatusOK, get(""))
	assert.Equal(t, http.StatusNotFound, get("?placeholder=false"))
}
