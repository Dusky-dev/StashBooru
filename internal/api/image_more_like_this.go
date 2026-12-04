package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/sqlite"
)

const (
	defaultMoreLikeThisLimit = 12
	maxMoreLikeThisLimit     = 48
)

// moreLikeThisResponse lists the nearest indexed images, closest first, without
// the reference itself. Indexed is false when the reference has no embedding.
type moreLikeThisResponse struct {
	Indexed bool  `json:"indexed"`
	IDs     []int `json:"ids"`
}

func moreLikeThisLimit(r *http.Request) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("limit"))
	if raw == "" {
		return defaultMoreLikeThisLimit, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || value > maxMoreLikeThisLimit {
		return 0, fmt.Errorf("more like this limit must be between 1 and %d", maxMoreLikeThisLimit)
	}
	return value, nil
}

// ImageMoreLikeThis returns a bounded set of visually similar images. It only
// reads the existing embedding index: it never indexes or downloads a model.
func (rs imageRoutes) ImageMoreLikeThis(w http.ResponseWriter, r *http.Request) {
	limit, err := moreLikeThisLimit(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	image := r.Context().Value(imageKey).(*models.Image)
	response := moreLikeThisResponse{Indexed: true, IDs: []int{}}
	if err := manager.GetInstance().Repository.WithReadTxn(r.Context(), func(ctx context.Context) error {
		matches, findErr := sqlite.VisualEmbeddings.FindSimilarImages(ctx, image.ID, limit)
		if findErr != nil {
			return findErr
		}
		for _, match := range matches {
			response.IDs = append(response.IDs, match.ID)
		}
		return nil
	}); err != nil {
		if errors.Is(err, sqlite.ErrVisualSimilarityNoEmbedding) {
			writeVisualSimilarityJSON(w, moreLikeThisResponse{Indexed: false, IDs: []int{}})
			return
		}
		http.Error(w, fmt.Sprintf("finding similar images: %v", err), http.StatusInternalServerError)
		return
	}
	writeVisualSimilarityJSON(w, response)
}
