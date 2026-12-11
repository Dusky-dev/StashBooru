package api

import (
	"context"
	"encoding/json"
	"math"
	"net/http"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/cachebudget"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
)

type cacheBudgetCache struct {
	ID string `json:"id"`
	// SizeGiB is the cache's own size; nil means it shares what is left.
	SizeGiB  *float64 `json:"sizeGiB"`
	Usage    int64    `json:"usageBytes"`
	Limit    int64    `json:"limitBytes"`
	OwnLimit int64    `json:"ownLimitBytes"`
}

type cacheBudgetStatus struct {
	Active   bool               `json:"active"`
	TotalGiB float64            `json:"totalGiB"`
	Caches   []cacheBudgetCache `json:"caches"`
	Error    string             `json:"error,omitempty"`
}

type cacheBudgetRequest struct {
	TotalGiB float64             `json:"totalGiB"`
	Sizes    map[string]*float64 `json:"sizes"`
	Confirm  bool                `json:"confirm"`
}

type cacheBudgetTrim struct {
	ID    string `json:"id"`
	Usage int64  `json:"usageBytes"`
	Limit int64  `json:"limitBytes"`
}

// cacheBudgetActive reports whether the unified cache sizes replace the
// per-cache limits, so the older per-cache controls must not change them.
func cacheBudgetActive() bool {
	_, ok := manager.CacheBudget(manager.GetInstance().Config)
	return ok
}

// ownCacheLimits are each cache's own setting; -1 means no limit.
func ownCacheLimits(c *config.Config) map[string]int64 {
	limits := map[string]int64{}
	if cfg, err := conversionStore().Config(); err == nil {
		limits[cachebudget.ConversionRestore] = cfg.CacheLimitBytes
		limits[cachebudget.ConversionTrials] = cfg.TrialCacheLimitBytes
	}
	if cfg, err := upscalingRestoreStore().Config(); err == nil {
		limits[cachebudget.UpscaleRestore] = cfg.CacheLimitBytes
	}
	limits[cachebudget.Trash] = -1
	if b := c.GetTrashMaxBytes(); b > 0 {
		limits[cachebudget.Trash] = b
	}
	return limits
}

func cacheUsage(c *config.Config) map[string]int64 {
	usage := map[string]int64{}
	conversion := conversionStore()
	if b, err := conversion.RestoreCacheBytes(); err == nil {
		usage[cachebudget.ConversionRestore] = b
	}
	if b, err := conversion.TrialCacheBytes(); err == nil {
		usage[cachebudget.ConversionTrials] = b
	}
	if b, err := upscalingRestoreStore().RestoreCacheBytes(); err == nil {
		usage[cachebudget.UpscaleRestore] = b
	}
	if store, ok := manager.TrashStore(c); ok {
		if b, err := store.Usage(); err == nil {
			usage[cachebudget.Trash] = b
		}
	}
	return usage
}

func readCacheBudget(c *config.Config) cacheBudgetStatus {
	status := cacheBudgetStatus{TotalGiB: c.GetCacheTotalGiB(), Caches: []cacheBudgetCache{}}
	own := ownCacheLimits(c)
	usage := cacheUsage(c)
	limits, active := manager.CacheBudget(c)
	status.Active = active
	if !active && status.TotalGiB > 0 {
		if _, err := cachebudget.Allocate(cachebudget.Bytes(status.TotalGiB), manager.CacheBudgetSizes(c)); err != nil {
			status.Error = err.Error()
		}
	}
	for _, name := range cachebudget.Names {
		item := cacheBudgetCache{ID: name, Usage: usage[name], Limit: own[name], OwnLimit: own[name]}
		if gib, ok := c.GetCacheSizeGiB(name); ok {
			item.SizeGiB = &gib
		}
		if active {
			item.Limit = limits[name]
		}
		status.Caches = append(status.Caches, item)
	}
	return status
}

func handleCacheBudgetGet(w http.ResponseWriter, r *http.Request) {
	writeCacheBudgetJSON(w, http.StatusOK, readCacheBudget(manager.GetInstance().Config))
}

func validSize(v float64) bool {
	return v >= 0 && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func handleCacheBudgetPost(w http.ResponseWriter, r *http.Request) {
	var request cacheBudgetRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&request); err != nil {
		http.Error(w, "invalid cache size request: "+err.Error(), http.StatusBadRequest)
		return
	}
	if !validSize(request.TotalGiB) {
		http.Error(w, "cache sizes must be 0 or more", http.StatusBadRequest)
		return
	}
	sizes := map[string]int64{}
	for name, gib := range request.Sizes {
		if !cachebudget.Known(name) {
			http.Error(w, "unknown cache: "+name, http.StatusBadRequest)
			return
		}
		if gib == nil {
			continue
		}
		if !validSize(*gib) {
			http.Error(w, "cache sizes must be 0 or more", http.StatusBadRequest)
			return
		}
		sizes[name] = cachebudget.Bytes(*gib)
	}

	c := manager.GetInstance().Config
	newLimits := ownCacheLimits(c)
	if request.TotalGiB > 0 {
		limits, err := cachebudget.Allocate(cachebudget.Bytes(request.TotalGiB), sizes)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		newLimits = limits
	}

	if !request.Confirm {
		usage := cacheUsage(c)
		trims := []cacheBudgetTrim{}
		for _, name := range cachebudget.Names {
			if limit := newLimits[name]; limit >= 0 && usage[name] > limit {
				trims = append(trims, cacheBudgetTrim{ID: name, Usage: usage[name], Limit: limit})
			}
		}
		if len(trims) > 0 {
			writeCacheBudgetJSON(w, http.StatusConflict, map[string]any{"trims": trims})
			return
		}
	}

	c.SetFloat(config.CacheTotalGiB, request.TotalGiB)
	for _, name := range cachebudget.Names {
		gib := request.Sizes[name]
		if gib == nil {
			c.SetInterface(config.CacheSizeGiBPrefix+name, nil)
		} else {
			c.SetFloat(config.CacheSizeGiBPrefix+name, *gib)
		}
	}
	if err := c.Write(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	applyCacheLimits(r.Context())
	writeCacheBudgetJSON(w, http.StatusOK, readCacheBudget(c))
}

// applyCacheLimits trims every cache to the limit now in force.
func applyCacheLimits(ctx context.Context) {
	mgr := manager.GetInstance()
	mgr.JobManager.Add(ctx, "Apply cache sizes", job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
		conversionMutations.Lock()
		defer conversionMutations.Unlock()
		for name, s := range map[string]interface {
			Recover(context.Context) error
			Trim() error
		}{"conversion": conversionStore(), "upscaling": upscalingRestoreStore()} {
			if err := s.Recover(ctx); err != nil {
				logger.Warnf("Cache sizes: %s cache not trimmed: %v", name, err)
				continue
			}
			if err := s.Trim(); err != nil {
				logger.Warnf("Cache sizes: trimming the %s cache: %v", name, err)
			}
		}
		manager.PurgeTrash(mgr.Config)
		return nil
	}))
}

func writeCacheBudgetJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
