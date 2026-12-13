package booru

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func nitterSource() Source {
	return Source{ID: "nitter", Name: "Nitter", Engine: "nitter", URL: "https://nitter.example.org"}
}

// A trimmed Nitter media RSS feed: plain, orig/ and base64 enc/ picture
// addresses, a video thumbnail, a GIF and a text-only item.
const nitterFeedXML = `<?xml version="1.0" encoding="UTF-8"?>
<rss xmlns:atom="http://www.w3.org/2005/Atom" xmlns:dc="http://purl.org/dc/elements/1.1/" version="2.0">
<channel><title>Artist / @artist_42</title>
<item>
  <title>two pictures #fanart &amp; more</title>
  <dc:creator>@artist_42</dc:creator>
  <description><![CDATA[<p>two pictures</p><img src="https://nitter.example.org/pic/media%2FAAA.jpg" style="max-width:250px;" /><img src="https://nitter.example.org/pic/orig/media%2FBBB.png" style="max-width:250px;" />]]></description>
  <pubDate>Sun, 01 Nov 2026 10:00:00 GMT</pubDate>
  <guid>https://nitter.example.org/artist_42/status/1800000000000000001#m</guid>
  <link>https://nitter.example.org/artist_42/status/1800000000000000001#m</link>
</item>
<item>
  <title>a clip</title>
  <dc:creator>@artist_42</dc:creator>
  <description><![CDATA[<img src="https://nitter.example.org/pic/ext_tw_video_thumb%2F3%2Fpu%2Fimg%2FC.jpg" />]]></description>
  <pubDate>Sun, 01 Nov 2026 09:00:00 +0000</pubDate>
  <guid>https://nitter.example.org/artist_42/status/1800000000000000003#m</guid>
</item>
<item>
  <title>a gif</title>
  <dc:creator>@artist_42</dc:creator>
  <description><![CDATA[<video poster="x" autoplay muted loop><source src="https://nitter.example.org/pic/video.twimg.com%2Ftweet_video%2FG.mp4" type="video/mp4"></video>]]></description>
  <guid>https://nitter.example.org/artist_42/status/1800000000000000004#m</guid>
</item>
<item>
  <title>encoded</title>
  <dc:creator>@artist_42</dc:creator>
  <description><![CDATA[<img src="https://nitter.example.org/pic/enc/bWVkaWEvRUVFLmpwZw" />]]></description>
  <guid>https://nitter.example.org/artist_42/status/1800000000000000005#m</guid>
</item>
<item>
  <title>text only</title>
  <dc:creator>@artist_42</dc:creator>
  <description><![CDATA[<p>text only</p>]]></description>
  <guid>https://nitter.example.org/artist_42/status/1800000000000000002#m</guid>
</item>
</channel></rss>`

func TestNitterAccountFeedAndCursors(t *testing.T) {
	var asked []*http.Request
	client := testClient(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r)
		if r.URL.Host != "nitter.example.org" || r.URL.Path != "/artist_42/media/rss" {
			return response(404, ``), nil
		}
		if r.URL.Query().Get("cursor") == "" {
			resp := response(200, nitterFeedXML)
			resp.Header.Set("Min-Id", "CURSOR2")
			return resp, nil
		}
		return response(200, `<rss version="2.0"><channel></channel></rss>`), nil
	})
	s := nitterSource()
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	result, err := client.Search(context.Background(), s, "@artist_42", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Posts) != 4 || !result.HasMore {
		t.Fatalf("text-only posts are skipped: %+v", result)
	}
	p := result.Posts[0]
	if p.PostURL != "https://x.com/artist_42/status/1800000000000000001" || p.Author != "@artist_42" || p.Title != "two pictures #fanart & more" ||
		p.CreatedAt != "2026-11-01T10:00:00Z" || p.OriginalURL != "https://pbs.twimg.com/media/AAA?format=jpg&name=orig" || !p.DownloadAvailable {
		t.Fatalf("first post %+v", p)
	}
	if len(p.Tags) != 2 || p.Tags[0].Name != "@artist_42" || p.Tags[1].Name != "fanart" {
		t.Fatalf("tags %+v", p.Tags)
	}
	if len(p.Attachments) != 1 || p.Attachments[0].OriginalURL != "https://pbs.twimg.com/media/BBB?format=png&name=orig" {
		t.Fatalf("second picture %+v", p.Attachments)
	}
	video := result.Posts[1]
	if video.DownloadAvailable || video.PreviewURL != "https://pbs.twimg.com/ext_tw_video_thumb/3/pu/img/C.jpg?name=small" || !strings.Contains(video.MediaNotice, "id:1800000000000000003") {
		t.Fatalf("video %+v", video)
	}
	if gif := result.Posts[2]; gif.OriginalURL != "https://video.twimg.com/tweet_video/G.mp4" || gif.Format != "mp4" {
		t.Fatalf("gif %+v", gif)
	}
	if enc := result.Posts[3]; enc.OriginalURL != "https://pbs.twimg.com/media/EEE?format=jpg&name=orig" {
		t.Fatalf("base64 picture %+v", enc)
	}
	next, err := client.Search(context.Background(), s, "@artist_42", 2, 20)
	if err != nil || len(next.Posts) != 0 || next.HasMore {
		t.Fatalf("page 2 %+v %v", next, err)
	}
	if got := asked[len(asked)-1].URL.Query().Get("cursor"); got != "CURSOR2" {
		t.Fatalf("cursor %q", got)
	}
	if _, err := client.Search(context.Background(), s, "@artist_42", 9, 20); err == nil {
		t.Fatal("a far page without a cursor is refused")
	}
}

func TestNitterSearchAndErrors(t *testing.T) {
	var asked *http.Request
	client := testClient(func(r *http.Request) (*http.Response, error) {
		asked = r
		switch r.URL.Path {
		case "/search/rss":
			return response(200, nitterFeedXML), nil
		case "/nobody/media/rss":
			return response(404, `not found`), nil
		case "/html/media/rss":
			return response(200, `<html><body>RSS disabled</body></html>`), nil
		}
		return response(500, ``), nil
	})
	s := nitterSource()
	ctx := context.Background()
	result, err := client.Search(ctx, s, "blue cat", 1, 20)
	if err != nil || len(result.Posts) != 4 || result.HasMore {
		t.Fatalf("search %+v %v", result, err)
	}
	if asked.URL.Query().Get("q") != "blue cat filter:media" || asked.URL.Query().Get("f") != "tweets" {
		t.Fatalf("search request %s", asked.URL)
	}
	if _, err := client.Search(ctx, s, "@nobody", 1, 20); err == nil || !strings.Contains(err.Error(), "RSS may be turned off") {
		t.Fatalf("missing feed: %v", err)
	}
	if _, err := client.Search(ctx, s, "@html", 1, 20); err == nil || !strings.Contains(err.Error(), "did not answer with an RSS feed") {
		t.Fatalf("not RSS: %v", err)
	}
	for _, query := range []string{"", "*", "user:42", "@bad-handle!"} {
		if _, err := client.Search(ctx, s, query, 1, 20); err == nil {
			t.Fatalf("%q should be refused", query)
		}
	}
	if _, err := client.SearchFiltered(ctx, s, "@artist_42", 1, 20, SearchOptions{Sort: "popular"}); err == nil {
		t.Fatal("sort is refused")
	}
	withKey := s
	withKey.APIKey = "secret"
	if withKey.Validate() == nil {
		t.Fatal("nitter takes no credentials")
	}
}

func TestNitterSinglePostFallsBackToFxTwitter(t *testing.T) {
	client := testClient(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host {
		case "cdn.syndication.twimg.com":
			return response(200, `{"__typename":"TweetTombstone"}`), nil
		case "api.fxtwitter.com":
			if r.URL.Path != "/i/status/1800000000000000007" {
				return response(404, `{"code":404}`), nil
			}
			return response(200, `{"code":200,"tweet":{"id":"1800000000000000007","text":"clip","created_at":"Wed Oct 26 18:45:58 +0000 2022","likes":5,"possibly_sensitive":true,
 "author":{"id":"42","name":"Artist","screen_name":"artist_42"},
 "media":{"all":[{"type":"photo","url":"https://pbs.twimg.com/media/P.jpg?name=orig","width":10,"height":20},
  {"type":"video","url":"https://video.twimg.com/ext_tw_video/1/pu/vid/hi.mp4","thumbnail_url":"https://pbs.twimg.com/ext_tw_video_thumb/1/pu/img/T.jpg",
   "variants":[{"content_type":"application/x-mpegURL","bitrate":0,"url":"https://video.twimg.com/x.m3u8"},{"content_type":"video/mp4","bitrate":256000,"url":"https://video.twimg.com/ext_tw_video/1/pu/vid/lo.mp4"},{"content_type":"video/mp4","bitrate":2176000,"url":"https://video.twimg.com/ext_tw_video/1/pu/vid/hi.mp4"}]}]}}}`), nil
		}
		return response(404, ``), nil
	})
	for _, s := range []Source{nitterSource(), func() Source { s := twitterSource(); s.APIKey = ""; return s }()} {
		result, err := client.Search(context.Background(), s, "https://nitter.example.org/artist_42/status/1800000000000000007#m", 1, 20)
		if s.Engine == "twitter" {
			// A Nitter link is not an X link for the X source.
			result, err = client.Search(context.Background(), s, "id:1800000000000000007", 1, 20)
		}
		if err != nil || len(result.Posts) != 1 || !strings.Contains(result.SearchNotice, "FxTwitter") {
			t.Fatalf("%s: %+v %v", s.Engine, result, err)
		}
		p := result.Posts[0]
		if p.Author != "@artist_42" || p.Rating != "explicit" || p.Score != 5 || p.CreatedAt != "2022-10-26T18:45:58Z" ||
			p.OriginalURL != "https://pbs.twimg.com/media/P?format=jpg&name=orig" {
			t.Fatalf("%s photo %+v", s.Engine, p)
		}
		if len(p.Attachments) != 1 || p.Attachments[0].OriginalURL != "https://video.twimg.com/ext_tw_video/1/pu/vid/hi.mp4" {
			t.Fatalf("%s video %+v", s.Engine, p.Attachments)
		}
	}
}

func TestNitterTwimgURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://n.example.org/pic/media%2FA.jpg%3Fname%3Dsmall":      "https://pbs.twimg.com/media/A.jpg",
		"https://n.example.org/pic/pbs.twimg.com%2Fmedia%2FA.jpg":     "https://pbs.twimg.com/media/A.jpg",
		"https://pbs.twimg.com/media/A.jpg?name=small":                "https://pbs.twimg.com/media/A.jpg",
		"https://n.example.org/pic/evil.example.com%2F..%2Fmedia%2FA": "",
		"https://n.example.org/other/media%2FA.jpg":                   "",
	} {
		if got := nitterTwimgURL(raw); got != want {
			t.Errorf("%s: got %q want %q", raw, got, want)
		}
	}
}
