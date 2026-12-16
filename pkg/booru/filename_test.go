package booru

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRenderFilenameGrabberCategorySeparators(t *testing.T) {
	source := Source{ID: "fixture", URL: "https://board.example.org"}
	post := Post{
		ID: "42",
		Tags: []Tag{
			{Category: "artist", Name: "maho_malice"},
			{Category: "artist", Name: "mimi_doomi"},
			{Category: "artist", Name: "myahogao"},
			{Category: "copyright", Name: "sono_bisque_doll_wa_koi_wo_suru"},
			{Category: "copyright", Name: "second_series"},
			{Category: "character", Name: "kitagawa_marin"},
			{Category: "character", Name: "other_character"},
		},
	}
	md5 := "2c20e78d4c3163a761873936d4380ead"
	got, err := RenderFilename("[%artist%]/(%copyright%).%character%_%md5%.%ext%", source, post, md5, "jpg", 0)
	want := "[maho_malice+mimi_doomi+myahogao]/(sono_bisque_doll_wa_koi_wo_suru+second_series).kitagawa_marin+other_character_" + md5 + ".jpg"
	if err != nil || got != want {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

func TestRenderFilenameCategorySeparatorKeepsOneTagAndLabels(t *testing.T) {
	source := Source{ID: "fixture", URL: "https://board.example.org"}
	post := Post{ID: "1", Tags: []Tag{
		{Category: "artist", Name: "underlying_artist", Label: "named_artist"},
		{Category: "copyright", Name: "one_series"},
	}}
	got, err := RenderFilename("%artist%-%copyright%-%md5%.%ext%", source, post, strings.Repeat("a", 32), "png", 0)
	want := "named_artist-one_series-" + strings.Repeat("a", 32) + ".png"
	if err != nil || got != want {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

func TestFilenameTemplateBackslashesAreStillRejected(t *testing.T) {
	if err := ValidateFilenameTemplate("[%artist%]\\(%copyright%).%character%\\_%md5%.%ext%"); err == nil {
		t.Fatal("backslashes must remain rejected, not silently change path layout")
	}
}

func longTagPost(count int) Post {
	post := Post{ID: "123456", Tags: []Tag{{Category: "artist", Name: "some_artist"}}}
	for i := 0; i < count; i++ {
		post.Tags = append(post.Tags, Tag{Category: "character", Name: fmt.Sprintf("character_name_number_%02d", i)})
	}
	post.Tags = append(post.Tags, Tag{Category: "copyright", Name: "a_series"})
	return post
}

func TestRenderFilenameShortensLongTagListsInsteadOfFailing(t *testing.T) {
	source := Source{ID: "fixture", URL: "https://board.example.org"}
	md5 := strings.Repeat("b", 32)
	got, err := RenderFilename("%artist%/%copyright% - %character% - %id%.%ext%", source, longTagPost(20), md5, "png", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := "some_artist/a_series - character_name_number_00+character_name_number_01+character_name_number_02+character_name_number_03+character_name_number_04+character_name_number_05+more - 123456.png"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	name := got[strings.LastIndex(got, "/")+1:]
	if len(name) > shortenedFilenameBytes {
		t.Fatalf("shortened name is %d bytes", len(name))
	}
	again, _ := RenderFilename("%artist%/%copyright% - %character% - %id%.%ext%", source, longTagPost(20), md5, "png", 0)
	if again != got {
		t.Fatal("shortening must be deterministic for filename migration")
	}
	legacy, err := RenderLegacyFilename("%artist%/%copyright% - %character% - %id%.%ext%", source, longTagPost(20), md5, "png", 0)
	if err != nil || !strings.HasSuffix(legacy, ", more - 123456.png") || len(legacy[strings.LastIndex(legacy, "/")+1:]) > shortenedFilenameBytes {
		t.Fatalf("legacy render: %q, %v", legacy, err)
	}
}

func TestRenderFilenameKeepsShortNamesUnchanged(t *testing.T) {
	source := Source{ID: "fixture", URL: "https://board.example.org"}
	// 200 bytes exactly: names that already fit must not move, so existing
	// downloads still match during filename migration.
	post := Post{ID: "1", Title: strings.Repeat("x", 196)}
	got, err := RenderFilename("%title%.%ext%", source, post, "", "png", 0)
	if err != nil || got != strings.Repeat("x", 196)+".png" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestRenderFilenameCutsLongTextAtCharacterBoundary(t *testing.T) {
	source := Source{ID: "fixture", URL: "https://board.example.org"}
	title := strings.Repeat("日本語のタイトル", 20) + " end"
	got, err := RenderFilename("%title% %id%.%ext%", source, Post{ID: "77", Title: title}, "", "jpg", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(got) || len(got) > shortenedFilenameBytes || !strings.HasSuffix(got, " 77.jpg") {
		t.Fatalf("got %q (%d bytes)", got, len(got))
	}
	// A cut never separates a letter from its combining accent.
	if cut := truncateUTF8("aéé", 4); cut != "aé" && cut != "a" {
		t.Fatalf("cut split a combining mark: %q", cut)
	}
	if cut := truncateUTF8("abc. def", 5); cut != "abc" {
		t.Fatalf("trailing dot or space kept: %q", cut)
	}
}

func TestRenderFilenameShortensLiteralTextKeepingExtension(t *testing.T) {
	source := Source{ID: "fixture", URL: "https://board.example.org"}
	template := strings.Repeat("literal_", 30) + "%id%.%ext%"
	got, err := RenderFilename(template, source, Post{ID: "9"}, "", "webm", 0)
	if err != nil || len(got) > shortenedFilenameBytes || !strings.HasSuffix(got, ".webm") {
		t.Fatalf("got %q (%d bytes), %v", got, len(got), err)
	}
	folder, err := RenderFilename(strings.Repeat("folder_", 40)+"/%id%.%ext%", source, Post{ID: "9"}, "", "png", 0)
	if err != nil || len(strings.Split(folder, "/")[0]) > maxFilenameComponentBytes {
		t.Fatalf("got %q, %v", folder, err)
	}
}
