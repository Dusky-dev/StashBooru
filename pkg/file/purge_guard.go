package file

import (
	"context"
	"path/filepath"

	"github.com/stashapp/stash/pkg/models"
)

// PurgeGuard protects missing files and folders from being purged when they
// may still exist, such as on a drive that is not connected.
type PurgeGuard interface {
	KeepFile(ctx context.Context, f models.File) bool
	KeepFolder(ctx context.Context, f *models.Folder) bool
}

// keptEntries asks the guard about each entry, and remembers the folders
// around kept entries so that they are kept as well.
type keptEntries struct {
	guard   PurgeGuard
	parents map[string]struct{}
}

func (k *keptEntries) keepFile(ctx context.Context, f models.File) bool {
	if k.guard == nil || !k.guard.KeepFile(ctx, f) {
		return false
	}
	k.rememberParents(f.Base().Path)
	return true
}

func (k *keptEntries) keepFolder(ctx context.Context, f *models.Folder) bool {
	if k.guard == nil || !k.guard.KeepFolder(ctx, f) {
		return false
	}
	k.rememberParents(f.Path)
	return true
}

func (k *keptEntries) rememberParents(path string) {
	if k.parents == nil {
		k.parents = make(map[string]struct{})
	}
	for p := filepath.Dir(path); ; p = filepath.Dir(p) {
		if _, found := k.parents[p]; found {
			return
		}
		k.parents[p] = struct{}{}
		if p == filepath.Dir(p) {
			return
		}
	}
}

// holdsKept returns true if a kept entry is somewhere inside the folder.
func (k *keptEntries) holdsKept(folder string) bool {
	_, found := k.parents[folder]
	return found
}
