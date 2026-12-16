package mediaconvert

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/stashapp/stash/pkg/models"
)

// djxlCommand is the JPEG XL decoder used to rebuild originals. Tests point
// it at a fake.
var djxlCommand = "djxl"

// errNoDJXL means the original can only be rebuilt with the JPEG XL tools.
var errNoDJXL = errors.New("restoring this original needs djxl from the JPEG XL tools (libjxl-tools); install it and try again")

// A lossless JPEG to JPEG XL conversion keeps the JPEG's bitstream inside the
// JXL file, and djxl rebuilds the original byte for byte. Such conversions
// keep no copy of the original in the restore cache: it is rebuilt when the
// conversion is undone, and checked against the original's MD5.

// reconstructJPEG writes the JPEG stored inside jxlPath to output.
func reconstructJPEG(ctx context.Context, jxlPath, output string) error {
	djxl, err := exec.LookPath(djxlCommand)
	if err != nil {
		return errNoDJXL
	}
	cmd := exec.CommandContext(ctx, djxl, jxlPath, output)
	configureProcess(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(output)
		return fmt.Errorf("djxl: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// canReconstructOriginal reports whether staged, a finished JPEG XL output,
// rebuilds the JPEG with MD5 checksum exactly. It uses dir for scratch space.
func canReconstructOriginal(ctx context.Context, before models.File, staged, dir, checksum string) bool {
	if before == nil || SourceFormat(before) != "jpeg" || !strings.EqualFold(filepath.Ext(staged), ".jxl") {
		return false
	}
	out := filepath.Join(dir, "reconstructed.jpg")
	defer os.Remove(out)
	if err := reconstructJPEG(ctx, staged, out); err != nil {
		return false
	}
	return matches(out, checksum)
}

// reconstructOnly reports whether the record's original lives only inside its
// active JPEG XL file, with no copy in the restore cache.
func (r *Record) reconstructOnly() bool {
	return r.ReconstructJPEG && r.Status == "complete"
}

// materializeOriginal puts the original back in the restore cache by
// rebuilding it from the active JPEG XL file.
func (s Store) materializeOriginal(ctx context.Context, r *Record) error {
	beforeHash := r.Before.File().Base().Fingerprints.GetString("md5")
	if matches(s.backup(r.ID), beforeHash) {
		return nil
	}
	after := r.After.File().Base()
	if !matches(after.Path, after.Fingerprints.GetString("md5")) {
		return fmt.Errorf("converted file is no longer active or has changed; restore the latest conversion first")
	}
	if _, err := os.Lstat(s.backup(r.ID)); err == nil {
		return fmt.Errorf("cached version is occupied or corrupted: %s", s.backup(r.ID))
	}
	tmp := filepath.Join(s.Root, r.ID+".reconstructing.jpg")
	_ = os.Remove(tmp)
	if err := reconstructJPEG(ctx, after.Path, tmp); err != nil {
		return err
	}
	if !matches(tmp, beforeHash) {
		_ = os.Remove(tmp)
		return fmt.Errorf("the original rebuilt from the JPEG XL file does not match its checksum; no files changed")
	}
	if err := os.Rename(tmp, s.backup(r.ID)); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	syncDir(s.Root)
	return nil
}

// dropRebuildableOriginal removes the cached original of a completed lossless
// JPEG conversion; it can be rebuilt from the active file.
func (s Store) dropRebuildableOriginal(r *Record) error {
	if !r.reconstructOnly() {
		return nil
	}
	after := r.After.File().Base()
	if !matches(after.Path, after.Fingerprints.GetString("md5")) {
		return nil
	}
	if err := os.Remove(s.backup(r.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
