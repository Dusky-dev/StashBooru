package manager

import (
	"testing"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/cachebudget"
	"github.com/stretchr/testify/require"
)

func TestCacheBudgetOffKeepsEachCachesOwnLimit(t *testing.T) {
	c := config.InitializeEmpty()
	_, active := CacheBudget(c)
	require.False(t, active)
	require.Equal(t, int64(20)<<30, TrashMaxBytes(c))

	c.SetInterface(config.TrashMaxSizeGiB, 0)
	require.Equal(t, int64(-1), TrashMaxBytes(c), "0 GiB is no limit for the trash's own setting")

	// Sizes without a total change nothing.
	c.SetFloat(config.CacheSizeGiBPrefix+cachebudget.Trash, 1)
	_, active = CacheBudget(c)
	require.False(t, active)
}

func TestCacheBudgetOn(t *testing.T) {
	c := config.InitializeEmpty()
	c.SetFloat(config.CacheTotalGiB, 10)
	c.SetFloat(config.CacheSizeGiBPrefix+cachebudget.Trash, 0)
	limits, active := CacheBudget(c)
	require.True(t, active)
	require.Equal(t, int64(0), TrashMaxBytes(c), "a set 0 is a real zero, not unlimited")
	third := cachebudget.Bytes(10) / 3
	require.Equal(t, third, limits[cachebudget.ConversionRestore])

	// Saved sizes that no longer fit fall back to each cache's own setting.
	c.SetFloat(config.CacheSizeGiBPrefix+cachebudget.Trash, 50)
	_, active = CacheBudget(c)
	require.False(t, active)
	require.Equal(t, int64(20)<<30, TrashMaxBytes(c))
}
