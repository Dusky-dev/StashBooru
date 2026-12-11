// Package cachebudget splits one total cache size between StashBooru's size
// limited caches. A cache with its own size keeps it; caches without one
// share what is left equally.
package cachebudget

import (
	"fmt"
	"math"
)

// Cache names, in display order.
const (
	ConversionRestore = "conversion_restore"
	ConversionTrials  = "conversion_trials"
	UpscaleRestore    = "upscale_restore"
	Trash             = "trash"
)

// Names lists every budgeted cache.
var Names = []string{ConversionRestore, ConversionTrials, UpscaleRestore, Trash}

// Known reports whether name is a budgeted cache.
func Known(name string) bool {
	for _, n := range Names {
		if n == name {
			return true
		}
	}
	return false
}

const GiB = int64(1) << 30

// TooSmallError says the total cannot hold the caches' own sizes, or leaves
// nothing for the caches without one.
type TooSmallError struct {
	Total, Needed int64
	Auto          int
}

func (e *TooSmallError) Error() string {
	if e.Auto > 0 && e.Needed <= e.Total {
		return fmt.Sprintf("main cache too small: the set sizes use all %s, leaving nothing for the %d cache(s) set to automatic", gib(e.Total), e.Auto)
	}
	return fmt.Sprintf("main cache too small: the set sizes add up to %s, %s more than the main cache size of %s", gib(e.Needed), gib(e.Needed-e.Total), gib(e.Total))
}

func gib(b int64) string {
	return fmt.Sprintf("%.2f GiB", float64(b)/float64(GiB))
}

// Bytes converts a GiB setting to bytes.
func Bytes(gibs float64) int64 {
	return int64(math.Round(gibs * float64(GiB)))
}

// Allocate gives every name in Names a limit in bytes. sizes holds the caches
// that have their own size; the rest split total minus those sizes equally.
func Allocate(total int64, sizes map[string]int64) (map[string]int64, error) {
	ret := map[string]int64{}
	var set int64
	var auto []string
	for _, name := range Names {
		if size, ok := sizes[name]; ok {
			if size < 0 {
				return nil, fmt.Errorf("%s: size cannot be negative", name)
			}
			ret[name] = size
			set += size
		} else {
			auto = append(auto, name)
		}
	}
	if total <= 0 {
		return nil, fmt.Errorf("main cache size must be more than 0")
	}
	if set > total {
		return nil, &TooSmallError{Total: total, Needed: set, Auto: len(auto)}
	}
	if len(auto) > 0 {
		share := (total - set) / int64(len(auto))
		if share <= 0 {
			return nil, &TooSmallError{Total: total, Needed: set, Auto: len(auto)}
		}
		for _, name := range auto {
			ret[name] = share
		}
	}
	return ret, nil
}
