package api

import (
	"context"
	"net/http"
	"time"

	"github.com/stashapp/stash/pkg/camietagger"
)

const maxCamieApplyTags = 500

type camieStatusResponse struct {
	Installed      bool   `json:"installed"`
	Loaded         bool   `json:"loaded"`
	WorkerOK       bool   `json:"workerOK"`
	WorkerError    string `json:"workerError,omitempty"`
	Backend        string `json:"backend"`
	RemoteURL      string `json:"remoteURL,omitempty"`
	ModelExists    bool   `json:"modelExists"`
	MetadataExists bool   `json:"metadataExists"`
	ModelPath      string `json:"modelPath,omitempty"`
	ModelSize      string `json:"modelSize,omitempty"`
	MetadataPath   string `json:"metadataPath,omitempty"`
	Model          string `json:"model"`
	TagCount       int    `json:"tagCount"`
}

type camieTagsResponse struct {
	Backend   string            `json:"backend"`
	Model     string            `json:"model"`
	Threshold float64           `json:"threshold"`
	Limit     int               `json:"limit"`
	Tags      []camietagger.Tag `json:"tags"`
}

type camieApplyRequest struct {
	Tags          []camietagger.Tag `json:"tags"`
	ReplaceArtist bool              `json:"replaceArtist"`
	// URLs are post links to add with the metadata, such as the matched
	// Booru post. Existing links are kept.
	URLs []string `json:"urls,omitempty"`
}

type camieAppliedEntity struct {
	ID       int     `json:"id"`
	Name     string  `json:"name"`
	Category string  `json:"category"`
	Score    float64 `json:"score"`
	Created  bool    `json:"created"`
}

func newCamieTagger() (camietagger.Tagger, string, string, error) {
	config, err := loadVisualSimilarityRemoteConfig()
	if err != nil {
		return nil, "local", "", err
	}
	if !config.isEnabled() {
		return camietagger.New(""), "local", "", nil
	}

	client, err := camietagger.NewRemote(config.URL, config.Token)
	if err != nil {
		if config.FallbackLocal {
			return camietagger.New(""), "local", "", nil
		}
		return nil, "remote", config.URL, err
	}
	if config.FallbackLocal {
		probeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		status, probeErr := client.Status(probeCtx)
		cancel()
		if probeErr != nil || !status.Installed {
			_ = client.Close()
			return camietagger.New(""), "local", "", nil
		}
	}
	return client, "remote", config.URL, nil
}

func (rs imageRoutes) CamieStatus(w http.ResponseWriter, r *http.Request) {
	response := camieStatusResponse{
		Backend: "local",
		Model:   camietagger.Model,
	}

	config, err := loadVisualSimilarityRemoteConfig()
	if err != nil {
		response.WorkerError = err.Error()
		writeVisualSimilarityJSON(w, response)
		return
	}
	response.Backend, response.RemoteURL = config.modelManagementTarget()
	// Report the management destination, never the inference fallback target.
	client, err := camieModelManagementClient(config)
	if err != nil {
		response.WorkerError = err.Error()
		writeVisualSimilarityJSON(w, response)
		return
	}
	defer client.Close()

	status, err := client.Status(r.Context())
	if err != nil {
		response.WorkerError = err.Error()
		writeVisualSimilarityJSON(w, response)
		return
	}

	response.WorkerOK = true
	response.Installed = status.Installed
	response.Loaded = status.Loaded
	response.ModelExists = status.ModelExists
	response.MetadataExists = status.MetadataExists
	response.ModelPath = status.ModelPath
	response.ModelSize = status.ModelSize
	response.MetadataPath = status.MetadataPath
	response.Model = status.Model
	response.TagCount = status.TagCount
	response.WorkerError = status.Error
	writeVisualSimilarityJSON(w, response)
}
