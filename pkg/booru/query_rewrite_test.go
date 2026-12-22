package booru

import (
	"reflect"
	"testing"
)

func TestQueryRewrites(t *testing.T) {
	cases := []struct {
		query string
		want  []string
	}{
		{"kaguya shinomiya, black_shirt", []string{"kaguya_shinomiya black_shirt", "shinomiya_kaguya black_shirt"}},
		{"kaguya shinomiya", []string{"kaguya_shinomiya", "shinomiya_kaguya"}},
		{"kaguya shinomiya black_shirt", []string{"kaguya_shinomiya black_shirt", "shinomiya_kaguya black_shirt"}},
		{"black_shirt kaguya shinomiya rating:safe", []string{"black_shirt kaguya_shinomiya rating:safe", "black_shirt shinomiya_kaguya rating:safe"}},
		{"kaguya shinomiya, black shirt", []string{"kaguya_shinomiya black_shirt", "shinomiya_kaguya black_shirt"}},
		{"black_shirt, long_hair", []string{"black_shirt long_hair"}},
		{"black_shirt,long_hair,,", []string{"black_shirt long_hair"}},
		{"  kaguya   shinomiya  ", []string{"kaguya_shinomiya", "shinomiya_kaguya"}},
		{"Kaguya Shinomiya", []string{"kaguya_shinomiya", "shinomiya_kaguya"}},
		{"artoria pendragon, saber_(fate)", []string{"artoria_pendragon saber_(fate)", "pendragon_artoria saber_(fate)"}},
		{"hatsune miku -rating:explicit", []string{"hatsune_miku -rating:explicit", "miku_hatsune -rating:explicit"}},
		{"re:zero emilia blue", []string{"re:zero emilia_blue", "re:zero blue_emilia"}},
		// Three plain words without commas or a tag list are ambiguous.
		{"kaguya shinomiya black shirt", nil},
		// Nothing that looks like spaced words, or OR syntax: leave it alone.
		{"black_shirt long_hair", nil},
		{"kaguya", nil},
		{"", nil},
		{" , ", nil},
		{"rating:safe -furry", nil},
		{"kaguya -shinomiya", nil},
		{"kag* shinomiya", nil},
		{"( a ~ b )", nil},
		{"~cat ~dog black shirt", nil},
		{"{cat ~ dog} black shirt", nil},
		{"cat or dog", nil},
		{"rating:safe black shirt, kaguya", nil},
	}
	for _, tc := range cases {
		if got := QueryRewrites(tc.query, nil); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("QueryRewrites(%q) = %q, want %q", tc.query, got, tc.want)
		}
	}
}

func TestQueryRewritesWithTagList(t *testing.T) {
	tags := map[string]bool{"shinomiya_kaguya": true, "black_shirt": true, "long_hair": true}
	known := func(name string) bool { return tags[name] }
	cases := []struct {
		query string
		want  []string
	}{
		// The tag list knows the reversed name, so it comes first.
		{"kaguya shinomiya, black shirt", []string{"shinomiya_kaguya black_shirt", "kaguya_shinomiya black_shirt"}},
		{"kaguya shinomiya black shirt", []string{"shinomiya_kaguya black_shirt", "kaguya_shinomiya black_shirt"}},
		{"kaguya shinomiya black shirt long hair", []string{"shinomiya_kaguya black_shirt long_hair", "kaguya_shinomiya black_shirt long_hair"}},
		// Unknown words stay separate tags.
		{"smile black shirt", []string{"smile black_shirt", "smile shirt_black"}},
		{"one two three", nil},
	}
	for _, tc := range cases {
		if got := QueryRewrites(tc.query, known); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("QueryRewrites(%q) = %q, want %q", tc.query, got, tc.want)
		}
	}
}

func TestQueryRewritesCapsCandidates(t *testing.T) {
	got := QueryRewrites("a b, c d, e f, g h", nil)
	if len(got) != MaxQueryRewrites || got[0] != "a_b c_d e_f g_h" || got[1] != "b_a c_d e_f g_h" {
		t.Fatalf("got %q", got)
	}
}

func TestSupportsQueryRewrite(t *testing.T) {
	for engine, want := range map[string]bool{"gelbooru": true, "danbooru": true, "e621": true, "moebooru": true, "shimmie": false, "philomena": false, "pawchive": false, "kemono": false, "pixiv": false, "twitter": false} {
		if got := (Source{Engine: engine}).SupportsQueryRewrite(); got != want {
			t.Errorf("%s: got %v", engine, got)
		}
	}
}
