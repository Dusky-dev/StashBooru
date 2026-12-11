package manager

import (
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/cachebudget"
	"github.com/stashapp/stash/pkg/logger"
)

// CacheBudget returns each budgeted cache's limit in bytes when a total
// cache size is set. Without one (the default), or with saved sizes that no
// longer fit, every cache keeps its own setting.
func CacheBudget(c *config.Config) (map[string]int64, bool) {
	total := c.GetCacheTotalGiB()
	if total <= 0 {
		return nil, false
	}
	limits, err := cachebudget.Allocate(cachebudget.Bytes(total), CacheBudgetSizes(c))
	if err != nil {
		logger.Warnf("Cache sizes ignored, each cache uses its own limit: %v", err)
		return nil, false
	}
	return limits, true
}

// CacheBudgetSizes are the caches given their own size.
func CacheBudgetSizes(c *config.Config) map[string]int64 {
	sizes := map[string]int64{}
	for _, name := range cachebudget.Names {
		if gib, ok := c.GetCacheSizeGiB(name); ok {
			sizes[name] = cachebudget.Bytes(gib)
		}
	}
	return sizes
}

// TrashMaxBytes is the trash size limit in force: its share of the cache
// budget, else its own setting. -1 means no limit.
func TrashMaxBytes(c *config.Config) int64 {
	if limits, ok := CacheBudget(c); ok {
		return limits[cachebudget.Trash]
	}
	if b := c.GetTrashMaxBytes(); b > 0 {
		return b
	}
	return -1
}
