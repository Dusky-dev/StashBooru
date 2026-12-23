package booru

import "testing"

func TestRatingFilterMatchesSourceHost(t *testing.T) {
	for url, want := range map[string]string{
		"https://Rule34.xxx":             "cat rating:safe",
		"https://www.safebooru.org":      "cat rating:safe",
		"https://notrule34.xxx.test.org": "cat rating:general",
		"https://gelbooru.com":           "cat rating:general",
	} {
		got, err := (Source{Engine: "gelbooru", URL: url}).filterQuery("cat", SearchOptions{Rating: "safe"})
		if err != nil || got != want {
			t.Errorf("%s: got %q, %v; want %q", url, got, err, want)
		}
	}
}
