package cachebudget

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAllocate(t *testing.T) {
	limits, err := Allocate(100*GiB, map[string]int64{Trash: 40 * GiB})
	require.NoError(t, err)
	require.Equal(t, map[string]int64{
		Trash: 40 * GiB, ConversionRestore: 20 * GiB, ConversionTrials: 20 * GiB, UpscaleRestore: 20 * GiB,
	}, limits)

	// All set: nothing auto, zero is a real size.
	all := map[string]int64{Trash: 0, ConversionRestore: GiB, ConversionTrials: GiB, UpscaleRestore: GiB}
	limits, err = Allocate(3*GiB, all)
	require.NoError(t, err)
	require.Equal(t, all, limits)

	var tooSmall *TooSmallError
	_, err = Allocate(10*GiB, map[string]int64{Trash: 8 * GiB, ConversionRestore: 4 * GiB})
	require.True(t, errors.As(err, &tooSmall))
	require.Contains(t, err.Error(), "main cache too small")
	require.Contains(t, err.Error(), "2.00 GiB more")

	_, err = Allocate(10*GiB, map[string]int64{Trash: 10 * GiB})
	require.True(t, errors.As(err, &tooSmall))
	require.Contains(t, err.Error(), "leaving nothing")

	_, err = Allocate(0, nil)
	require.Error(t, err)
}
