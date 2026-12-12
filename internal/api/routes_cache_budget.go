package api

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/cachebudget"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/mediaconvert"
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

// ownLimitUpdates reads a request with the main size off as changes to each
// cache's own limit, in bytes. A given size sets it; an empty one means no
// limit for the trash and leaves the other caches as they are, since they
// have no "no limit" setting.
func ownLimitUpdates(request cacheBudgetRequest) (map[string]int64, error) {
	updates := map[string]int64{}
	for name, gib := range request.Sizes {
		switch {
		case gib == nil && name == cachebudget.Trash:
			updates[name] = -1
		case gib == nil:
		case name == cachebudget.Trash && *gib != math.Trunc(*gib):
			return nil, errors.New("the trash size is set in whole GiB")
		default:
			updates[name] = cachebudget.Bytes(*gib)
		}
	}
	return updates, nil
}

// planCacheBudget validates a request and lists the caches whose current
// usage is over the limit it would set. A total of 0 turns the budget off,
// so each cache is checked against its own limit, as the request changes it.
func planCacheBudget(request cacheBudgetRequest, own, usage map[string]int64) ([]cacheBudgetTrim, error) {
	if !validSize(request.TotalGiB) {
		return nil, errors.New("cache sizes must be 0 or more")
	}
	sizes := map[string]int64{}
	for name, gib := range request.Sizes {
		if !cachebudget.Known(name) {
			return nil, errors.New("unknown cache: " + name)
		}
		if gib == nil {
			continue
		}
		if !validSize(*gib) {
			return nil, errors.New("cache sizes must be 0 or more")
		}
		sizes[name] = cachebudget.Bytes(*gib)
	}
	limits := map[string]int64{}
	for name, limit := range own {
		limits[name] = limit
	}
	if request.TotalGiB == 0 {
		updates, err := ownLimitUpdates(request)
		if err != nil {
			return nil, err
		}
		for name, limit := range updates {
			limits[name] = limit
		}
	} else {
		var err error
		if limits, err = cachebudget.Allocate(cachebudget.Bytes(request.TotalGiB), sizes); err != nil {
			return nil, err
		}
	}
	trims := []cacheBudgetTrim{}
	for _, name := range cachebudget.Names {
		if limit := limits[name]; limit >= 0 && usage[name] > limit {
			trims = append(trims, cacheBudgetTrim{ID: name, Usage: usage[name], Limit: limit})
		}
	}
	return trims, nil
}

// saveCacheBudget stores a validated request; a nil size removes the key so
// that cache shares what is left.
func saveCacheBudget(c *config.Config, request cacheBudgetRequest) {
	c.SetFloat(config.CacheTotalGiB, request.TotalGiB)
	for _, name := range cachebudget.Names {
		if gib := request.Sizes[name]; gib == nil {
			c.SetInterface(config.CacheSizeGiBPrefix+name, nil)
		} else {
			c.SetFloat(config.CacheSizeGiBPrefix+name, *gib)
		}
	}
}

func handleCacheBudgetPost(w http.ResponseWriter, r *http.Request) {
	var request cacheBudgetRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&request); err != nil {
		http.Error(w, "invalid cache size request: "+err.Error(), http.StatusBadRequest)
		return
	}
	c := manager.GetInstance().Config
	trims, err := planCacheBudget(request, ownCacheLimits(c), cacheUsage(c))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(trims) > 0 && !request.Confirm {
		writeCacheBudgetJSON(w, http.StatusConflict, map[string]any{"trims": trims})
		return
	}
	if request.TotalGiB > 0 {
		saveCacheBudget(c, request)
	} else {
		// With the main size off, the rows are each cache's own limit; the
		// stored sizes stay for when it is turned on again.
		c.SetFloat(config.CacheTotalGiB, 0)
		updates, _ := ownLimitUpdates(request)
		if err := saveOwnCacheLimits(c, updates); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if err := c.Write(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	applyCacheLimits(r.Context())
	writeCacheBudgetJSON(w, http.StatusOK, readCacheBudget(c))
}

// saveOwnCacheLimits writes each cache's own limit; for the trash -1 is no
// limit (stored as 0 GiB).
func saveOwnCacheLimits(c *config.Config, updates map[string]int64) error {
	_, restore := updates[cachebudget.ConversionRestore]
	_, trials := updates[cachebudget.ConversionTrials]
	if restore || trials {
		conversionSettings.Lock()
		s := conversionStore()
		cfg, err := s.Config()
		if err == nil {
			if restore {
				cfg.CacheLimitBytes = updates[cachebudget.ConversionRestore]
			}
			if trials {
				cfg.TrialCacheLimitBytes = updates[cachebudget.ConversionTrials]
			}
			err = s.Configure(cfg)
		}
		conversionSettings.Unlock()
		if err != nil {
			return err
		}
	}
	if limit, ok := updates[cachebudget.UpscaleRestore]; ok {
		conversionSettings.Lock()
		s := upscalingRestoreStore()
		cfg, err := s.Config()
		if err == nil {
			cfg.CacheLimitBytes = limit
			err = s.Configure(cfg)
		}
		conversionSettings.Unlock()
		if err != nil {
			return err
		}
	}
	if limit, ok := updates[cachebudget.Trash]; ok {
		gib := 0
		if limit > 0 {
			gib = int(limit / (1 << 30))
		}
		c.SetInt(config.TrashMaxSizeGiB, gib)
	}
	return nil
}

// applyCacheLimits trims every cache to the limit now in force.
func applyCacheLimits(ctx context.Context) {
	mgr := manager.GetInstance()
	mgr.JobManager.Add(ctx, "Apply cache sizes", job.MakeJobExec(func(ctx context.Context, progress *job.Progress) error {
		conversionMutations.Lock()
		defer conversionMutations.Unlock()
		for name, s := range map[string]mediaconvert.Store{"conversion": conversionStore(), "upscaling": upscalingRestoreStore()} {
			// Recover also trims trials; Trim drops cached originals and
			// TrimVersions the converted versions kept for Unrestore.
			if err := s.Recover(ctx); err != nil {
				logger.Warnf("Cache sizes: %s cache not trimmed: %v", name, err)
				continue
			}
			if err := s.Trim(); err != nil {
				logger.Warnf("Cache sizes: trimming the %s cache: %v", name, err)
			}
			if err := s.TrimVersions(); err != nil {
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
	if err := json.NewEncoder(w).Encode(v); err != nil {
		logger.Warnf("Cache sizes: writing the response: %v", err)
	}
}
