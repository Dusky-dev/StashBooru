package booru

import (
	"encoding/json"
	"testing"
	"time"
)

// Formats follow each site's documented API output; the repository has no
// recorded responses with dates.
func TestPostDate(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	for raw, want := range map[string]string{
		"2024-01-05T23:34:56.789-05:00":  "2024-01-05", // Danbooru: the site's own day
		"2024-01-05T12:34:56+09:00":      "2024-01-05", // Pixiv
		"Fri Jan 05 12:34:56 -0500 2024": "2024-01-05", // Gelbooru, Rule34
		"2024-01-05T12:34:56":            "2024-01-05", // Pawchive / Kemono
		"2024-01-05 12:34:56":            "2024-01-05",
		"1704458096":                     "2024-01-05", // Unix seconds
		"2024-01-05":                     "2024-01-05",
	} {
		got, ok := PostDate(raw, now)
		if !ok || got.Format("2006-01-02") != want {
			t.Errorf("PostDate(%q) = %v, %v; want %s", raw, got, ok, want)
		}
	}
	for _, raw := range []string{"", "yesterday", "0", "1985-01-01", "2027-01-01T00:00:00Z", "2026-11-25"} {
		if got, ok := PostDate(raw, now); ok {
			t.Errorf("PostDate(%q) = %v; want rejected", raw, got)
		}
	}
}

func TestPostedAt(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	for raw, want := range map[string]string{
		"2024-01-05T23:34:56.789-05:00":  "2024-01-06T04:34:56Z", // Danbooru, e621
		"Fri Jan 05 12:34:56 -0500 2024": "2024-01-05T17:34:56Z", // Gelbooru
		"2024-01-05T12:34:56":            "2024-01-05T12:34:56Z", // Pawchive / Kemono: UTC
		"2024-01-05 12:34:56":            "2024-01-05T12:34:56Z", // Paheal: UTC
		"1704458096":                     "2024-01-05T12:34:56Z", // Moebooru, Gelbooru 0.2 change
		"2024-01-05":                     "2024-01-05",
		"":                               "",
		"2027-01-01T00:00:00Z":           "",
	} {
		if got := PostedAt(raw, now); got != want {
			t.Errorf("PostedAt(%q) = %q; want %q", raw, got, want)
		}
	}
}

func TestPostJSONDates(t *testing.T) {
	read := func(p Post) map[string]any {
		data, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	posted := read(Post{ID: "1", Title: "Comic", CreatedAt: "2024-01-05T12:34:56", ChangedAt: "1704458000",
		Attachments: []Post{{ID: "2", CreatedAt: "1704458096"}}})
	if posted["postedAt"] != "2024-01-05T12:34:56Z" || posted["updatedAt"] != nil || posted["title"] != "Comic" || posted["createdAt"] != "2024-01-05T12:34:56" {
		t.Fatalf("posted dates = %v", posted)
	}
	if attachment := posted["attachments"].([]any)[0].(map[string]any); attachment["postedAt"] != "2024-01-05T12:34:56Z" {
		t.Fatalf("attachment dates = %v", attachment)
	}
	changed := read(Post{ID: "1", ChangedAt: "1704458096"})
	if changed["postedAt"] != nil || changed["updatedAt"] != "2024-01-05T12:34:56Z" {
		t.Fatalf("changed dates = %v", changed)
	}
	if none := read(Post{ID: "1"}); none["postedAt"] != nil || none["updatedAt"] != nil {
		t.Fatalf("undated post = %v", none)
	}
}

func TestParsePostDateFields(t *testing.T) {
	gelbooru := Source{ID: "safebooru", Engine: "gelbooru", URL: "https://safebooru.org"}
	result, err := parse(gelbooru, []byte(`[{"id":7,"change":1704458096,"file_url":"https://safebooru.org/images/1/a.png"}]`), 1, 10)
	if err != nil || len(result.Posts) != 1 || result.Posts[0].CreatedAt != "" || result.Posts[0].ChangedAt != "1704458096" {
		t.Fatalf("gelbooru 0.2 change = %+v, %v", result.Posts, err)
	}
	result, err = parse(gelbooru, []byte(`[{"id":7,"created_at":"Fri Jan 05 12:34:56 -0500 2024","change":1704458096}]`), 1, 10)
	if err != nil || result.Posts[0].CreatedAt == "" || result.Posts[0].ChangedAt != "" {
		t.Fatalf("gelbooru created_at = %+v, %v", result.Posts, err)
	}
	moebooru := Source{ID: "yandere", Engine: "moebooru", URL: "https://yande.re"}
	result, err = parse(moebooru, []byte(`{"posts":[{"id":7,"created_at":1704458096,"change":6578348}]}`), 1, 10)
	if err != nil || result.Posts[0].CreatedAt != "1704458096" || result.Posts[0].ChangedAt != "" {
		t.Fatalf("moebooru = %+v, %v", result.Posts, err)
	}
	post, err := parsePost(Source{ID: "paheal", Engine: "shimmie", URL: "https://rule34.paheal.net"}, object{"id": json.RawMessage(`"7"`), "date": json.RawMessage(`"2024-01-05 12:34:56"`)})
	if err != nil || post.CreatedAt != "2024-01-05 12:34:56" {
		t.Fatalf("paheal date = %+v, %v", post, err)
	}
}
