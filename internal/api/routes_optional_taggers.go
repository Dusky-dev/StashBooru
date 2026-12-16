package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/camietagger"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/pixaitagger"
)

func newPixaiTagger() (pixaitagger.Tagger, string, string, error) {
	config, err := loadVisualSimilarityRemoteConfig()
	if err != nil {
		return nil, "local", "", err
	}
	if !config.isEnabled() {
		return pixaitagger.New(""), "local", "", nil
	}
	client, err := pixaitagger.NewRemote(config.URL, config.Token)
	if err != nil {
		if config.FallbackLocal {
			return pixaitagger.New(""), "local", "", nil
		}
		return nil, "remote", config.URL, err
	}
	if config.FallbackLocal {
		probeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		status, probeErr := client.Status(probeCtx)
		cancel()
		if probeErr != nil || !status.Installed {
			_ = client.Close()
			return pixaitagger.New(""), "local", "", nil
		}
	}
	return client, "remote", config.URL, nil
}

type pixaiStatusResponse struct {
	Installed     bool   `json:"installed"`
	Loaded        bool   `json:"loaded"`
	WorkerOK      bool   `json:"workerOK"`
	WorkerError   string `json:"workerError,omitempty"`
	Backend       string `json:"backend"`
	RemoteURL     string `json:"remoteURL,omitempty"`
	Model         string `json:"model"`
	ModelPath     string `json:"modelPath,omitempty"`
	RuntimeExists bool   `json:"runtimeExists"`
	ModelExists   bool   `json:"modelExists"`
}

func (rs imageRoutes) PixaiStatus(w http.ResponseWriter, r *http.Request) {
	response := pixaiStatusResponse{Model: pixaitagger.Model, Backend: "local"}
	config, err := loadVisualSimilarityRemoteConfig()
	if err != nil {
		response.WorkerError = err.Error()
		writeVisualSimilarityJSON(w, response)
		return
	}
	response.Backend, response.RemoteURL = config.modelManagementTarget()
	// Status must reflect the same pinned worker as Install/Delete, even
	// when inference may fall back to a different local model.
	client, err := pixaiModelManagementClient(config)
	if err == nil {
		defer client.Close()
		var status pixaitagger.Status
		status, err = client.Status(r.Context())
		if err == nil {
			response.WorkerOK = true
			response.Model = status.Model
			response.Installed = status.Installed
			response.Loaded = status.Loaded
			response.ModelPath = status.ModelPath
			response.RuntimeExists = status.RuntimeExists
			response.ModelExists = status.ModelExists
		}
	}
	if err != nil {
		response.WorkerError = err.Error()
	}
	writeVisualSimilarityJSON(w, response)
}

func (rs imageRoutes) PixaiPredictions(w http.ResponseWriter, r *http.Request) {
	config, err := resolveCamieRequestOptions(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	path, err := imageTaggingPrimaryPath(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	client, backend, _, err := newPixaiTagger()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer client.Close()
	status, err := client.Status(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if !status.Installed {
		http.Error(w, "PixAI is not installed on the selected inference worker; install it in Settings > Experimental (turn on Advanced mode) > PixAI Tagger", http.StatusConflict)
		return
	}
	predicted, err := client.Tag(r.Context(), path, config.Threshold, config.Limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	tags := make([]camietagger.Tag, 0, len(predicted))
	for _, item := range predicted {
		tags = append(tags, camietagger.Tag{Name: item.Name, Category: item.Category, Score: item.Score, Source: "pixai"})
	}
	tags, err = enrichNativeCamiePredictionTargets(r.Context(), tags)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeVisualSimilarityJSON(w, camieTagsResponse{Backend: backend, Model: pixaitagger.Model, Threshold: config.Threshold, Limit: config.Limit, Tags: tags})
}

// Model management deliberately never uses inference fallback. A user action
// must not install or delete a different local model just because the remote
// worker becomes unavailable between clicking and executing the queued job.
func pixaiModelManagementClient(config visualSimilarityRemoteConfig) (pixaitagger.Tagger, error) {
	if config.isEnabled() {
		return pixaitagger.NewRemote(config.URL, config.Token)
	}
	return pixaitagger.New(""), nil
}

func camieModelManagementClient(config visualSimilarityRemoteConfig) (camietagger.Tagger, error) {
	if config.isEnabled() {
		return camietagger.NewRemote(config.URL, config.Token)
	}
	return camietagger.New(""), nil
}

const (
	modelSizeFull = "full"
	modelSizeHalf = "half"
)

// parseModelSize reads the optional ?size= of a model install: "full" (the
// default) or "half", the fp16 copy that uses about half the disk and memory
// and runs somewhat slower on CPU.
func parseModelSize(r *http.Request) (string, error) {
	switch size := strings.TrimSpace(r.URL.Query().Get("size")); size {
	case "", modelSizeFull:
		return modelSizeFull, nil
	case modelSizeHalf:
		return modelSizeHalf, nil
	default:
		return "", fmt.Errorf("model size must be %q or %q", modelSizeFull, modelSizeHalf)
	}
}

func (rs imageRoutes) ModelInstall(w http.ResponseWriter, r *http.Request) {
	rs.modelAction(w, r, false)
}
func (rs imageRoutes) ModelDelete(w http.ResponseWriter, r *http.Request) {
	rs.modelAction(w, r, true)
}

func (rs imageRoutes) modelAction(w http.ResponseWriter, r *http.Request, remove bool) {
	model := "Camie"
	if strings.Contains(r.URL.Path, "/pixai/") {
		model = "PixAI"
	}
	action := "Installing"
	if remove {
		action = "Deleting"
	}
	size, err := parseModelSize(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if model == "PixAI" && size != modelSizeFull {
		http.Error(w, "PixAI has one model size", http.StatusBadRequest)
		return
	}
	if !remove && size == modelSizeHalf {
		action = "Installing half-size"
	}
	// Snapshot the selected worker at admission, not after the job starts.
	// Any remote outage must report an error rather than changing its target.
	workerConfig, err := loadVisualSimilarityRemoteConfig()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	target, _ := workerConfig.modelManagementTarget()
	mgr := manager.GetInstance()
	jobID := mgr.JobManager.Add(r.Context(), fmt.Sprintf("%s %s model on %s worker...", action, model, target), job.MakeJobExec(
		func(ctx context.Context, progress *job.Progress) error {
			progress.SetTotal(1)
			if model == "PixAI" {
				client, err := pixaiModelManagementClient(workerConfig)
				if err != nil {
					return err
				}
				defer client.Close()
				managed, ok := client.(pixaitagger.ModelManager)
				if !ok {
					return fmt.Errorf("pixai worker does not support model installation")
				}
				if remove {
					_, err = managed.Delete(ctx)
				} else {
					_, err = managed.Download(ctx)
				}
				if err != nil {
					return err
				}
			} else {
				client, err := camieModelManagementClient(workerConfig)
				if err != nil {
					return err
				}
				defer client.Close()
				managed, ok := client.(camietagger.ModelManager)
				if !ok {
					return fmt.Errorf("camie worker does not support model installation")
				}
				if remove {
					_, err = managed.Delete(ctx)
				} else {
					_, err = managed.Download(ctx, size)
				}
				if err != nil {
					return err
				}
			}
			progress.SetProcessed(1)
			return nil
		},
	))
	writeVisualSimilarityJSON(w, visualSimilarityJobResponse{JobID: jobID})
}
