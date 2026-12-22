package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stashapp/stash/pkg/booru"
	"github.com/stashapp/stash/pkg/mediaconvert"
)

func TestBooruSavedBlankSearchesRemainExecutable(t *testing.T) {
	for _, search := range []string{"?source=danbooru", "?source=danbooru&q=", "?source=danbooru&q=+++", "?source=pixiv", "?source=pixiv&q="} {
		t.Run(search, func(t *testing.T) {
			rs := booruBrowserRoutes{configPath: t.TempDir()}
			body := booruTestJSON(t, map[string]string{"action": "search", "name": "Recent", "search": search})
			w := httptest.NewRecorder()
			rs.UpdateBookmarks(w, toolRequest("POST", "/", string(body), "application/json"))
			var bookmarks booruBookmarks
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &bookmarks) != nil || len(bookmarks.Searches) != 1 {
				t.Fatal(w.Code, w.Body.String())
			}
			params, err := url.ParseQuery(strings.TrimPrefix(bookmarks.Searches[0].Search, "?"))
			if err != nil || !params.Has("q") || params.Get("q") != "" {
				t.Fatal("saved filter cannot execute", bookmarks, err)
			}
			data, err := os.ReadFile(filepath.Join(rs.configPath, "booru-bookmarks.json"))
			if err != nil || !strings.Contains(string(data), "q=") {
				t.Fatal("explicit blank query not persisted", string(data), err)
			}
			// Simulate a bookmark accepted by the previous version and a restart.
			legacy := booruTestJSON(t, booruBookmarks{Searches: []booruSavedSearch{{Name: "Recent", Search: search}}})
			if err := os.WriteFile(filepath.Join(rs.configPath, "booru-bookmarks.json"), legacy, 0600); err != nil {
				t.Fatal(err)
			}
			restarted := booruBrowserRoutes{configPath: rs.configPath}
			w = httptest.NewRecorder()
			restarted.Bookmarks(w, httptest.NewRequest("GET", "/", nil))
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &bookmarks) != nil || bookmarks.Searches[0].Search != "?q=&source="+params.Get("source") {
				t.Fatal("legacy filter lacks an explicit blank query", w.Code, w.Body.String())
			}
		})
	}
	for _, search := range []string{"?source=danbooru&q=&q=cat", "?source=danbooru&q=cat&q=", "?q=%0A", "?q=%00", "?q=" + strings.Repeat("+", 1025)} {
		if _, ok := normalizeSavedBooruSearch(search); ok {
			t.Fatal("invalid query normalized before validation", search)
		}
	}
	search, ok := normalizeSavedBooruSearch("?source=danbooru&favorites=1")
	if !ok || strings.Contains(search, "q=") {
		t.Fatal("favorites changed into a provider query", search)
	}
	search, ok = normalizeSavedBooruSearch("?source=danbooru&q=gallery&ai=hide")
	if !ok || !strings.Contains(search, "ai=hide") {
		t.Fatal("AI-generated visibility lost from saved search", search)
	}
	for _, invalid := range []string{
		"?source=danbooru&q=gallery&ai=show",
		"?source=danbooru&q=gallery&ai=hide&ai=hide",
	} {
		if _, ok := normalizeSavedBooruSearch(invalid); ok {
			t.Fatal("invalid or duplicate AI filter accepted", invalid)
		}
	}
}

func TestBooruBookmarksPersistGalleryAndRejectStaleSource(t *testing.T) {
	rs := booruBrowserRoutes{configPath: t.TempDir()}
	source := booru.Defaults()[0]
	post := publicBooruPost(source, booru.Post{ID: "123", OriginalURL: source.URL + "/one.jpg", Tags: []booru.Tag{{Name: "artist", Category: "artist"}}, Attachments: []booru.Post{{ID: "p" + strings.Repeat("a", 32), OriginalURL: source.URL + "/two.jpg"}}})
	write := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		rs.UpdateBookmarks(w, toolRequest("POST", "/", body, "application/json"))
		return w
	}
	if w := write(`{"action":"favorite","key":"` + post.MediaKey + `","favorite":true}`); w.Code != 200 || strings.Contains(w.Body.String(), "one.jpg") {
		t.Fatal(w.Code, w.Body.String())
	}
	rs = booruBrowserRoutes{configPath: rs.configPath}
	endpoint := "/?source=" + source.ID + "&instance=" + source.Instance() + "&page=1&limit=24"
	w := httptest.NewRecorder()
	rs.Favorites(w, httptest.NewRequest("GET", endpoint, nil))
	var result booru.Result
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Posts) != 1 || len(result.Posts[0].Attachments) != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "one.jpg") || strings.Contains(w.Body.String(), "two.jpg") {
		t.Fatal("original URLs leaked")
	}
	_, child, ok := rs.mediaSnapshot(result.Posts[0].Attachments[0].MediaKey)
	if !ok || child.OriginalURL != source.URL+"/two.jpg" || len(child.Tags) != 1 {
		t.Fatal("gallery snapshot lost")
	}
	if w = write(`{"action":"search","name":"Artist","search":"?source=danbooru&q=artist"}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	before, _ := os.ReadFile(filepath.Join(rs.configPath, "booru-bookmarks.json"))
	if w = write(`{"action":"search","name":"Broken","search":"https://evil.example.org"}`); w.Code != 400 {
		t.Fatal(w.Code)
	}
	after, _ := os.ReadFile(filepath.Join(rs.configPath, "booru-bookmarks.json"))
	if string(before) != string(after) {
		t.Fatal("invalid action damaged bookmarks")
	}
	if w = write(`{"action":"favorite","key":"expired","favorite":true}`); w.Code != 410 {
		t.Fatal(w.Code)
	}
	if err := os.WriteFile(filepath.Join(rs.configPath, "booru-browser.json"), []byte(`[{"id":"danbooru","disabled":true}]`), 0600); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	rs.Favorites(w, httptest.NewRequest("GET", endpoint, nil))
	if w.Code != 409 {
		t.Fatal("disabled source restored", w.Code)
	}
}
func TestBooruFilenamePublicationAndReceiptAssetBinding(t *testing.T) {
	root := t.TempDir()
	rs := booruBrowserRoutes{configPath: t.TempDir(), libraryRoots: func() []string { return []string{root} }}
	stage := filepath.Join(t.TempDir(), "input.png")
	if err := os.WriteFile(stage, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	hash, err := mediaconvert.MD5(stage)
	if err != nil {
		t.Fatal(err)
	}
	source := booru.Defaults()[0]
	post := booru.Post{ID: "123", OriginalURL: source.URL + "/one.png", Tags: []booru.Tag{{Name: "Artist", Category: "artist"}}}
	format := "%artist%/%id%.%ext%"
	first, err := rs.publishTemplatedBooruFile(context.Background(), stage, root, source, post, hash, "png", format)
	if err != nil || first != filepath.Join(root, "Artist", "123.png") {
		t.Fatal(first, err)
	}
	if err = os.WriteFile(first, []byte("other bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	second, err := rs.publishTemplatedBooruFile(context.Background(), stage, root, source, post, hash, "png", format)
	if err != nil || second != filepath.Join(root, "Artist", "123_1.png") {
		t.Fatal(second, err)
	}
	if err = rs.saveDownloadReceipt(booruDownloadReceipt{Source: source.Public(), Post: post, Directory: root, Template: format, OutputMD5: hash, Library: &booruLibraryResult{Path: second}}); err != nil {
		t.Fatal(err)
	}
	if rs.reusableDownloadReceipt(root, source, post, false, format) == nil {
		t.Fatal("nested receipt not reusable")
	}
	post.OriginalURL = source.URL + "/changed.png"
	if rs.reusableDownloadReceipt(root, source, post, false, format) != nil {
		t.Fatal("changed gallery file reused")
	}
	escape := filepath.Join(root, "escape")
	if os.Symlink(t.TempDir(), escape) == nil {
		if _, err = rs.publishTemplatedBooruFile(context.Background(), stage, root, source, post, hash, "png", "escape/%id%.%ext%"); err == nil {
			t.Fatal("symlink template accepted")
		}
	}
}

func TestBooruFavoriteMediaUsesCurrentAllowlist(t *testing.T) {
	source := booru.Defaults()[0]
	source.MediaHosts = nil
	post := publicBooruPost(source, booru.Post{ID: "123", OriginalURL: "https://old-cdn.example.org/full.jpg", PreviewURL: "https://old-cdn.example.org/preview.jpg", DirectPreviewURL: "https://old-cdn.example.org/preview.jpg"})
	if post.DownloadAvailable || post.PreviewURL != "" || post.DirectPreviewURL != "" {
		t.Fatal("obsolete allowlist survived restore", post)
	}
	for _, query := range []string{"?source=../bad&q=cat", "?source=danbooru&q=cat&limit=999", "?source=danbooru&q=cat&p.danbooru=751", "?source=danbooru&q=cat&rating=unsupported"} {
		if _, ok := normalizeSavedBooruSearch(query); ok {
			t.Fatal("invalid saved query", query)
		}
	}
}

func TestBooruFilenamePreferencesRejectInvalidReplacement(t *testing.T) {
	rs := booruBrowserRoutes{configPath: t.TempDir()}
	write := func(template string) *httptest.ResponseRecorder {
		body := booruTestJSON(t, map[string]any{"filenameTemplate": template})
		w := httptest.NewRecorder()
		rs.UpdateDownloadSettings(w, toolRequest("POST", "/", string(body), "application/json"))
		return w
	}
	if w := write("%artist%/%md5%.%ext%"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := write("../%id%.%ext%"); w.Code != 400 {
		t.Fatal("invalid template accepted", w.Code)
	}
	settings, err := rs.downloadSettings()
	if err != nil || settings.FilenameTemplate != "%artist%/%md5%.%ext%" {
		t.Fatal("invalid replacement damaged preferences", settings, err)
	}
}

// Pawchive added a shard digit to its file paths. Receipts written with the
// legacy URL, and receipts written under an attachment's sharded ID, must
// still stop a second download.
func TestBooruReceiptSurvivesPawchiveShardedPaths(t *testing.T) {
	const hash = "f4bef2ddffe854962eff7c645b72118a1d69a73c1ddad1f308e391e676292aac"
	root := t.TempDir()
	rs := booruBrowserRoutes{configPath: t.TempDir(), libraryRoots: func() []string { return []string{root} }}
	saved := filepath.Join(root, "post.converted-36ffd146.jxl")
	if err := os.WriteFile(saved, []byte("converted"), 0600); err != nil {
		t.Fatal(err)
	}
	outputMD5, err := mediaconvert.MD5(saved)
	if err != nil {
		t.Fatal(err)
	}
	var source booru.Source
	for _, candidate := range booru.Defaults() {
		if candidate.Engine == "pawchive" {
			source = candidate
		}
	}
	format := "%id%.%ext%"
	legacy := booru.Post{ID: "a1", OriginalURL: "https://file.pawchive.pw/data/f4/be/" + hash + ".png"}
	if err = rs.saveDownloadReceipt(booruDownloadReceipt{Source: source.Public(), Post: legacy, Directory: root, Template: format, OutputMD5: outputMD5, Library: &booruLibraryResult{Path: saved, Converted: true}}); err != nil {
		t.Fatal(err)
	}
	sharded := legacy
	sharded.OriginalURL = "https://file.pawchive.pw/data/2f4/be/" + hash + ".png"
	if rs.reusableDownloadReceipt(root, source, sharded, true, format) == nil {
		t.Fatal("legacy receipt ignored after Pawchive sharded its paths")
	}
	other := legacy
	other.OriginalURL = "https://file.pawchive.pw/data/2f4/be/" + strings.Repeat("0", 64) + ".png"
	if rs.reusableDownloadReceipt(root, source, other, true, format) != nil {
		t.Fatal("different file reused")
	}

	// An attachment first downloaded by 1.63.0: sharded ID, raw URL hash.
	firstSeen := booru.Post{ID: "a-sharded", OriginalURL: sharded.OriginalURL}
	data, err := json.Marshal(booruDownloadReceipt{AssetHash: booruAssetHash(sharded.OriginalURL), Source: source.Public(), Post: firstSeen, Directory: root, Template: format, OutputMD5: outputMD5, Library: &booruLibraryResult{Path: saved, Converted: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(rs.configPath, "booru-download-history", receiptName(source.Instance(), "a-sharded")), data, 0600); err != nil {
		t.Fatal(err)
	}
	current := booru.Post{ID: "a-legacy", PreviousIDs: []string{"a-sharded"}, OriginalURL: sharded.OriginalURL}
	receipt := rs.reusableDownloadReceipt(root, source, current, true, format)
	if receipt == nil || receipt.Post.ID != "a-legacy" {
		t.Fatal("receipt under the previous ID ignored", receipt)
	}

	// A favorite restored without reparsing has no previous IDs and may hold
	// the legacy URL; the receipt is found by its asset hash.
	favorite := booru.Post{ID: "a-favorite", OriginalURL: legacy.OriginalURL}
	if err = os.Remove(filepath.Join(rs.configPath, "booru-download-history", receiptName(source.Instance(), "a1"))); err != nil {
		t.Fatal(err)
	}
	receipt = rs.reusableDownloadReceipt(root, source, favorite, true, format)
	if receipt == nil || receipt.Post.ID != "a-favorite" {
		t.Fatal("receipt for the same Pawchive file ignored", receipt)
	}
	unrelated := booru.Post{ID: "a-other", OriginalURL: other.OriginalURL}
	if rs.reusableDownloadReceipt(root, source, unrelated, true, format) != nil {
		t.Fatal("receipt for another file reused")
	}
}
