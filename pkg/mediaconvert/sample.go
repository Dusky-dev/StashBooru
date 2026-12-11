package mediaconvert

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/stashapp/stash/pkg/models"
)

func checkDisk(path string, required int64) error {
	if required < 0 {
		return fmt.Errorf("disk reservation overflow")
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	available, err := availableDiskBytes(path)
	if err != nil {
		return fmt.Errorf("check free disk space: %w", err)
	}
	if uint64(required) > available {
		return fmt.Errorf("insufficient temporary disk space: reserve %d bytes, available %d", required, available)
	}
	return nil
}

type DiskReservation struct {
	SourceBytes   int64 `json:"sourceBytes"`
	OutputBytes   int64 `json:"outputBytes"`
	StagingBytes  int64 `json:"stagingBytes"`
	BackupBytes   int64 `json:"backupBytes"`
	RequiredBytes int64 `json:"requiredBytes"`
}

// Reserve before starting a batch. Encoder sizes are unknown, so use twice the
// source for proposed output, an additional output copy, and original backups.
// Reservations are conservative planning estimates, not codec size guarantees.
func (s Store) Preflight(sources []models.File, apply bool) (DiskReservation, error) {
	var ret DiskReservation
	directories := map[string]bool{s.Root: true}
	for _, source := range sources {
		if source == nil {
			continue
		}
		size := source.Base().Size
		if size <= 0 {
			continue
		}
		if size > math.MaxInt64/6-ret.SourceBytes {
			return ret, fmt.Errorf("batch size exceeds disk reservation limits")
		}
		ret.SourceBytes += size
		if apply {
			directories[filepath.Dir(source.Base().Path)] = true
		}
	}
	ret.OutputBytes, ret.StagingBytes = 2*ret.SourceBytes, 2*ret.SourceBytes
	if apply {
		ret.BackupBytes = ret.SourceBytes
	}
	ret.RequiredBytes = ret.OutputBytes + ret.StagingBytes + ret.BackupBytes
	for directory := range directories {
		if err := checkDisk(directory, ret.RequiredBytes); err != nil {
			return ret, err
		}
	}
	return ret, nil
}

// SampleMeasurement is one encoded sample of a savings estimate.
type SampleMeasurement struct {
	Status string `json:"status"`
	// Reason explains a skipped sample, such as an output that was not smaller.
	Reason string `json:"reason,omitempty"`
	Result Result `json:"result"`
}

func (s Store) estimateDir() string { return filepath.Join(s.Root, "estimates") }

// MeasureSample encodes one file into a temporary folder, checks the output
// and deletes it again. The source and the library are never changed.
func (s Store) MeasureSample(ctx context.Context, fileID models.FileID, client Client, options Options, format Format, savings SavingsThresholds) (*SampleMeasurement, error) {
	if err := savings.Validate(); err != nil {
		return nil, err
	}
	before, _, err := s.conversionSource(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if before.Base().Size > math.MaxInt64/4 {
		return nil, fmt.Errorf("input exceeds disk reservation limits")
	}
	if err := checkDisk(s.estimateDir(), before.Base().Size*4); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(s.estimateDir(), "sample-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	output := filepath.Join(dir, "output."+format.Extension)
	result, err := client.Convert(ctx, before.Base().Path, output, options)
	if err != nil {
		return nil, err
	}
	stat, err := os.Lstat(output)
	if err != nil {
		return nil, err
	}
	if !stat.Mode().IsRegular() || result.Size <= 0 || result.Size != stat.Size() || result.Format != format.Extension || result.Width <= 0 || result.Height <= 0 || result.Frames <= 0 || result.Frames > 2147483647 {
		return nil, fmt.Errorf("encoder returned invalid output metadata")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m := &SampleMeasurement{Status: "verified", Result: result, Reason: savings.Reason(before.Base().Size, result.Size)}
	if m.Reason != "" {
		m.Status = "skipped"
	}
	return m, nil
}

// CleanEstimates removes sample outputs an interrupted estimate left behind.
// Call it only while no estimate is running.
func (s Store) CleanEstimates() error {
	return os.RemoveAll(s.estimateDir())
}

// removeLegacyTrials deletes the saved outputs of the conversion trials that
// earlier versions kept. They were copies; sources were never moved there.
func (s Store) removeLegacyTrials() error {
	err := os.RemoveAll(filepath.Join(s.Root, "trials"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
