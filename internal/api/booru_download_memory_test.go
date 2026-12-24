//go:build integration

package api

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stashapp/stash/pkg/booru"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stretchr/testify/require"
)

func TestBooruReviewRemembersDownloads(t *testing.T) {
	repo := p07Fixture(t)
	source, other := booru.Defaults()[0], booru.Defaults()[2]
	rs := booruBrowserRoutes{configPath: t.TempDir(), repository: repo, downloadIndex: newBooruDownloadIndex()}
	page := source.URL + "/posts/1"
	receipt := func(id, url, imageID string) booruDownloadReceipt {
		return booruDownloadReceipt{
			Source: source.Public(), Post: booru.Post{ID: id, PostURL: url, Filename: id + ".png", Bytes: 9},
			// The library file was converted, so no MD5 of the site matches it.
			OriginalMD5: "11111111111111111111111111111111", OutputMD5: "22222222222222222222222222222222",
			Library: &booruLibraryResult{Kind: "image", ID: imageID, Path: "/library/" + id + ".jxl", Converted: true},
		}
	}
	require.NoError(t, rs.saveDownloadReceipt(receipt("1", page, "1")))
	require.NoError(t, rs.saveDownloadReceipt(receipt("a2", page, "1")))

	// A restarted server knows them again from the saved records.
	rs.downloadIndex = newBooruDownloadIndex()
	post := booruReviewPost{ID: "1", MD5: "11111111111111111111111111111111", URL: page}
	require.True(t, b02Read(t, rs, source, post)[0].DownloadsPending)
	rs.loadDownloadIndex(context.Background())
	rows := b02Read(t, rs, source, post, booruReviewPost{ID: "3", URL: source.URL + "/posts/3"})
	require.False(t, rows[0].DownloadsPending)
	require.Empty(t, rows[0].Matches)
	require.Len(t, rows[0].Downloads, 2)
	require.Equal(t, "1", rows[0].Downloads[0].ID)
	require.Equal(t, "a2", rows[0].Downloads[1].ID)
	require.Equal(t, booruSavedInLibrary, rows[0].Downloads[0].Status)
	require.Empty(t, rows[1].Downloads)
	require.Empty(t, b02Read(t, rs, other, booruReviewPost{ID: "1"})[0].Downloads, "the same ID on another site is another post")

	// A finished download is known at once; a failed import is not a download.
	require.NoError(t, rs.saveDownloadReceipt(receipt("3", source.URL+"/posts/3", "1")))
	failed := receipt("4", source.URL+"/posts/4", "")
	failed.Library = nil
	require.NoError(t, rs.saveDownloadReceipt(failed))
	rows = b02Read(t, rs, source, booruReviewPost{ID: "3"}, booruReviewPost{ID: "4"})
	require.Len(t, rows[0].Downloads, 1)
	require.Empty(t, rows[1].Downloads)

	// Deleting the image from the library keeps the memory, without a link.
	require.NoError(t, repo.WithTxn(context.Background(), func(ctx context.Context) error { return repo.Image.Destroy(ctx, 1) }))
	require.Equal(t, booruSavedRemoved, b02Read(t, rs, source, post)[0].Downloads[0].Status)
}

func TestBooruReviewFindsOwnDownloadBeforeIndexIsRead(t *testing.T) {
	source := booru.Defaults()[0]
	rs := booruBrowserRoutes{configPath: t.TempDir(), downloadIndex: newBooruDownloadIndex()}
	saved := booruDownloadReceipt{Source: source.Public(), Post: booru.Post{ID: "1"}, Library: &booruLibraryResult{Kind: "scene", ID: "5"}}
	require.NoError(t, rs.saveDownloadReceipt(saved))
	path := filepath.Join(rs.configPath, "booru-download-history", receiptName(source.Instance(), "1"))
	_, err := os.Stat(path)
	require.NoError(t, err)
	rs.downloadIndex = newBooruDownloadIndex()
	rows := []booruReviewItem{{BooruReviewState: models.BooruReviewState{PostID: "1"}}}
	rs.attachSavedDownloads(context.Background(), source, []booruReviewPost{{ID: "1"}}, rows)
	require.True(t, rows[0].DownloadsPending)
	require.Len(t, rows[0].Downloads, 1)
	require.Equal(t, "5", rows[0].Downloads[0].LibraryID)

	// A record changed while the first read runs is not replaced by its old copy.
	saved.Library.ID = "6"
	rs.downloadIndex.update(receiptName(source.Instance(), "1"), saved)
	rs.loadDownloadIndex(context.Background())
	require.Equal(t, "6", rs.downloadIndex.forPost(receiptName(source.Instance(), "1"), "")[0].LibraryID)
}

func TestBooruRepeatedDownloadKeepsMemory(t *testing.T) {
	source := booru.Defaults()[0]
	rs := booruBrowserRoutes{configPath: t.TempDir(), downloadIndex: newBooruDownloadIndex()}
	first := booruDownloadReceipt{Source: source.Public(), Post: booru.Post{ID: "a1", PostURL: "https://pawchive.pw/a"}, Library: &booruLibraryResult{Kind: "image", ID: "5"}}
	require.NoError(t, rs.saveDownloadReceipt(first))
	// Another post with the same shared file is downloaded, and its import fails.
	repeat := booruDownloadReceipt{Source: source.Public(), Post: booru.Post{ID: "a1", PostURL: "https://pawchive.pw/b"}}
	require.NoError(t, rs.saveDownloadReceipt(repeat))
	for _, page := range []string{"https://pawchive.pw/a", "https://pawchive.pw/b"} {
		found := rs.downloadIndex.forPost("", page)
		require.Len(t, found, 1, page)
		require.Equal(t, "5", found[0].LibraryID)
	}
	// Once imported, the new item replaces the old one.
	repeat.Library = &booruLibraryResult{Kind: "image", ID: "6"}
	require.NoError(t, rs.saveDownloadReceipt(repeat))
	require.Equal(t, "6", rs.downloadIndex.forPost("", "https://pawchive.pw/a")[0].LibraryID)
}

func TestBooruPageKeyIgnoresXAccountName(t *testing.T) {
	want := booruPageKey("https://x.com/i/web/status/12")
	require.Equal(t, want, booruPageKey("https://x.com/old/status/12"))
	require.Equal(t, want, booruPageKey("https://twitter.com/new/status/12"))
	require.NotEqual(t, want, booruPageKey("https://x.com/old/status/123"))
	require.Equal(t, "https://danbooru.donmai.us/posts/1", booruPageKey("https://danbooru.donmai.us/posts/1"))
}

func TestBooruArchiveMemberIDSurvivesRestart(t *testing.T) {
	source := booru.Defaults()[0]
	file := booruArchiveFile{Index: 3, Name: "set/01.png"}
	id := booruArchiveMemberID(source, "a1", file)
	require.True(t, booru.ValidPostID(id))
	require.Equal(t, id, booruArchiveMemberID(source, "a1", file))
	require.NotEqual(t, id, booruArchiveMemberID(source, "a2", file))
	file.Index = 4
	require.NotEqual(t, id, booruArchiveMemberID(source, "a1", file))
}
