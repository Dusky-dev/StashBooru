package booru

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func twitterSource() Source {
	return Source{ID: "twitter", Name: "Twitter / X", Engine: "twitter", URL: "https://api.x.com", MediaHosts: []string{"twimg.com"}, APIKey: "bearer"}
}

const twitterPage = `{"data":[
 {"id":"1800000000000000001","text":"two  pictures #fanart #oc","author_id":"42","created_at":"2026-11-01T10:00:00.000Z","possibly_sensitive":true,
  "public_metrics":{"like_count":7},"entities":{"hashtags":[{"start":13,"end":20,"tag":"fanart"},{"tag":"oc"}]},
  "attachments":{"media_keys":["3_1","3_2"]}},
 {"id":"1800000000000000002","text":"text only","author_id":"42"},
 {"id":"1800000000000000003","text":"a clip","author_id":"42","attachments":{"media_keys":["7_3"]}}],
 "includes":{"media":[
  {"media_key":"3_1","type":"photo","url":"https://pbs.twimg.com/media/AAA.jpg","width":1200,"height":800},
  {"media_key":"3_2","type":"photo","url":"https://pbs.twimg.com/media/BBB.png"},
  {"media_key":"7_3","type":"video","preview_image_url":"https://pbs.twimg.com/ext_tw_video_thumb/3/pu/img/C.jpg",
   "variants":[{"content_type":"application/x-mpegURL","url":"https://video.twimg.com/x.m3u8"},
    {"bit_rate":256000,"content_type":"video/mp4","url":"https://video.twimg.com/ext_tw_video/3/pu/vid/low.mp4"},
    {"bit_rate":2176000,"content_type":"video/mp4","url":"https://video.twimg.com/ext_tw_video/3/pu/vid/high.mp4?tag=12"}]}],
  "users":[{"id":"42","name":"Artist Name","username":"artist_42"}]},
 "meta":{"result_count":3,"next_token":"NEXT2"}}`

func TestTwitterTimelineAndCursors(t *testing.T) {
	var asked []*http.Request
	client := testClient(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r)
		switch {
		case r.URL.Path == "/2/users/by/username/artist_42":
			return response(200, `{"data":{"id":"42","name":"Artist Name","username":"artist_42"}}`), nil
		case r.URL.Path == "/2/users/42/tweets" && r.URL.Query().Get("pagination_token") == "":
			return response(200, twitterPage), nil
		case r.URL.Path == "/2/users/42/tweets" && r.URL.Query().Get("pagination_token") == "NEXT2":
			return response(200, `{"data":[],"meta":{"result_count":0}}`), nil
		}
		return response(404, `{}`), nil
	})
	s := twitterSource()
	result, err := client.Search(context.Background(), s, "@artist_42", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	last := asked[len(asked)-1]
	if last.Header.Get("Authorization") != "Bearer bearer" || last.URL.Query().Get("exclude") != "retweets,replies" || last.URL.Query().Get("max_results") != "20" || last.URL.Query().Get("post.fields") == "" {
		t.Fatalf("request %s %v", last.URL, last.Header)
	}
	if len(result.Posts) != 2 || !result.HasMore || !strings.Contains(result.SearchNotice, "user:42") {
		t.Fatalf("text-only posts are skipped; got %+v", result)
	}
	p := result.Posts[0]
	if p.PostURL != "https://x.com/artist_42/status/1800000000000000001" || p.Author != "@artist_42" || p.Rating != "explicit" || p.Score != 7 ||
		p.OriginalURL != "https://pbs.twimg.com/media/AAA?format=jpg&name=orig" || p.Format != "jpg" || !p.DownloadAvailable || p.Width != 1200 {
		t.Fatalf("photo post %+v", p)
	}
	if len(p.Tags) != 3 || p.Tags[0].Name != "user:42" || p.Tags[0].Category != "artist" || p.Tags[1].Name != "fanart" {
		t.Fatalf("tags %+v", p.Tags)
	}
	if len(p.Attachments) != 1 || p.Attachments[0].Format != "png" || p.Attachments[0].Position != 2 || !ValidPostID(p.Attachments[0].ID) {
		t.Fatalf("second photo %+v", p.Attachments)
	}
	v := result.Posts[1]
	if v.OriginalURL != "https://video.twimg.com/ext_tw_video/3/pu/vid/high.mp4?tag=12" || v.Format != "mp4" || v.PreviewURL == "" {
		t.Fatalf("video %+v", v)
	}
	// Page 2 uses the remembered cursor without re-reading page 1.
	before := len(asked)
	if _, err := client.Search(context.Background(), s, "user:42", 2, 20); err != nil {
		t.Fatal(err)
	}
	// user:42 and @artist_42 share the timeline endpoint but not the query
	// key, so page 1 is walked once first.
	if got := asked[len(asked)-1].URL.Query().Get("pagination_token"); got != "NEXT2" || len(asked)-before != 2 {
		t.Fatalf("cursor walk: %d requests, token %q", len(asked)-before, got)
	}
	before = len(asked)
	if _, err := client.Search(context.Background(), s, "user:42", 2, 20); err != nil || len(asked)-before != 1 {
		t.Fatalf("known cursor: %d requests %v", len(asked)-before, err)
	}
}

func TestTwitterHandleLookupIsCached(t *testing.T) {
	lookups := 0
	client := testClient(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/2/users/by/username/artist_42" {
			lookups++
			return response(200, `{"data":{"id":"42","username":"artist_42"}}`), nil
		}
		return response(200, twitterPage), nil
	})
	s := twitterSource()
	for _, query := range []string{"@artist_42", "@Artist_42", "@artist_42"} {
		if _, err := client.Search(context.Background(), s, query, 1, 20); err != nil {
			t.Fatal(err)
		}
	}
	if lookups != 1 {
		t.Fatalf("X bills each user lookup; want 1, got %d", lookups)
	}
}

func TestTwitterExplainsXRefusals(t *testing.T) {
	cases := []struct {
		status int
		body   string
		header string
		want   []string
	}{
		{401, `{"title":"Unauthorized","type":"about:blank","status":401,"detail":"Unauthorized"}`, "", []string{"Bearer Token", "X said: Unauthorized"}},
		{402, `{"title":"CreditsDepleted","detail":"Your enrolled account does not have any credits.","type":"https://api.x.com/2/problems/credits-depleted"}`, "", []string{"credits are used up", "does not have any credits"}},
		{403, `{"title":"Client Forbidden","reason":"client-not-enrolled","detail":"This app is not attached to a Project.","type":"https://api.twitter.com/2/problems/client-forbidden"}`, "", []string{"developer app", "not attached to a Project"}},
		{403, `{"title":"Forbidden","detail":"client IP not allowed: 203.0.113.9","type":"https://api.x.com/2/problems/not-authorized-for-resource"}`, "", []string{"IP allowlist", "203.0.113.9"}},
		{429, `{"title":"Too Many Requests","detail":"Rate limit exceeded.","type":"https://api.x.com/2/problems/rate-limit-exceeded"}`, "reset", []string{"rate limit", "Rate limit exceeded."}},
		{500, `not json`, "", []string{"HTTP 500"}},
	}
	for _, tc := range cases {
		client := testClient(func(r *http.Request) (*http.Response, error) {
			resp := response(tc.status, tc.body)
			if tc.header != "" {
				resp.Header.Set("x-rate-limit-reset", strconv.FormatInt(time.Now().Add(90*time.Second).Unix(), 10))
			}
			return resp, nil
		})
		_, err := client.Search(context.Background(), twitterSource(), "user:42", 1, 20)
		for _, want := range tc.want {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("HTTP %d: want %q in %v", tc.status, want, err)
			}
		}
		var failure *Error
		if tc.status == 429 && (!errors.As(err, &failure) || failure.RetryAfter < 60 || failure.Code != "rate-limited") {
			t.Fatalf("429 waits for x-rate-limit-reset: %+v", failure)
		}
	}
}

func TestTwitterProtectedTimelineSaysWhy(t *testing.T) {
	client := testClient(func(r *http.Request) (*http.Response, error) {
		return response(200, `{"errors":[{"resource_id":"42","title":"Authorization Error","detail":"Sorry, you are not authorized to see the user with id: [42].","type":"https://api.x.com/2/problems/not-authorized-for-resource"}],"meta":{"result_count":0}}`), nil
	})
	_, err := client.Search(context.Background(), twitterSource(), "user:42", 1, 20)
	if err == nil || !strings.Contains(err.Error(), "not authorized to see the user") {
		t.Fatalf("protected timeline: %v", err)
	}
	// An empty page without errors is just no posts.
	client = testClient(func(r *http.Request) (*http.Response, error) {
		return response(200, `{"meta":{"result_count":0}}`), nil
	})
	if result, err := client.Search(context.Background(), twitterSource(), "user:42", 1, 20); err != nil || len(result.Posts) != 0 {
		t.Fatalf("empty timeline %+v %v", result, err)
	}
}

func TestTwitterMissingPostSaysWhy(t *testing.T) {
	client := testClient(func(r *http.Request) (*http.Response, error) {
		return response(200, `{"errors":[{"resource_id":"1800000000000000009","title":"Not Found Error","detail":"Could not find tweet with id: [1800000000000000009].","type":"https://api.x.com/2/problems/resource-not-found"}]}`), nil
	})
	_, err := client.Search(context.Background(), twitterSource(), "id:1800000000000000009", 1, 20)
	if err == nil || !strings.Contains(err.Error(), "X could not show this post. X said: Could not find tweet") {
		t.Fatalf("missing post: %v", err)
	}
}

func TestTwitterSearchAndErrors(t *testing.T) {
	var fieldNames []string
	client := testClient(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if q.Has("post.fields") {
			fieldNames = append(fieldNames, "post.fields")
			return response(400, `{"title":"Invalid Request"}`), nil
		}
		fieldNames = append(fieldNames, "tweet.fields")
		if r.URL.Path == "/2/tweets/search/recent" {
			if q.Get("query") != "cat art has:media -is:retweet" || q.Get("max_results") != "10" {
				t.Errorf("search %v", q)
			}
			return response(200, `{"meta":{"result_count":0}}`), nil
		}
		if r.URL.Path == "/2/tweets/1800000000000000001" {
			return response(200, `{"data":{"id":"1800000000000000001","text":"x","author_id":"42","attachments":{"media_keys":["3_1"]}},"includes":{"media":[{"media_key":"3_1","type":"photo","url":"https://evil.example/a.jpg"}]}}`), nil
		}
		if r.URL.Path == "/2/users/42" {
			return response(200, `{"data":{"id":"42","profile_image_url":"https://pbs.twimg.com/profile_images/1/abc_normal.jpg"}}`), nil
		}
		if r.URL.Path == "/2/users/43" {
			return response(200, `{"data":{"id":"43","profile_image_url":"https://abs.twimg.com/sticky/default_profile_images/default_profile_normal.png"}}`), nil
		}
		return response(402, `{}`), nil
	})
	s := twitterSource()
	ctx := context.Background()
	result, err := client.Search(ctx, s, "cat art", 1, 5)
	if err != nil || len(result.Posts) != 0 || result.Limit != 10 || !strings.Contains(result.SearchNotice, "7 days") {
		t.Fatalf("search %+v %v", result, err)
	}
	if strings.Join(fieldNames, ",") != "post.fields,tweet.fields" {
		t.Fatalf("falls back to the other fields name once: %v", fieldNames)
	}
	fieldNames = nil
	if result, err = client.Search(ctx, s, "id:1800000000000000001", 1, 20); err != nil || len(result.Posts) != 0 || fieldNames[0] != "tweet.fields" {
		t.Fatalf("media off X's hosts is dropped and the accepted name is kept: %+v %v %v", result, err, fieldNames)
	}
	if _, err = client.Search(ctx, s, "user:99", 1, 20); err == nil || !strings.Contains(err.Error(), "credits") {
		t.Fatalf("402 explains X API credits: %v", err)
	}
	for _, query := range []string{"", "*", "user:abc", "id:x", "@bad-handle!"} {
		if _, err := client.Search(ctx, s, query, 1, 20); err == nil {
			t.Fatalf("%q must be refused", query)
		}
	}
	if _, err := client.Search(ctx, s, "user:42", 9, 20); err == nil || !strings.Contains(err.Error(), "earlier pages") {
		t.Fatalf("far pages need earlier cursors: %v", err)
	}
	if got, err := client.CreatorIcon(ctx, s, "user:42"); err != nil || got != "https://pbs.twimg.com/profile_images/1/abc_400x400.jpg" {
		t.Fatalf("icon %q %v", got, err)
	}
	if _, err := client.CreatorIcon(ctx, s, "user:43"); !errors.Is(err, ErrNoCreatorPicture) {
		t.Fatalf("default avatar: %v", err)
	}
	s.APIKey = ""
	if _, err := client.Search(ctx, s, "@artist", 1, 20); err == nil || !strings.Contains(err.Error(), "bearer token") {
		t.Fatalf("token required: %v", err)
	}
	if err := (Source{ID: "t", Name: "T", Engine: "twitter", URL: "https://api.x.com", Login: "me"}).Validate(); err == nil {
		t.Fatal("no login field")
	}
}

func TestTwitterSyndicationToken(t *testing.T) {
	// Values from JavaScript's ((id / 1e15) * Math.PI).toString(36).
	for id, want := range map[string]string{
		"440322224407314432":  "12fb9qdo78ad",
		"1065692031626829824": "2kzyxgc3nx9",
		"20":                  "6dq1a2xwd93",
		"1346889436626259968": "39jdlu2hpym",
		"999999999999999999":  "2f9lc2ug9mm",
	} {
		if got := twitterSyndicationToken(id); got != want {
			t.Errorf("token(%s) = %q, want %q", id, got, want)
		}
	}
}

const twitterSyndicated = `{"__typename":"Tweet","favorite_count":226,"possibly_sensitive":false,
 "created_at":"2018-11-23T07:39:20.000Z","id_str":"1065692031626829824","text":"Goal! #PUMANATION https://t.co/x",
 "user":{"id_str":"273875952","name":"Pumas","screen_name":"perrypumas"},
 "entities":{"hashtags":[{"indices":[6,17],"text":"PUMANATION"}]},
 "mediaDetails":[
  {"type":"photo","media_url_https":"https://pbs.twimg.com/media/BhxWutnCEAAtEQ6.jpg","original_info":{"height":1080,"width":1920}},
  {"type":"video","media_url_https":"https://pbs.twimg.com/ext_tw_video_thumb/1/pu/img/O.jpg","original_info":{"height":720,"width":1280},
   "video_info":{"variants":[{"content_type":"application/x-mpegURL","url":"https://video.twimg.com/ext_tw_video/1/pu/pl/n.m3u8?tag=5"},
    {"bitrate":256000,"content_type":"video/mp4","url":"https://video.twimg.com/ext_tw_video/1/pu/vid/320x180/F.mp4?tag=5"},
    {"bitrate":2176000,"content_type":"video/mp4","url":"https://video.twimg.com/ext_tw_video/1/pu/vid/1280x720/O.mp4?tag=5"}]}}]}`

func TestTwitterSinglePostWithoutToken(t *testing.T) {
	var asked []*http.Request
	client := testClient(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "api.fxtwitter.com" {
			// FxTwitter, tried when X's embed data has no post, has none either.
			return response(404, `{"code":404,"message":"NOT_FOUND"}`), nil
		}
		asked = append(asked, r)
		if r.URL.Host != "cdn.syndication.twimg.com" || r.URL.Path != "/tweet-result" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected request %s %v", r.URL, r.Header)
		}
		switch r.URL.Query().Get("id") {
		case "1065692031626829824":
			return response(200, twitterSyndicated), nil
		case "1800000000000000009":
			return response(200, `{"__typename":"TweetTombstone","tombstone":{"text":{"text":"Age-restricted adult content."}}}`), nil
		}
		return response(404, ``), nil
	})
	s := twitterSource()
	s.APIKey = ""
	ctx := context.Background()
	// A pasted link is the same as id:123.
	result, err := client.Search(ctx, s, "https://x.com/perrypumas/status/1065692031626829824?s=20", 1, 20)
	if err != nil || len(result.Posts) != 1 {
		t.Fatalf("pasted link %+v %v", result, err)
	}
	if got := asked[0].URL.Query().Get("token"); got != "2kzyxgc3nx9" {
		t.Fatalf("token %q", got)
	}
	p := result.Posts[0]
	if p.PostURL != "https://x.com/perrypumas/status/1065692031626829824" || p.Author != "@perrypumas" || p.Score != 226 || p.Rating != "safe" ||
		p.OriginalURL != "https://pbs.twimg.com/media/BhxWutnCEAAtEQ6?format=jpg&name=orig" || p.Width != 1920 || !p.DownloadAvailable {
		t.Fatalf("photo %+v", p)
	}
	if len(p.Tags) != 2 || p.Tags[0].Name != "user:273875952" || p.Tags[1].Name != "PUMANATION" {
		t.Fatalf("tags %+v", p.Tags)
	}
	if len(p.Attachments) != 1 || p.Attachments[0].OriginalURL != "https://video.twimg.com/ext_tw_video/1/pu/vid/1280x720/O.mp4?tag=5" || p.Attachments[0].Format != "mp4" {
		t.Fatalf("video %+v", p.Attachments)
	}
	for _, query := range []string{"https://twitter.com/i/web/status/1065692031626829824", "id:1065692031626829824"} {
		if result, err := client.Search(ctx, s, query, 1, 20); err != nil || len(result.Posts) != 1 {
			t.Fatalf("%s: %+v %v", query, result, err)
		}
	}
	if result, err := client.Search(ctx, s, "id:1065692031626829824", 2, 20); err != nil || len(result.Posts) != 0 {
		t.Fatalf("one post has no page 2: %+v %v", result, err)
	}
	if _, err := client.Search(ctx, s, "id:1800000000000000009", 1, 20); err == nil || !strings.Contains(err.Error(), "without signing in") {
		t.Fatalf("tombstone: %v", err)
	}
	if _, err := client.Search(ctx, s, "id:1800000000000000008", 1, 20); err == nil || !strings.Contains(err.Error(), "no public post") {
		t.Fatalf("missing: %v", err)
	}
	if _, err := client.Search(ctx, s, "@perrypumas", 1, 20); err == nil || !strings.Contains(err.Error(), "only single posts work") {
		t.Fatalf("accounts still need a token: %v", err)
	}
}
