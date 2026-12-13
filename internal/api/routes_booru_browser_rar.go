package api

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"sync"

	"github.com/nwaples/rardecode/v2"
)

// RAR/CBR files use the same server-issued media keys, download limits,
// inflation semaphore and verified image/video response path as ZIP and 7z.
// The reader is pure Go (BSD-2-Clause rardecode); no unrar executable runs and
// nothing is written to disk. Encrypted entries are skipped, and encrypted
// headers and split volumes fail.
const (
	// RAR5's default dictionary is 32 MiB. Non-solid entries never allocate
	// more than their own size; this caps forged solid dictionaries.
	booruRarMaxDictionary = 64 << 20
	booruRarListingCache  = 8
)

var (
	booruRarSignature4 = []byte("Rar!\x1a\x07\x00")
	booruRarSignature5 = []byte("Rar!\x1a\x07\x01\x00")
)

func isBooruRarFormat(format string) bool {
	return strings.EqualFold(format, "rar") || strings.EqualFold(format, "cbr")
}

func newBooruRarReader(data []byte) (*rardecode.Reader, error) {
	return rardecode.NewReader(bytes.NewReader(data), rardecode.MaxDictionarySize(booruRarMaxDictionary))
}

type booruRarListingKey struct {
	Sum      [sha256.Size]byte
	MaxBytes int64
}

// Listing a solid RAR decodes every earlier member, so the result is cached
// for the same bytes and limit. Each archive request lists more than once.
var booruRarListings = struct {
	sync.Mutex
	entries map[booruRarListingKey]booruArchiveListing
	order   []booruRarListingKey
}{entries: map[booruRarListingKey]booruArchiveListing{}}

func cachedBooruRarListing(key booruRarListingKey) (booruArchiveListing, bool) {
	booruRarListings.Lock()
	defer booruRarListings.Unlock()
	listing, ok := booruRarListings.entries[key]
	if ok {
		// Never nil: the UI reads files.length, and JSON null crashed it.
		listing.Files = append([]booruArchiveFile{}, listing.Files...)
	}
	return listing, ok
}

func storeBooruRarListing(key booruRarListingKey, listing booruArchiveListing) {
	booruRarListings.Lock()
	defer booruRarListings.Unlock()
	if _, ok := booruRarListings.entries[key]; ok {
		return
	}
	if len(booruRarListings.order) >= booruRarListingCache {
		delete(booruRarListings.entries, booruRarListings.order[0])
		booruRarListings.order = booruRarListings.order[1:]
	}
	listing.Files = append([]booruArchiveFile{}, listing.Files...)
	booruRarListings.entries[key] = listing
	booruRarListings.order = append(booruRarListings.order, key)
}

func indexBooruRarWithLimit(data []byte, maxBytes int64) (booruArchiveListing, error) {
	listing := booruArchiveListing{Files: []booruArchiveFile{}}
	if maxBytes < 1 || maxBytes > booruHardMaxFileSizeMiB<<20 ||
		len(data) < len(booruRarSignature5) || int64(len(data)) > maxBytes ||
		(!bytes.HasPrefix(data, booruRarSignature4) && !bytes.HasPrefix(data, booruRarSignature5)) {
		return listing, fmt.Errorf("invalid RAR archive or archive exceeds the size limit")
	}
	key := booruRarListingKey{Sum: sha256.Sum256(data), MaxBytes: maxBytes}
	if cached, ok := cachedBooruRarListing(key); ok {
		return cached, nil
	}
	reader, err := newBooruRarReader(data)
	if err != nil {
		return listing, fmt.Errorf("provider did not return a readable RAR archive: %w", err)
	}
	totalCap := uint64(maxBytes) * booruSevenZipTotalMaxMultiplier
	var decodedBytes uint64
	encrypted := 0
	for i := 0; ; i++ {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return listing, fmt.Errorf("provider did not return a readable, unencrypted, single-volume RAR archive: %w", err)
		}
		if i >= booruArchiveMaxFiles {
			return listing, fmt.Errorf("RAR archive contains too many entries")
		}
		if header.UnKnownSize || header.UnPackedSize < 0 {
			return listing, fmt.Errorf("RAR archive has an entry of unknown size")
		}
		size := uint64(header.UnPackedSize)
		// Reaching the next member of a solid archive decodes this one, and
		// the archive-level solid flag is not exposed, so cap all members.
		// Images and videos barely compress, so real attachments stay far
		// below this.
		if decodedBytes+size > totalCap {
			return listing, fmt.Errorf("RAR archive expands to more than %d times the size limit", booruSevenZipTotalMaxMultiplier)
		}
		decodedBytes += size
		if header.Encrypted {
			encrypted++
		}
		if header.IsDir || header.Encrypted || header.LinkType != 0 ||
			!header.Mode().IsRegular() || size == 0 || size > uint64(maxBytes) ||
			!validBooruSevenZipName(header.Name) || len(listing.Files) >= booruArchiveMaxMedia {
			listing.Skipped++
			continue
		}
		listing.Files = append(listing.Files, booruArchiveFile{
			Index: i, Name: header.Name, Bytes: size,
			Format: strings.TrimPrefix(strings.ToLower(path.Ext(header.Name)), "."),
		})
	}
	if len(listing.Files) == 0 && encrypted > 0 {
		return listing, fmt.Errorf("this RAR archive is password-protected; open the remote post")
	}
	storeBooruRarListing(key, listing)
	return listing, nil
}

// RAR is sequential: opening a member re-reads the in-memory archive up to
// that index. Callers only pass indices from a validated listing.
func openBooruRarEntry(data []byte, listing booruArchiveListing, index int) (io.ReadCloser, error) {
	listed := false
	for _, file := range listing.Files {
		if file.Index == index {
			listed = true
			break
		}
	}
	if !listed {
		return nil, fmt.Errorf("invalid archive media index")
	}
	reader, err := newBooruRarReader(data)
	if err != nil {
		return nil, err
	}
	for i := 0; i <= index; i++ {
		if _, err := reader.Next(); err != nil {
			return nil, fmt.Errorf("cannot reach RAR archive entry: %w", err)
		}
	}
	return io.NopCloser(reader), nil
}
