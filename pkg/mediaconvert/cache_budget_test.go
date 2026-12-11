package mediaconvert

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnforcedConfigUsesBudgetOnlyWhenActive(t *testing.T) {
	s := Store{Root: t.TempDir()}
	stored, err := s.Config()
	require.NoError(t, err)

	got, err := s.enforcedConfig()
	require.NoError(t, err)
	require.Equal(t, stored.CacheLimitBytes, got.CacheLimitBytes)

	s.Limits = func() (int64, bool) { return 5, false }
	got, err = s.enforcedConfig()
	require.NoError(t, err)
	require.Equal(t, stored.CacheLimitBytes, got.CacheLimitBytes)

	s.Limits = func() (int64, bool) { return 5, true }
	got, err = s.enforcedConfig()
	require.NoError(t, err)
	require.EqualValues(t, 5, got.CacheLimitBytes)

	// Config itself never reports the budget, so Configure cannot save it.
	plain, err := s.Config()
	require.NoError(t, err)
	require.Equal(t, stored.CacheLimitBytes, plain.CacheLimitBytes)
}
