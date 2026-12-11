package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/mediaconvert"
	"github.com/stashapp/stash/pkg/models"
)

func isConversionReviewAction(action string) bool {
	return action == "estimate"
}

func conversionTargetKey(target conversionTarget) string {
	return fmt.Sprintf("%s:%d", target.Kind, target.ID)
}

func startConversionReview(w http.ResponseWriter, r *http.Request, request conversionRequest) {
	if request.Options.Upscaler != "" {
		http.Error(w, "use the separate image upscaler", http.StatusBadRequest)
		return
	}
	if len(request.Targets) < 1 || len(request.Targets) > 10000 {
		http.Error(w, "select between 1 and 10000 media entries", http.StatusBadRequest)
		return
	}
	seen := map[conversionTarget]bool{}
	unique := []conversionTarget{}
	for _, target := range request.Targets {
		if target.ID <= 0 || (target.Kind != "image" && target.Kind != "scene") {
			http.Error(w, "invalid media target", http.StatusBadRequest)
			return
		}
		if !seen[target] {
			unique = append(unique, target)
			seen[target] = true
		}
	}
	request.Targets = unique
	state := &conversionJob{Batch: mediaconvert.NewID(), Status: "queued", Total: len(request.Targets), Action: request.Action, Items: []conversionItem{}}
	setState := func(status string, err error) {
		conversionJobs.Lock()
		defer conversionJobs.Unlock()
		state.Status = status
		if err != nil {
			state.Error = err.Error()
		}
	}
	addItem := func(item conversionItem) {
		conversionJobs.Lock()
		defer conversionJobs.Unlock()
		state.Items = append(state.Items, item)
	}
	mgr := manager.GetInstance()
	id := mgr.JobManager.Add(r.Context(), "Media converter: "+request.Action, job.MakeJobExec(func(ctx context.Context, progress *job.Progress) (retErr error) {
		conversionMutations.Lock()
		defer conversionMutations.Unlock()
		setState("running", nil)
		defer func() {
			switch {
			case ctx.Err() != nil:
				setState("cancelled", ctx.Err())
			case retErr != nil:
				setState("failed", retErr)
			default:
				setState("complete", nil)
			}
		}()
		s := conversionStore()
		if err := s.Recover(ctx); err != nil {
			return err
		}
		if err := s.CleanEstimates(); err != nil {
			return err
		}
		config, err := s.Config()
		if err != nil {
			return err
		}
		policy := config.Savings
		if request.Savings != nil {
			policy = *request.Savings
		}
		client, caps, notice, err := conversionClient(ctx, request.Backend)
		if err != nil {
			return err
		}
		conversionJobs.Lock()
		state.Backend, state.Notice = conversionBackend(client), notice
		conversionJobs.Unlock()
		type sourceEntry struct {
			target conversionTarget
			file   models.File
		}
		entries := map[string]sourceEntry{}
		candidates := []mediaconvert.SampleCandidate{}
		for _, target := range request.Targets {
			if err := ctx.Err(); err != nil {
				return err
			}
			fileID, err := conversionTargetFile(ctx, target)
			var file models.File
			if err == nil {
				file, err = s.Repository.Get(ctx, fileID)
				if file == nil && err == nil {
					err = fmt.Errorf("media file not found")
				}
			}
			if err != nil {
				addItem(conversionItem{Target: target, Status: "failed", Error: err.Error()})
				continue
			}
			key := conversionTargetKey(target)
			entries[key] = sourceEntry{target: target, file: file}
			candidates = append(candidates, mediaconvert.SampleCandidate{Key: key, Input: mediaconvert.SourceFormat(file), Animated: file.Base().FrameCount > 1, AnimationUnknown: file.Base().FrameCount == 0, Size: file.Base().Size})
		}
		selected := mediaconvert.SelectEstimateSample(candidates, 24)
		sources := []models.File{}
		for _, c := range selected {
			sources = append(sources, entries[c.Key].file)
		}
		reservation, err := s.Preflight(sources, false)
		if err != nil {
			return err
		}
		conversionJobs.Lock()
		state.Reservation = &reservation
		state.Total = len(selected) + len(state.Items)
		conversionJobs.Unlock()
		progress.SetTotal(len(selected))
		measurements := []mediaconvert.EstimateMeasurement{}
		for _, candidate := range selected {
			if err := ctx.Err(); err != nil {
				return err
			}
			entry := entries[candidate.Key]
			item := conversionItem{Target: entry.target, Status: "failed"}
			options, format, err := resolveConversionOptions(ctx, s, config, entry.file.Base().ID, entry.target, request, caps)
			measurement := mediaconvert.EstimateMeasurement{Candidate: candidate}
			if err == nil {
				var sample *mediaconvert.SampleMeasurement
				sample, err = s.MeasureSample(ctx, entry.file.Base().ID, client, options, format, policy)
				if sample != nil {
					item.Status, item.Reason = sample.Status, sample.Reason
					measurement.OutputBytes, measurement.Eligible = sample.Result.Size, sample.Status == "verified"
				}
			}
			if err != nil {
				item.Error, measurement.Error = err.Error(), err.Error()
			}
			measurements = append(measurements, measurement)
			addItem(item)
			progress.Increment()
		}
		estimate := mediaconvert.SummarizeEstimate(candidates, measurements)
		if len(candidates) != len(request.Targets) {
			estimate.Covered = false
			estimate.EstimatedSavedBytes, estimate.ObservedLowBytes, estimate.ObservedHighBytes = 0, 0, 0
		}
		conversionJobs.Lock()
		state.Estimate = &estimate
		conversionJobs.Unlock()
		return nil
	}))
	conversionJobs.Lock()
	state.JobID = id
	conversionJobs.jobs[id] = state
	conversionJobs.Unlock()
	time.AfterFunc(24*time.Hour, func() {
		conversionJobs.Lock()
		defer conversionJobs.Unlock()
		if state.Status != "queued" && state.Status != "running" {
			delete(conversionJobs.jobs, id)
		}
	})
	writeVisualSimilarityJSON(w, map[string]interface{}{"jobID": id, "batch": state.Batch})
}
