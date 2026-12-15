package manager

import (
	"testing"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/cachebudget"
	"github.com/stretchr/testify/require"
)

func TestCacheBudgetDefaultsUntilSaved(t *testing.T) {
	c := config.InitializeEmpty()
	limits, active := CacheBudget(c)
	require.True(t, active, "a fresh config uses the 20 GiB default budget")
	require.Equal(t, cachebudget.Bytes(5), limits[cachebudget.ConversionRestore])
	require.Equal(t, cachebudget.Bytes(5), limits[cachebudget.UpscaleRestore])
	require.Equal(t, cachebudget.Bytes(10), limits[cachebudget.Trash])
	require.Equal(t, cachebudget.Bytes(10), TrashMaxBytes(c))

	// Once a total is saved, the default per-cache sizes no longer apply.
	c.SetFloat(config.CacheTotalGiB, 9)
	limits, active = CacheBudget(c)
	require.True(t, active)
	require.Equal(t, cachebudget.Bytes(9)/3, limits[cachebudget.ConversionRestore])
}

func TestCacheBudgetOffKeepsEachCachesOwnLimit(t *testing.T) {
	c := config.InitializeEmpty()
	c.SetFloat(config.CacheTotalGiB, 0)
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
	half := cachebudget.Bytes(10) / 2
	require.Equal(t, half, limits[cachebudget.ConversionRestore])

	// Saved sizes that no longer fit fall back to each cache's own setting.
	c.SetFloat(config.CacheSizeGiBPrefix+cachebudget.Trash, 50)
	_, active = CacheBudget(c)
	require.False(t, active)
	require.Equal(t, int64(20)<<30, TrashMaxBytes(c))
}
