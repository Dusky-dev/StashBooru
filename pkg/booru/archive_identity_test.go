package booru

import (
	"encoding/json"
	"testing"
)

const shardHash = "f4bef2ddffe854962eff7c645b72118a1d69a73c1ddad1f308e391e676292aac"

func TestCanonicalArchiveFilePath(t *testing.T) {
	for in, want := range map[string]string{
		"/2f4/be/" + shardHash + ".png":      "/f4/be/" + shardHash + ".png",
		"/1f4/be/" + shardHash + ".png":      "/f4/be/" + shardHash + ".png",
		"/data/2f4/be/" + shardHash + ".png": "/data/f4/be/" + shardHash + ".png",
		"/2f4/be/" + shardHash + ".png?f=a":  "/f4/be/" + shardHash + ".png?f=a",
		"/f4/be/" + shardHash + ".png":       "/f4/be/" + shardHash + ".png",  // legacy
		"/2f5/be/" + shardHash + ".png":      "/2f5/be/" + shardHash + ".png", // not the hash's folders
		"/2f4/bf/" + shardHash + ".png":      "/2f4/bf/" + shardHash + ".png",
		"/original.png":                      "/original.png",
		"https://mega.nz/file/abc#def":       "https://mega.nz/file/abc#def",
	} {
		if got := canonicalArchiveFilePath(in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

func TestMediaIdentityURL(t *testing.T) {
	legacy := "https://file.pawchive.pw/data/f4/be/" + shardHash + ".png"
	for _, in := range []string{
		legacy,
		"https://file.pawchive.pw/data/2f4/be/" + shardHash + ".png",
		"https://n3.pawchive.pw/data/1f4/be/" + shardHash + ".png",
	} {
		if got := MediaIdentityURL(in); got != legacy {
			t.Errorf("%s: got %s", in, got)
		}
	}
	// Other sites keep their URL, even with a lookalike path.
	other := "https://cdn.example.org/data/2f4/be/" + shardHash + ".png"
	if got := MediaIdentityURL(other); got != other {
		t.Error(got)
	}
}

// Pawchive's December 2026 sharded paths must give a post the same asset IDs
// as the legacy layout, or every old post is downloaded again.
func TestPawchiveShardedPathsKeepLegacyAssetIDs(t *testing.T) {
	const second = "54daa09053afc84d1a5cbbc1dcf2abb48a9ad16f9843a38566c07c89acec67da"
	parse := func(first, attachment string) Post {
		t.Helper()
		var raw object
		body := `{"id":"175611333","user":"194961034","service":"patreon",
		  "file":{"name":"a.png","path":"` + first + `"},
		  "attachments":[{"name":"a.png","path":"` + first + `"},{"name":"b.png","path":"` + attachment + `"}]}`
		if err := json.Unmarshal([]byte(body), &raw); err != nil {
			t.Fatal(err)
		}
		post, err := parseArchivePost(Source{ID: "pawchive", Engine: "pawchive", URL: "https://pawchive.pw", MediaHosts: []string{"file.pawchive.pw", "img.pawchive.pw"}}, raw)
		if err != nil {
			t.Fatal(err)
		}
		return post
	}
	legacy := parse("/f4/be/"+shardHash+".png", "/54/da/"+second+".png")
	sharded := parse("/2f4/be/"+shardHash+".png", "/254/da/"+second+".png")
	if len(legacy.Attachments) != 1 || len(sharded.Attachments) != 1 {
		t.Fatalf("duplicate file not folded: %d %d", len(legacy.Attachments), len(sharded.Attachments))
	}
	if legacy.ID != sharded.ID || legacy.Attachments[0].ID != sharded.Attachments[0].ID {
		t.Fatal("sharded paths changed asset IDs")
	}
	if len(legacy.Attachments[0].PreviousIDs) != 0 {
		t.Fatal("legacy attachment has previous IDs", legacy.Attachments[0].PreviousIDs)
	}
	previous := sharded.Attachments[0].PreviousIDs
	if len(previous) != 1 || previous[0] != stableAssetID("a", "patreon\x00194961034\x00175611333\x00/254/da/"+second+".png") {
		t.Fatal("sharded attachment does not remember its sharded ID", previous)
	}
	if MediaIdentityURL(sharded.OriginalURL) != legacy.OriginalURL {
		t.Fatal(sharded.OriginalURL, legacy.OriginalURL)
	}
}

func TestIsContentAddressedMediaURL(t *testing.T) {
	for in, want := range map[string]bool{
		"https://file.pawchive.pw/data/2f4/be/" + shardHash + ".png": true,
		"https://file.pawchive.pw/data/f4/be/" + shardHash + ".png":  true,
		"https://n3.pawchive.pw/data/1f4/be/" + shardHash + ".png":   true,
		"https://file.pawchive.pw/data/other.png":                    false,
		"https://cdn.example.org/data/f4/be/" + shardHash + ".png":   false,
	} {
		if got := IsContentAddressedMediaURL(in); got != want {
			t.Errorf("%s: %v", in, got)
		}
	}
}

func TestMediaIdentityURLVariantsCoverShards(t *testing.T) {
	legacy := "https://file.pawchive.pw/data/f4/be/" + shardHash + ".png"
	variants := MediaIdentityURLVariants(legacy)
	want := "https://file.pawchive.pw/data/2f4/be/" + shardHash + ".png"
	found := false
	for _, v := range variants {
		found = found || v == want
	}
	if variants[0] != legacy || !found || len(variants) != 11 {
		t.Fatal(variants)
	}
	if got := MediaIdentityURLVariants("https://cdn.example.org/a.png"); len(got) != 1 {
		t.Fatal(got)
	}
}
