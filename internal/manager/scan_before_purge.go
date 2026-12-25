package manager

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/job"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
)

// scanFirstFunc scans the library before missing files are purged, so that
// moved files are found and keep their entries. The returned guard covers what
// the scan could not see. The caller must check for cancellation.
type scanFirstFunc func(ctx context.Context, progress *job.Progress) (file.PurgeGuard, error)

// scanProblems records what a scan could not read.
type scanProblems struct {
	mu sync.Mutex
	// err is the first problem that left part of the library unscanned
	err error
	// unreadSizes are the sizes of files that were found but not processed
	unreadSizes map[int64]struct{}
}

func (p *scanProblems) incomplete(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err == nil {
		p.err = err
	}
}

func (p *scanProblems) unreadFile(size int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.unreadSizes == nil {
		p.unreadSizes = make(map[int64]struct{})
	}
	p.unreadSizes[size] = struct{}{}
}

// systemFolders are never readable or never hold library files, so failing to
// read one does not make a scan incomplete.
var systemFolders = map[string]struct{}{
	"lost+found":                {},
	"system volume information": {},
	"$recycle.bin":              {},
	".trashes":                  {},
	".spotlight-v100":           {},
	".fseventsd":                {},
	".documentrevisions-v100":   {},
	".temporaryitems":           {},
	"@eadir":                    {},
	"#recycle":                  {},
	"#snapshot":                 {},
}

func (p *scanProblems) walkError(path string, err error) {
	if _, found := systemFolders[strings.ToLower(filepath.Base(path))]; found {
		return
	}
	// A broken link points at nothing to scan; missingGuard keeps the entries behind it.
	if info, statErr := os.Lstat(path); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return
	}
	p.incomplete(fmt.Errorf("%s: %w", path, err))
}

// scanBeforePurge scans every library folder that can be reached. The whole
// library is scanned even if only some paths are purged, since a file may have
// moved out of them.
func (s *Manager) scanBeforePurge(ctx context.Context, progress *job.Progress) (file.PurgeGuard, error) {
	stashes := s.Config.GetStashPaths()

	var reachable []string
	for _, stash := range stashes {
		if err := checkLibraryFolder(stash.Path); err != nil {
			logger.Warnf("Library folder %s, so its missing files will be kept", err)
			continue
		}
		reachable = append(reachable, stash.Path)
	}

	// an empty list would scan everything
	if len(reachable) == 0 {
		return newMissingGuard(s.Config, nil), nil
	}

	if err := s.validateFFmpeg(); err != nil {
		return nil, fmt.Errorf("nothing was removed, because the library could not be scanned first: %w", err)
	}

	logger.Info("Scanning the library for moved files before removing missing ones")

	// new files are only generated for when first scanned, so use the saved scan options
	input := ScanMetadataInput{Paths: reachable}
	if defaults := s.Config.GetDefaultScanSettings(); defaults != nil {
		input.ScanMetadataOptions = *defaults
		input.Rescan = false
	} else {
		input.ScanGenerateCovers = true
	}

	taskQueue := s.startGenerateJob(ctx, "Generating for scanned files...")
	defer taskQueue.Close()

	scan := ScanJob{
		scanner:         s.makeScanner(false, time.Time{}),
		generateOptions: makeGenerateOptions(input),
		paths:           input.Paths,
		taskQueue:       taskQueue,
		subscriptions:   s.scanSubs,
	}
	if err := scan.Execute(ctx, progress); err != nil {
		return nil, fmt.Errorf("nothing was removed, because the scan for moved files failed: %w", err)
	}
	if job.IsCancelled(ctx) {
		return nil, nil
	}
	if err := scan.problems.err; err != nil {
		return nil, fmt.Errorf("nothing was removed, because the scan for moved files could not finish: %w", err)
	}

	// start counting again for the purge
	progress.Indefinite()
	progress.SetProcessed(0)

	return newMissingGuard(s.Config, scan.problems.unreadSizes), nil
}

// checkLibraryFolder returns an error if a library folder is missing,
// unreadable or empty. The folder a drive is mounted on usually stays behind,
// empty, when the drive is not connected.
func checkLibraryFolder(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("%q cannot be reached (%w)", path, err)
	}
	defer d.Close()

	if _, err := d.Readdirnames(1); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%q is empty, as if its drive is not connected", path)
		}
		return fmt.Errorf("%q cannot be read (%w)", path, err)
	}
	return nil
}

// missingGuard keeps entries whose files may still exist. Folders are checked
// again for every missing entry, since a drive can disconnect at any time.
type missingGuard struct {
	stashes     config.StashConfigs
	filter      file.PathFilter
	unreadSizes map[int64]struct{}
	warned      map[string]struct{}
}

func newMissingGuard(c *config.Config, unreadSizes map[int64]struct{}) *missingGuard {
	return &missingGuard{
		stashes:     c.GetStashPaths(),
		filter:      newVerifyFilter(c),
		unreadSizes: unreadSizes,
		warned:      make(map[string]struct{}),
	}
}

func (g *missingGuard) warnOnce(key, format string, args ...interface{}) {
	if _, found := g.warned[key]; !found {
		g.warned[key] = struct{}{}
		logger.Warnf(format, args...)
	}
}

func (g *missingGuard) KeepFile(ctx context.Context, f models.File) bool {
	base := f.Base()
	if base.ZipFile != nil {
		return g.keepZipEntry(ctx, base.Path, base.ZipFile.Base(), base.CreatedAt)
	}
	return g.keep(ctx, base.Path, base.CreatedAt) || g.mayBeUnread(base)
}

func (g *missingGuard) KeepFolder(ctx context.Context, f *models.Folder) bool {
	if f.ZipFile != nil {
		return g.keepZipEntry(ctx, f.Path, f.ZipFile.Base(), f.CreatedAt)
	}
	return g.keep(ctx, f.Path, f.CreatedAt)
}

// keep returns true if it is uncertain that path is gone. recorded is when its
// entry was created.
func (g *missingGuard) keep(ctx context.Context, path string, recorded time.Time) bool {
	stash := g.stashes.GetStashFromDirPath(path)
	if stash == nil {
		// no longer in the library, so nothing to wait for
		return false
	}

	info, err := os.Lstat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
		g.warnOnce(filepath.Dir(path), "Keeping missing entries in %q: %v", filepath.Dir(path), err)
		return true
	}
	if g.behindBrokenLink(stash.Path, path) {
		return true
	}

	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			if info, err = os.Stat(path); err != nil {
				return true
			}
		}
		// the path is there, so only remove it if it is excluded from the library
		return g.filter.Accept(ctx, path, info, "")
	}

	if err := checkLibraryFolder(stash.Path); err != nil {
		g.warnOnce(stash.Path, "Keeping missing entries: library folder %v", err)
		return true
	}
	return g.onUnmountedDrive(stash.Path, path, recorded)
}

// keepZipEntry is keep for a file or folder inside a zip file.
func (g *missingGuard) keepZipEntry(ctx context.Context, path string, zip *models.BaseFile, recorded time.Time) bool {
	zipInfo, err := os.Stat(zip.Path)
	if err != nil {
		return g.keep(ctx, zip.Path, recorded) || g.mayBeUnread(zip)
	}
	if !g.keep(ctx, zip.Path, recorded) {
		return false
	}

	zipFS, err := (&file.OsFS{}).OpenZip(zip.Path, zipInfo.Size())
	if err != nil {
		g.warnOnce(zip.Path, "Keeping missing entries in %q: %v", zip.Path, err)
		return true
	}
	defer zipFS.Close()

	info, err := zipFS.Lstat(path)
	return err == nil && g.filter.Accept(ctx, path, info, zip.Path)
}

// behindBrokenLink returns true if path is, or is inside, a link whose target
// is missing, such as a link to a drive that is not connected.
func (g *missingGuard) behindBrokenLink(root, path string) bool {
	for p := path; p != root && fsutil.IsPathInDir(root, p); p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			g.warnOnce(p, "Keeping missing entries in %q: the link's target cannot be reached", p)
			return true
		}
	}
	return false
}

// onUnmountedDrive returns true if the missing path was on a drive mounted
// somewhere below the library folder. The empty folder left behind then last
// changed before the entry was recorded. Removing a file from a folder changes
// the folder, so an emptied one is newer.
func (g *missingGuard) onUnmountedDrive(root, path string, recorded time.Time) bool {
	for p := filepath.Dir(path); p != root && fsutil.IsPathInDir(root, p); p = filepath.Dir(p) {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if !info.ModTime().Before(recorded) || checkLibraryFolder(p) == nil {
			return false
		}
		g.warnOnce(p, "Keeping missing entries in %q: it is empty, as if its drive is not connected", p)
		return true
	}
	return false
}

// mayBeUnread returns true if a file of the same size could not be scanned,
// since that file may be the new location of f.
func (g *missingGuard) mayBeUnread(f *models.BaseFile) bool {
	if _, found := g.unreadSizes[f.Size]; !found {
		return false
	}
	if _, err := os.Lstat(f.Path); err == nil {
		// not moved
		return false
	}

	g.warnOnce(f.Path, "Keeping missing file %q: a file of the same size could not be scanned and may be its new location", f.Path)
	return true
}
