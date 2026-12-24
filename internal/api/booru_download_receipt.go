package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stashapp/stash/pkg/booru"
	"github.com/stashapp/stash/pkg/mediaconvert"
)

type booruDownloadReceipt struct {
	AssetHash              string              `json:"assetHash,omitempty"`
	Template               string              `json:"template,omitempty"`
	Source                 booru.PublicSource  `json:"source"`
	Post                   booru.Post          `json:"post"`
	Directory              string              `json:"directory"`
	SavedPath              string              `json:"savedPath"`
	OriginalMD5            string              `json:"originalMD5"`
	OutputMD5              string              `json:"outputMD5"`
	Convert                bool                `json:"convert"`
	AutoTagged             bool                `json:"autoTagged,omitempty"`
	LegacyFilenameMigrated bool                `json:"legacyFilenameMigrated,omitempty"`
	Library                *booruLibraryResult `json:"library,omitempty"`
	// DownloadedAt is empty in receipts written before 1.71.3.
	DownloadedAt string `json:"downloadedAt,omitempty"`
	// PreviousLibrary keeps an earlier download's result until a repeated
	// download is imported, so a failed repeat does not forget the first.
	// Retries never use it: Library alone describes this receipt's file.
	PreviousLibrary *booruLibraryResult `json:"previousLibrary,omitempty"`
	// OtherPages are further posts with the same file, such as Pawchive
	// posts that share one Dropbox or MEGA link.
	OtherPages []string `json:"otherPages,omitempty"`
}

func receiptName(instance, id string) string { return instance + "-" + id + ".json" }

func booruAssetHash(originalURL string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(originalURL)))
}

// receiptMatchesAsset reports whether a receipt's asset hash names this
// original. Receipts written before an archive changed its file URLs (and
// those written while the new URLs were still hashed as-is) both match.
func receiptMatchesAsset(assetHash, originalURL string) bool {
	if assetHash == booruAssetHash(originalURL) {
		return true
	}
	return slices.ContainsFunc(booru.MediaIdentityURLVariants(originalURL), func(value string) bool {
		return assetHash == booruAssetHash(value)
	})
}

const booruReceiptPageLimit = 50

func (r *booruDownloadReceipt) addPage(page string) {
	if page != "" && page != r.Post.PostURL && !slices.Contains(r.OtherPages, page) && len(r.OtherPages) < booruReceiptPageLimit {
		r.OtherPages = append(r.OtherPages, page)
	}
}

// keepHistory carries over what a receipt about to be replaced remembers.
func (r *booruDownloadReceipt) keepHistory(old booruDownloadReceipt) {
	r.OtherPages = slices.Clone(r.OtherPages)
	for _, page := range append([]string{old.Post.PostURL}, old.OtherPages...) {
		r.addPage(page)
	}
	switch {
	case r.Library.registered():
		r.PreviousLibrary = nil
	case old.Library.registered():
		r.PreviousLibrary = old.Library
	case r.PreviousLibrary == nil:
		r.PreviousLibrary = old.PreviousLibrary
	}
}

func (rs booruBrowserRoutes) saveDownloadReceipt(value booruDownloadReceipt) error {
	dir := filepath.Join(rs.configPath, "booru-download-history")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if value.Post.OriginalURL != "" {
		value.AssetHash = booruAssetHash(booru.MediaIdentityURL(value.Post.OriginalURL))
	}
	name := receiptName(value.Source.Instance, value.Post.ID)
	if old, ok := readIdentityReceipt(filepath.Join(dir, name)); ok {
		value.keepHistory(old)
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return rs.writeDownloadReceipt(name, data)
}

// A receipt is written as soon as the original is saved, before native scan.
func (r *booruDownloadReceipt) fileForRetry() (string, string) {
	if r.Library != nil {
		if r.Library.Path != "" {
			return r.Library.Path, r.OutputMD5
		}
		// Old scan failures could record an empty Library result. Only use the
		// original when there is no evidence of a registered or converted file.
		if r.Library.ID != "" || r.Library.Converted || r.OutputMD5 != "" {
			return "", ""
		}
	}
	return r.SavedPath, r.OriginalMD5
}

func (rs booruBrowserRoutes) reusableDownloadReceipt(destination string, source booru.Source, post booru.Post, convert bool, templates ...string) *booruDownloadReceipt {
	for _, id := range append([]string{post.ID}, post.PreviousIDs...) {
		if receipt := rs.reusableDownloadReceiptForID(id, destination, source, post, templates...); receipt != nil {
			// A receipt found under a previous ID is saved again under the
			// current one.
			receipt.Post.ID = post.ID
			return receipt
		}
	}
	// Posts restored without reparsing (favorites) carry no previous IDs, so
	// for content-addressed archive files look for any receipt of this site
	// whose asset hash names the same file.
	if !booru.IsContentAddressedMediaURL(post.OriginalURL) {
		return nil
	}
	prefix := source.Instance() + "-"
	entries, err := os.ReadDir(filepath.Join(rs.configPath, "booru-download-history"))
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".json")
		if id == post.ID || slices.Contains(post.PreviousIDs, id) {
			continue
		}
		if receipt := rs.reusableDownloadReceiptForID(id, destination, source, post, templates...); receipt != nil {
			receipt.Post.ID = post.ID
			return receipt
		}
	}
	return nil
}

func (rs booruBrowserRoutes) reusableDownloadReceiptForID(id, destination string, source booru.Source, post booru.Post, templates ...string) *booruDownloadReceipt {
	if id == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(rs.configPath, "booru-download-history", receiptName(source.Instance(), id)))
	if err != nil || len(data) > 64<<10 {
		return nil
	}
	var receipt booruDownloadReceipt
	if json.Unmarshal(data, &receipt) != nil || receipt.Directory != destination || receipt.Source.Instance != source.Instance() || receipt.Post.ID != id || (post.MD5 != "" && post.MD5 != receipt.OriginalMD5) {
		return nil
	}
	template := ""
	if len(templates) > 0 {
		template = templates[0]
	}
	if receipt.Template != template || (receipt.AssetHash != "" && !receiptMatchesAsset(receipt.AssetHash, post.OriginalURL)) || (receipt.AssetHash == "" && post.MD5 == "") {
		return nil
	}
	path, expectedMD5 := receipt.fileForRetry()
	if path == "" || expectedMD5 == "" {
		return nil
	}
	if dir, err := rs.destination(filepath.Dir(path)); err != nil || (dir != destination && !strings.HasPrefix(dir, destination+string(filepath.Separator))) {
		return nil
	}
	stat, err := os.Lstat(path)
	if err != nil || !stat.Mode().IsRegular() || stat.Size() > 256<<20 {
		return nil
	}
	actual, err := mediaconvert.MD5(path)
	if err != nil || actual != expectedMD5 {
		return nil
	}
	return &receipt
}
func publishBooruFile(ctx context.Context, source, directory, instance, id, hash, extension string) (string, error) {
	return publishNamedBooruFile(ctx, source, directory, "booru-"+instance[:12]+"-"+id+"-"+hash+"."+extension, hash)
}
func publishNamedBooruFile(ctx context.Context, source, directory, filename, hash string) (string, error) {
	destination := filepath.Join(directory, filename)
	if stat, err := os.Lstat(destination); err == nil {
		if stat.Mode().IsRegular() {
			if actual, err := mediaconvert.MD5(destination); err == nil && actual == hash {
				return destination, nil
			}
		}
		return "", fmt.Errorf("destination already exists with different bytes; it was not overwritten: %w", os.ErrExist)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	in, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer in.Close()
	stage, err := os.CreateTemp(directory, ".stash-booru-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(stage.Name())
	defer stage.Close()
	if _, err = io.Copy(stage, in); err != nil {
		return "", err
	}
	if err = stage.Sync(); err != nil {
		return "", err
	}
	if err = stage.Close(); err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	// Hard linking publishes atomically without overwriting a raced destination.
	if err = os.Link(stage.Name(), destination); err != nil {
		return "", fmt.Errorf("cannot publish without replacing an existing file: %w", err)
	}
	return destination, nil
}

func (rs booruBrowserRoutes) publishTemplatedBooruFile(ctx context.Context, staged, root string, source booru.Source, post booru.Post, hash, extension, format string) (string, error) {
	if format == "" {
		return publishBooruFile(ctx, staged, root, source.Instance(), post.ID, hash, extension)
	}
	for n := 0; n < 1000; n++ {
		relative, err := booru.RenderFilename(format, source, post, hash, extension, n)
		if err != nil {
			return "", err
		}
		parts := strings.Split(relative, "/")
		directory := root
		for _, part := range parts[:len(parts)-1] {
			directory = filepath.Join(directory, part)
			if err = os.Mkdir(directory, 0755); err != nil && !os.IsExist(err) {
				return "", err
			}
			stat, e := os.Lstat(directory)
			if e != nil || stat.Mode()&os.ModeSymlink != 0 {
				return "", fmt.Errorf("template folder must not be a symlink")
			}
			valid, e := rs.destination(directory)
			if e != nil || valid != directory {
				return "", fmt.Errorf("template folder is outside the selected library")
			}
		}
		if valid, e := rs.destination(directory); e != nil || valid != directory {
			return "", fmt.Errorf("template destination changed")
		}
		name := parts[len(parts)-1]
		if n > 0 && !strings.Contains(format, "%num%") {
			name = strings.TrimSuffix(name, "."+extension) + "_" + fmt.Sprint(n) + "." + extension
		}
		saved, err := publishNamedBooruFile(ctx, staged, directory, name, hash)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return saved, err
	}
	return "", fmt.Errorf("too many existing files for this filename template")
}
