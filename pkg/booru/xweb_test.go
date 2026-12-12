package booru

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func xwebSource() Source {
	return Source{ID: "xweb", Name: "X (cookies)", Engine: "xweb", URL: "https://x.com", APIKey: "auth_token=abc123; ct0=def456"}
}

// xwebHomePage is a fixture signed-in x.com/home: a verification key, four
// loading-animation frames of 16 rows and the numeric ondemand.s chunk map.
func xwebHomePage() string {
	var page strings.Builder
	page.WriteString(`<html><head><meta name="twitter-site-verification" content="E+kFzDympbaiVJxsLvmx9GlLQmyQkwpTS4FVNxZZ/lHXDEnTxmR7d26SSIsRfJ5c"/></head><body>`)
	for f := 0; f < 4; f++ {
		var rows []string
		for r := 0; r < 16; r++ {
			var fields []string
			for i := 0; i < 11; i++ {
				fields = append(fields, strconv.Itoa((f*37+r*11+i*29)%256))
			}
			rows = append(rows, strings.Join(fields, " "))
		}
		fmt.Fprintf(&page, `<svg id="loading-x-anim-%d" viewBox="0 0 1 1"><path d="M0 0"></path><path d="M 10,30 %s"></path></svg>`, f, strings.Join(rows, "C"))
	}
	page.WriteString(`<script>a={59924:"ondemand.s",12:"i18n/en"},b={12:"ff00",59924:"abc123"}</script></body></html>`)
	return page.String()
}

const xwebOndemand = `function(e){return[(t[7],16),(t[12], 16),(t[3],16),(t[30],16)]}`

func TestXWebTransactionIngredients(t *testing.T) {
	page := xwebHomePage()
	if got := xOndemandHash(page); got != "abc123" {
		t.Fatalf("numeric chunk map hash %q", got)
	}
	if got := xOndemandHash(`x={"ondemand.s":"beef42"}`); got != "beef42" {
		t.Fatalf("old chunk map hash %q", got)
	}
	if got := xOndemandHash(`<html>signed out</html>`); got != "" {
		t.Fatalf("signed-out page %q", got)
	}
	if got := xOndemandIndices(xwebOndemand); fmt.Sprint(got) != "[7 12 3 30]" {
		t.Fatalf("indices %v", got)
	}
	tx, err := newXTransaction(page, xwebOndemand)
	if err != nil {
		t.Fatal(err)
	}
	if tx.animationKey == "" || strings.ContainsAny(tx.animationKey, ".-") {
		t.Fatalf("animation key %q", tx.animationKey)
	}
	// The header XORs 0, the key, four time bytes, 16 hash bytes and 3
	// with one byte.
	now := time.Unix(1765580000, 250_000_000)
	header := tx.generate("GET", "/i/api/graphql/X/UserMedia", now, 5)
	raw, err := base64.RawStdEncoding.DecodeString(header)
	if err != nil || len(raw) != 1+len(tx.keyBytes)+4+16+1 {
		t.Fatalf("header %q %v", header, err)
	}
	num := raw[0]
	if num != 5<<4+4 {
		t.Fatalf("xor byte %d", num)
	}
	for i := range raw {
		raw[i] ^= num
	}
	elapsed := now.Unix() - 1682924400
	if string(raw[1:1+len(tx.keyBytes)]) != string(tx.keyBytes) || raw[1+len(tx.keyBytes)] != byte(elapsed) || raw[len(raw)-1] != 3 {
		t.Fatalf("decoded %x", raw)
	}
	sum := sha256.Sum256([]byte("GET!/i/api/graphql/X/UserMedia!" + strconv.FormatInt(elapsed, 10) + "obfiowerehiring" + tx.animationKey))
	if string(raw[len(raw)-17:len(raw)-1]) != string(sum[:16]) {
		t.Fatal("hash bytes")
	}
	if floatToHex(0.5) != "0.8" || floatToHex(1) != "1" || roundJS(2.5) != 3 || round2(0.125) != 0.12 {
		t.Fatal("helpers")
	}
}

func TestXWebCookies(t *testing.T) {
	for raw, ok := range map[string]bool{
		"auth_token=abc; ct0=def":                      true,
		"guest_id=1; auth_token=abc; lang=en; ct0=def": true,
		"abc def":                 true,
		"abc\ndef":                false,
		"auth_token=abc":          false,
		"auth_token=a b; ct0=def": false,
	} {
		if _, _, got := xwebCookies(raw); got != ok {
			t.Errorf("%q: %v", raw, got)
		}
	}
	s := xwebSource()
	if s.Validate() != nil {
		t.Fatal("valid source")
	}
	s.URL = "https://api.x.com"
	if s.Validate() == nil {
		t.Fatal("x.com only")
	}
	s = xwebSource()
	s.APIKey = "nonsense"
	if s.Validate() == nil {
		t.Fatal("cookie format")
	}
}

const xwebUserMediaPage = `{"data":{"user":{"result":{"timeline":{"timeline":{"instructions":[
 {"type":"TimelineAddEntries","entries":[
  {"entryId":"profile-grid-0","content":{"items":[
   {"entryId":"profile-grid-0-tweet-1800000000000000001","item":{"itemContent":{"tweet_results":{"result":{"__typename":"Tweet","rest_id":"1800000000000000001",
    "core":{"user_results":{"result":{"rest_id":"42","core":{"screen_name":"artist_42","name":"Artist"}}}},
    "legacy":{"id_str":"1800000000000000001","full_text":"pic #fanart","created_at":"Sun Nov 01 10:00:00 +0000 2026","favorite_count":9,"possibly_sensitive":true,
     "entities":{"hashtags":[{"text":"fanart"}]},
     "extended_entities":{"media":[{"type":"photo","media_url_https":"https://pbs.twimg.com/media/AAA.jpg","original_info":{"width":100,"height":50}},
      {"type":"video","media_url_https":"https://pbs.twimg.com/ext_tw_video_thumb/1/pu/img/T.jpg","video_info":{"variants":[{"content_type":"video/mp4","bitrate":100,"url":"https://video.twimg.com/ext_tw_video/1/pu/vid/lo.mp4"},{"content_type":"video/mp4","bitrate":900,"url":"https://video.twimg.com/ext_tw_video/1/pu/vid/hi.mp4"}]}}]}}}}}}},
   {"entryId":"profile-grid-0-tweet-1800000000000000002","item":{"itemContent":{"tweet_results":{"result":{"__typename":"TweetWithVisibilityResults","tweet":{"rest_id":"1800000000000000002",
    "core":{"user_results":{"result":{"rest_id":"42","legacy":{"screen_name":"artist_42","name":"Artist"}}}},
    "legacy":{"id_str":"1800000000000000002","full_text":"second","extended_entities":{"media":[{"type":"photo","media_url_https":"https://pbs.twimg.com/media/BBB.png"}]}}}}}}}},
   {"entryId":"profile-grid-0-tweet-9","item":{"itemContent":{"promotedMetadata":{},"tweet_results":{"result":{"legacy":{"id_str":"9"}}}}}}
  ]}},
  {"entryId":"cursor-top-1","content":{"value":"TOP"}},
  {"entryId":"cursor-bottom-1","content":{"value":"BOTTOM2"}}]}]}}}}}}`

func TestXWebUserMedia(t *testing.T) {
	var api []*http.Request
	homes := 0
	staleOnce := true
	client := testClient(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Host == "x.com" && r.URL.Path == "/home":
			homes++
			if r.Header.Get("Cookie") != "auth_token=abc123; ct0=def456" {
				t.Errorf("home cookies %q", r.Header.Get("Cookie"))
			}
			return response(200, xwebHomePage()), nil
		case r.URL.Host == "abs.twimg.com" && r.URL.Path == "/responsive-web/client-web/ondemand.s.abc123a.js":
			return response(200, xwebOndemand), nil
		case r.URL.Host == "x.com" && strings.HasPrefix(r.URL.Path, "/i/api/graphql/"):
			api = append(api, r)
			if r.Header.Get("X-Csrf-Token") != "def456" || r.Header.Get("X-Client-Transaction-Id") == "" || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer AAAA") {
				t.Errorf("api headers %v", r.Header)
			}
			if strings.HasSuffix(r.URL.Path, "/UserByScreenName") {
				if staleOnce {
					staleOnce = false
					return response(404, ``), nil
				}
				return response(200, `{"data":{"user":{"result":{"__typename":"User","rest_id":"42"}}}}`), nil
			}
			if strings.HasSuffix(r.URL.Path, "/UserMedia") {
				if strings.Contains(r.URL.Query().Get("variables"), "BOTTOM2") {
					return response(200, `{"data":{"user":{"result":{"timeline":{"timeline":{"instructions":[{"type":"TimelineAddEntries","entries":[{"entryId":"cursor-bottom-2","content":{"value":"BOTTOM3"}}]}]}}}}}}`), nil
				}
				return response(200, xwebUserMediaPage), nil
			}
		}
		t.Errorf("unexpected request %s", r.URL)
		return response(404, ``), nil
	})
	s := xwebSource()
	result, err := client.Search(context.Background(), s, "@artist_42", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if homes != 2 {
		t.Fatalf("a 404 refetches the transaction key once; home fetched %d times", homes)
	}
	if len(result.Posts) != 2 || !result.HasMore {
		t.Fatalf("ads are skipped %+v", result)
	}
	p := result.Posts[0]
	if p.PostURL != "https://x.com/artist_42/status/1800000000000000001" || p.Author != "@artist_42" || p.Rating != "explicit" || p.Score != 9 ||
		p.CreatedAt != "2026-11-01T10:00:00Z" || p.OriginalURL != "https://pbs.twimg.com/media/AAA?format=jpg&name=orig" || p.Width != 100 {
		t.Fatalf("photo %+v", p)
	}
	if len(p.Tags) != 2 || p.Tags[0].Name != "user:42" || p.Tags[1].Name != "fanart" {
		t.Fatalf("tags %+v", p.Tags)
	}
	if len(p.Attachments) != 1 || p.Attachments[0].OriginalURL != "https://video.twimg.com/ext_tw_video/1/pu/vid/hi.mp4" {
		t.Fatalf("video %+v", p.Attachments)
	}
	if result.Posts[1].Author != "@artist_42" || result.Posts[1].Format != "png" {
		t.Fatalf("legacy user and visibility wrapper %+v", result.Posts[1])
	}
	last := api[len(api)-1]
	if !strings.Contains(last.URL.Query().Get("variables"), `"userId":"42"`) || last.URL.Query().Get("features") == "" {
		t.Fatalf("UserMedia request %s", last.URL)
	}
	next, err := client.Search(context.Background(), s, "@artist_42", 2, 20)
	if err != nil || len(next.Posts) != 0 || next.HasMore {
		t.Fatalf("page 2 %+v %v", next, err)
	}
	if homes != 2 {
		t.Fatalf("the transaction key is cached; home fetched %d times", homes)
	}
}

func TestXWebErrors(t *testing.T) {
	status := 401
	body := ``
	client := testClient(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Path == "/home":
			return response(200, xwebHomePage()), nil
		case strings.HasPrefix(r.URL.Path, "/responsive-web/"):
			return response(200, xwebOndemand), nil
		case strings.Contains(r.URL.Path, "/SearchTimeline"):
			if !strings.Contains(r.URL.Query().Get("variables"), `"rawQuery":"blue cat filter:media"`) {
				t.Errorf("search variables %s", r.URL.Query().Get("variables"))
			}
		}
		return response(status, body), nil
	})
	s := xwebSource()
	ctx := context.Background()
	if _, err := client.Search(ctx, s, "blue cat", 1, 20); err == nil || !strings.Contains(err.Error(), "rejected your login cookies") {
		t.Fatalf("401: %v", err)
	}
	status, body = 200, `{"errors":[{"message":"Authorization: this account is temporarily locked"}]}`
	if _, err := client.Search(ctx, s, "blue cat", 1, 20); err == nil || !strings.Contains(err.Error(), "temporarily locked") {
		t.Fatalf("locked: %v", err)
	}
	status, body = 200, `{"data":{"search_by_raw_query":{"search_timeline":{"timeline":{"instructions":[]}}}}}`
	if result, err := client.Search(ctx, s, "blue cat", 1, 20); err != nil || len(result.Posts) != 0 || result.HasMore {
		t.Fatalf("empty search %+v %v", result, err)
	}
	s.APIKey = ""
	if _, err := client.Search(ctx, s, "blue cat", 1, 20); err == nil || !strings.Contains(err.Error(), "auth_token") {
		t.Fatalf("no cookies: %v", err)
	}
	signedOut := testClient(func(r *http.Request) (*http.Response, error) {
		return response(200, `<html>signed out</html>`), nil
	})
	if _, err := signedOut.Search(ctx, xwebSource(), "blue cat", 1, 20); err == nil || !strings.Contains(err.Error(), "signed-in page") {
		t.Fatalf("signed out: %v", err)
	}
}
