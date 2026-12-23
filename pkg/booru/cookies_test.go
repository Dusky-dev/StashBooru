package booru

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNormalizeCookies(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s := Source{ID: "gelbooru", Name: "Gelbooru", Engine: "gelbooru", URL: "https://www.gelbooru.com"}
	for name, test := range map[string]struct{ raw, want string }{
		"blank":     {"  \n", ""},
		"header":    {"Cookie: user_id=1;pass_hash=a=b==; empty=", "user_id=1; pass_hash=a=b==; empty="},
		"lines":     {"user_id=1\r\npass_hash=secret\n", "user_id=1; pass_hash=secret"},
		"odd value": {`prefs={"a":1, "b":2}`, `prefs={"a":1, "b":2}`},
		"file": {strings.Join([]string{
			"# Netscape HTTP Cookie File",
			"#HttpOnly_.gelbooru.com\tTRUE\t/\tTRUE\t0\tsession\tabc",
			".gelbooru.com\tTRUE\t/\tTRUE\t1900000000.5\tuser_id\twide",
			"www.gelbooru.com\tFALSE\t/\tTRUE\t1900000000\tuser_id\texact",
			".gelbooru.com\tTRUE\t/\tTRUE\t1700000000\texpired\tx",
			"gelbooru.com\tFALSE\t/\tTRUE\t0\thostonly\tx",
			".notgelbooru.com\tTRUE\t/\tTRUE\t0\tother\tx",
			"www.gelbooru.com\tFALSE\t/forum\tTRUE\t0\tsession\tforum",
			".gelbooru.com\tTRUE\t/forum\tTRUE\t0\tforum_only\tkept",
			"img.www.gelbooru.com\tFALSE\t/\tTRUE\t0\tchild\tx",
			"",
		}, "\r\n"), "session=abc; user_id=exact; forum_only=kept"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := s.NormalizeCookies(test.raw, now)
			if err != nil || got != test.want {
				t.Fatalf("got %q, %v", got, err)
			}
			s := s
			s.Cookies = got
			if err := s.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, raw := range []string{
		"fixture-secret", "=fixture-secret", "a b=fixture-secret", "a=fixture-secr\u00e9t", "a=fixture-secret\x00",
		`[{"name":"a","value":"fixture-secret"}]`, "a=fixture-secret" + strings.Repeat("x", maxCookieBytes),
		".example.org\tTRUE\t/\tTRUE\t0\ta\tfixture-secret", "a\tfixture-secret",
	} {
		if got, err := s.NormalizeCookies(raw, now); err == nil || strings.Contains(err.Error(), "fixture-secr") {
			t.Errorf("accepted or echoed input: %q %v", got, err)
		}
	}
	for _, engine := range []string{"pixiv", "twitter", "xweb"} {
		bad := Source{ID: "x", Name: "X", Engine: engine, URL: "https://x.com", Cookies: "a=b"}
		if bad.Validate() == nil {
			t.Error("cookies accepted for", engine)
		}
	}
	s.Cookies = "a=b\r\nX-Injected: 1"
	if s.Validate() == nil {
		t.Error("header injection accepted")
	}
}

func TestCookieScope(t *testing.T) {
	rule34 := Source{Engine: "gelbooru", URL: "https://api.rule34.xxx", Cookies: "a=b"}
	board := Source{Engine: "danbooru", URL: "https://board.example.org/sub", Cookies: "a=b"}
	pawchive := Source{Engine: "pawchive", URL: "https://pawchive.pw", APIKey: "file", Cookies: "session=site; theme=dark"}
	for _, test := range []struct {
		source         Source
		url, had, want string
	}{
		{board, "https://board.example.org/posts.json", "", "a=b"},
		{board, "https://cdn.board.example.org/1.jpg", "", ""},
		{board, "http://board.example.org/posts.json", "", ""},
		{board, "https://example.org/", "", ""},
		{board, "https://evilboard.example.org/", "", ""},
		{board, "https://board.example.org.evil.org/", "", ""},
		{rule34, "https://rule34.xxx/index.php", "", "a=b"},
		{rule34, "https://api.rule34.xxx/index.php", "", "a=b"},
		{rule34, "https://img.rule34.xxx/1.jpg", "", ""},
		{pawchive, "https://pawchive.pw/api/v1/posts", "", "session=site; theme=dark"},
		{pawchive, "https://file.pawchive.pw/1.jpg", "session=file", "session=file"},
	} {
		req, _ := http.NewRequest(http.MethodGet, test.url, nil)
		if test.had != "" {
			req.Header.Set("Cookie", test.had)
		}
		if test.source.addCookies(req); req.Header.Get("Cookie") != test.want {
			t.Errorf("%s: %q, want %q", test.url, req.Header.Get("Cookie"), test.want)
		}
	}
}

func TestCookiesOnSearchAndMediaRequests(t *testing.T) {
	s := testSource("danbooru")
	s.Cookies = "session=fixture-secret"
	s.MediaHosts = []string{"cdn.other.net"}
	status := http.StatusOK
	c := testClient(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Cookie") != s.Cookies {
			t.Error("search sent no cookies to", r.URL.Host)
		}
		res := response(status, "[]")
		res.Header.Set("Location", "https://other.example.net/login")
		return res, nil
	})
	if _, err := c.Search(context.Background(), s, "blue", 1, 10); err != nil {
		t.Fatal(err)
	}
	for _, status = range []int{302, 401, 403} {
		_, err := c.Search(context.Background(), s, "blue", 1, 10)
		if err == nil || !strings.Contains(err.Error(), "may have expired") || strings.Contains(err.Error(), "fixture-secret") {
			t.Errorf("HTTP %d: %v", status, err)
		}
	}

	hops := 0
	c = testClient(func(r *http.Request) (*http.Response, error) {
		hops++
		if hops == 1 {
			if r.Header.Get("Cookie") != s.Cookies {
				t.Error("media request sent no cookies")
			}
			res := response(302, "")
			res.Header.Set("Location", "https://cdn.other.net/final.jpg")
			return res, nil
		}
		if r.Header.Get("Cookie") != "" {
			t.Error("cookies followed a redirect to another host")
		}
		res := response(200, "\xff\xd8\xffabcdef")
		res.ContentLength = -1
		return res, nil
	})
	var out bytes.Buffer
	if _, err := c.FetchMedia(context.Background(), s, MediaRequest{URL: s.URL + "/one.jpg", Limit: 1024}, &out); err != nil || hops != 2 {
		t.Fatal(hops, err)
	}
}
