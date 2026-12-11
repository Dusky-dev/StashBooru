// Package trash keeps deleted media and a snapshot of its metadata so it can
// be restored. Each entry is a folder under the store root holding a
// manifest and the moved files. Only folders with a valid manifest written by
// this package are ever listed or removed.
package trash

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	manifestName = "manifest.json"
	filesDir     = "files"
	magic        = "stashbooru-trash"
	version      = 1
)

// Kinds of trashed media.
const (
	KindImage = "image"
	KindScene = "scene"
)

// States of an entry.
const (
	// StatePending entries are being deleted; the transaction has not finished.
	StatePending = "pending"
	// StateReady entries can be restored.
	StateReady = "ready"
	// StateIncomplete entries lost one or more files while being moved; the
	// metadata can still be restored onto a file that is back in place.
	StateIncomplete = "incomplete"
)

// File is one media file of an entry. Stored is empty when the file was not
// deleted (the Image was removed but its file kept), in which case it is
// expected at Original.
type File struct {
	Original string `json:"original"`
	// Stored is relative to the entry folder, so a moved trash folder keeps
	// working.
	Stored string `json:"stored,omitempty"`
	// LeftAt is set when the move into the trash failed: the file stayed at
	// this absolute path (a .delete name or the native trash folder).
	LeftAt string `json:"left_at,omitempty"`
	Size   int64  `json:"size"`
}

// Entry is one trashed item.
type Entry struct {
	Magic     string          `json:"magic"`
	Version   int             `json:"version"`
	ID        string          `json:"id"`
	Kind      string          `json:"kind"`
	MediaID   int             `json:"media_id"`
	Title     string          `json:"title"`
	DeletedAt time.Time       `json:"deleted_at"`
	State     string          `json:"state"`
	Files     []File          `json:"files"`
	Snapshot  json.RawMessage `json:"snapshot"`
	// Thumbnail is a small preview inside the entry folder, saved at delete
	// time; entries without one fall back to the stored file.
	Thumbnail string `json:"thumbnail,omitempty"`
}

// Size is the bytes the entry's stored files take.
func (e *Entry) Size() int64 {
	var total int64
	for _, f := range e.Files {
		if f.Stored != "" && f.LeftAt == "" {
			total += f.Size
		}
	}
	return total
}

// Store is a trash folder.
type Store struct {
	Root string
}

var ErrNotFound = errors.New("trash entry not found")

func newID(now time.Time) (string, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return now.UTC().Format("20060102T150405") + "-" + hex.EncodeToString(b[:]), nil
}

func (s Store) dir(id string) (string, error) {
	if id == "" || strings.ContainsAny(id, `/\`) || id == "." || id == ".." {
		return "", ErrNotFound
	}
	return filepath.Join(s.Root, id), nil
}

// Create writes a pending entry for media about to be deleted.
func (s Store) Create(kind string, mediaID int, title string, snapshot any, now time.Time) (*Entry, error) {
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return nil, fmt.Errorf("encoding snapshot: %w", err)
	}
	id, err := newID(now)
	if err != nil {
		return nil, err
	}
	dir, _ := s.dir(id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("creating trash entry: %w", err)
	}
	e := &Entry{
		Magic: magic, Version: version, ID: id, Kind: kind, MediaID: mediaID, Title: title,
		DeletedAt: now.UTC(), State: StatePending, Snapshot: encoded,
	}
	if err := s.Save(e); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	return e, nil
}

// AddFile records a media file and returns where it will be stored, or
// records it as kept in place when stored is false.
func (s Store) AddFile(e *Entry, original string, size int64, stored bool) string {
	f := File{Original: original, Size: size}
	if stored {
		f.Stored = filepath.Join(filesDir, fmt.Sprintf("%d-%s", len(e.Files), filepath.Base(original)))
	}
	e.Files = append(e.Files, f)
	return s.StoredPath(e, f)
}

// StoredPath is where a file of the entry is now: its place in the entry
// folder, or where it was left when the move failed. Empty when the file was
// kept in place.
func (s Store) StoredPath(e *Entry, f File) string {
	if f.LeftAt != "" {
		return f.LeftAt
	}
	if f.Stored == "" || filepath.IsAbs(f.Stored) || strings.Contains(f.Stored, "..") {
		return ""
	}
	dir, err := s.dir(e.ID)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, f.Stored)
}

// thumbnailName is the only preview file name an entry may hold.
const thumbnailName = "thumbnail.jpg"

// SaveThumbnail copies a preview into the entry. It is best effort: a
// failure leaves the entry without a preview.
func (s Store) SaveThumbnail(e *Entry, source string) error {
	dir, err := s.dir(e.ID)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	return s.saveThumbnailData(e, dir, data)
}

// SaveThumbnailData writes preview bytes (a Video's cover) into the entry.
func (s Store) SaveThumbnailData(e *Entry, data []byte) error {
	dir, err := s.dir(e.ID)
	if err != nil {
		return err
	}
	return s.saveThumbnailData(e, dir, data)
}

// ThumbnailData reads the entry's saved preview, if any.
func (s Store) ThumbnailData(e *Entry) ([]byte, error) {
	dir, err := s.dir(e.ID)
	if err != nil || e.Thumbnail != thumbnailName {
		return nil, err
	}
	return os.ReadFile(filepath.Join(dir, thumbnailName))
}

func (s Store) saveThumbnailData(e *Entry, dir string, data []byte) error {
	if err := os.WriteFile(filepath.Join(dir, thumbnailName), data, 0644); err != nil {
		return err
	}
	e.Thumbnail = thumbnailName
	return nil
}

// PreviewPath is a file inside the entry folder to show for it: the saved
// thumbnail, else the first stored file. Never a path outside the folder.
func (s Store) PreviewPath(e *Entry) string {
	dir, err := s.dir(e.ID)
	if err != nil {
		return ""
	}
	if e.Thumbnail == thumbnailName {
		return filepath.Join(dir, thumbnailName)
	}
	return s.OriginalPath(e)
}

// OriginalPath is the first file the entry still holds, or "".
func (s Store) OriginalPath(e *Entry) string {
	for _, f := range e.Files {
		if f.LeftAt == "" {
			if p := s.StoredPath(e, f); p != "" {
				return p
			}
		}
	}
	return ""
}

// Save writes the entry's manifest atomically.
func (s Store) Save(e *Entry) error {
	dir, err := s.dir(e.ID)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, manifestName+".tmp")
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return fmt.Errorf("writing trash manifest: %w", err)
	}
	return os.Rename(tmp, filepath.Join(dir, manifestName))
}

// Finish marks a committed entry ready, or incomplete if a stored file did
// not arrive. Set LeftAt first for files whose move failed.
func (s Store) Finish(e *Entry) error {
	e.State = StateReady
	for _, f := range e.Files {
		if f.Stored == "" {
			continue
		}
		if _, err := os.Stat(s.StoredPath(e, f)); err != nil {
			e.State = StateIncomplete
		}
	}
	return s.Save(e)
}

func (s Store) read(id string) (*Entry, error) {
	dir, err := s.dir(id)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var e Entry
	if err := json.Unmarshal(data, &e); err != nil || e.Magic != magic || e.ID != id {
		return nil, ErrNotFound
	}
	return &e, nil
}

// Get reads one entry.
func (s Store) Get(id string) (*Entry, error) {
	return s.read(id)
}

// List returns valid entries, newest first. Anything else in the root is
// ignored.
func (s Store) List() ([]*Entry, error) {
	items, err := os.ReadDir(s.Root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var ret []*Entry
	for _, item := range items {
		if !item.IsDir() {
			continue
		}
		e, err := s.read(item.Name())
		if err != nil {
			continue
		}
		ret = append(ret, e)
	}
	sort.Slice(ret, func(i, j int) bool {
		if ret[i].DeletedAt.Equal(ret[j].DeletedAt) {
			return ret[i].ID > ret[j].ID
		}
		return ret[i].DeletedAt.After(ret[j].DeletedAt)
	})
	return ret, nil
}

// Remove permanently deletes an entry and its stored files.
func (s Store) Remove(id string) error {
	if _, err := s.read(id); err != nil {
		return err
	}
	dir, _ := s.dir(id)
	return os.RemoveAll(dir)
}

// Discard removes an entry whose deletion was rolled back. Its files were
// never moved, so only the manifest folder goes.
func (s Store) Discard(e *Entry) error {
	return s.Remove(e.ID)
}

// Usage is the bytes all entries' stored files take.
func (s Store) Usage() (int64, error) {
	entries, err := s.List()
	if err != nil {
		return 0, err
	}
	var total int64
	for _, e := range entries {
		total += e.Size()
	}
	return total, nil
}

// Purge removes entries deleted longer ago than retention (if positive),
// then the oldest entries while the total is over maxBytes (0 or more; -1
// means no size limit).
// The newest entry is never removed for size, so a single item larger than
// the limit stays until it ages out. Pending entries are left alone unless
// they are past retention.
func (s Store) Purge(now time.Time, retention time.Duration, maxBytes int64) ([]*Entry, error) {
	entries, err := s.List()
	if err != nil {
		return nil, err
	}
	var removed []*Entry
	var kept []*Entry
	for _, e := range entries {
		if retention > 0 && now.Sub(e.DeletedAt) > retention {
			if err := s.Remove(e.ID); err != nil {
				return removed, err
			}
			removed = append(removed, e)
			continue
		}
		kept = append(kept, e)
	}
	if maxBytes < 0 {
		return removed, nil
	}
	var total int64
	for _, e := range kept {
		total += e.Size()
	}
	// kept is newest first; drop from the end, never index 0.
	for i := len(kept) - 1; i > 0 && total > maxBytes; i-- {
		e := kept[i]
		if e.State == StatePending {
			continue
		}
		if err := s.Remove(e.ID); err != nil {
			return removed, err
		}
		total -= e.Size()
		removed = append(removed, e)
	}
	return removed, nil
}
