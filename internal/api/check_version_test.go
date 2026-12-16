package api

import "testing"

func TestStashBooruReleaseVersion(t *testing.T) {
	for _, tc := range []struct {
		tag                      string
		draft, prerelease, valid bool
	}{
		{"stashbooru-v1.0.0", false, false, true}, {"stashbooru-v1.10.0", false, false, true},
		{"v0.30.0", false, false, false}, {"latest_develop", false, true, false},
		{"stashbooru-v1.1.0-rc.1", false, false, false}, {"stashbooru-v1.1.0", true, false, false},
		{"stashbooru-v1.1.0", false, true, false}, {"stashbooru-v01.0.0", false, false, false},
	} {
		_, err := stashBooruReleaseVersion(githubReleasesResponse{Tag_name: tc.tag, Draft: tc.draft, Prerelease: tc.prerelease})
		if (err == nil) != tc.valid {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

func TestReleaseDownloadURLPrefersArchive(t *testing.T) {
	asset := func(name string) githubAsset {
		return githubAsset{Name: name, Browser_download_url: "https://example.test/" + name}
	}
	withArchive := githubReleasesResponse{Html_url: "https://example.test/page", Assets: []githubAsset{asset("stash-linux"), asset("stash-linux.tar.xz"), asset("stash-win.exe"), asset("stash-win.zip"), asset("Stash.app.zip")}}
	rawOnly := githubReleasesResponse{Html_url: "https://example.test/page", Assets: []githubAsset{asset("stash-linux")}}

	for _, tc := range []struct {
		release githubReleasesResponse
		wanted  string
		want    string
	}{
		{withArchive, "stash-linux", "https://example.test/stash-linux.tar.xz"},
		{withArchive, "stash-win.exe", "https://example.test/stash-win.zip"},
		{withArchive, "Stash.app.zip", "https://example.test/Stash.app.zip"},
		{rawOnly, "stash-linux", "https://example.test/stash-linux"},
		{rawOnly, "stash-macos", "https://example.test/page"},
		{withArchive, "", "https://example.test/page"},
	} {
		if got := releaseDownloadURL(tc.release, tc.wanted); got != tc.want {
			t.Errorf("releaseDownloadURL(%q) = %q, want %q", tc.wanted, got, tc.want)
		}
	}
}
