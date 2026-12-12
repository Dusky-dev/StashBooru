package api

import (
	"testing"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/cachebudget"
	"github.com/stretchr/testify/require"
)

func gibPtr(v float64) *float64 { return &v }

func TestPlanCacheBudget(t *testing.T) {
	G := cachebudget.GiB
	own := map[string]int64{
		cachebudget.ConversionRestore: 20 * G, cachebudget.ConversionTrials: 10 * G,
		cachebudget.UpscaleRestore: 20 * G, cachebudget.Trash: -1,
	}
	usage := map[string]int64{cachebudget.Trash: 3 * G, cachebudget.ConversionRestore: 5 * G}

	_, err := planCacheBudget(cacheBudgetRequest{TotalGiB: 10, Sizes: map[string]*float64{cachebudget.ConversionRestore: gibPtr(12)}}, own, usage)
	require.ErrorContains(t, err, "main cache too small")

	_, err = planCacheBudget(cacheBudgetRequest{TotalGiB: 10, Sizes: map[string]*float64{"transcodes": nil}}, own, usage)
	require.ErrorContains(t, err, "unknown cache")

	_, err = planCacheBudget(cacheBudgetRequest{TotalGiB: -1}, own, usage)
	require.Error(t, err)

	// 9 GiB left split between three automatic caches: the trash (3 GiB
	// used) fits, the 4 GiB restore cache (5 GiB used) is over.
	trims, err := planCacheBudget(cacheBudgetRequest{TotalGiB: 13, Sizes: map[string]*float64{cachebudget.ConversionRestore: gibPtr(4)}}, own, usage)
	require.NoError(t, err)
	require.Equal(t, []cacheBudgetTrim{{ID: cachebudget.ConversionRestore, Usage: 5 * G, Limit: 4 * G}}, trims)

	// Off: each cache's own limit; the unlimited trash is never over.
	trims, err = planCacheBudget(cacheBudgetRequest{}, own, usage)
	require.NoError(t, err)
	require.Empty(t, trims)

	// Off, a row edits that cache's own limit and is checked against it.
	trims, err = planCacheBudget(cacheBudgetRequest{Sizes: map[string]*float64{cachebudget.Trash: gibPtr(2), cachebudget.ConversionRestore: nil}}, own, usage)
	require.NoError(t, err)
	require.Equal(t, []cacheBudgetTrim{{ID: cachebudget.Trash, Usage: 3 * G, Limit: 2 * G}}, trims)
	_, err = planCacheBudget(cacheBudgetRequest{Sizes: map[string]*float64{cachebudget.Trash: gibPtr(1.5)}}, own, usage)
	require.ErrorContains(t, err, "whole GiB")
}

func TestOwnLimitUpdates(t *testing.T) {
	G := cachebudget.GiB
	updates, err := ownLimitUpdates(cacheBudgetRequest{Sizes: map[string]*float64{
		cachebudget.ConversionRestore: gibPtr(5), cachebudget.UpscaleRestore: nil, cachebudget.Trash: nil,
	}})
	require.NoError(t, err)
	// An empty trash row is no limit; an empty restore row is left alone.
	require.Equal(t, map[string]int64{cachebudget.ConversionRestore: 5 * G, cachebudget.Trash: -1}, updates)

	c := config.InitializeEmpty()
	require.NoError(t, saveOwnCacheLimits(c, map[string]int64{cachebudget.Trash: 7 * G}))
	require.Equal(t, 7, c.GetTrashMaxSizeGiB())
	require.NoError(t, saveOwnCacheLimits(c, map[string]int64{cachebudget.Trash: -1}))
	require.Equal(t, 0, c.GetTrashMaxSizeGiB())
}

func TestSaveCacheBudget(t *testing.T) {
	c := config.InitializeEmpty()
	saveCacheBudget(c, cacheBudgetRequest{TotalGiB: 10, Sizes: map[string]*float64{cachebudget.Trash: gibPtr(0)}})
	limits, active := manager.CacheBudget(c)
	require.True(t, active)
	require.Zero(t, limits[cachebudget.Trash])

	// A nil size puts the cache back on automatic.
	saveCacheBudget(c, cacheBudgetRequest{TotalGiB: 10, Sizes: map[string]*float64{cachebudget.Trash: nil}})
	_, set := c.GetCacheSizeGiB(cachebudget.Trash)
	require.False(t, set)

	saveCacheBudget(c, cacheBudgetRequest{})
	_, active = manager.CacheBudget(c)
	require.False(t, active)
}
