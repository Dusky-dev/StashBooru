package booru

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Nitter (experimental) browses X accounts through a Nitter server the user
// runs or trusts, reading its RSS feeds instead of the paid X API. Public
// Nitter servers were shut down in 2026, so no server is preset. Queries:
//
//	@handle      that account's posts with media (/<handle>/media/rss)
//	id:<id>      one post (a pasted x.com, twitter.com or Nitter link too),
//	             read from X's public embed data, then FxTwitter
//	other text   a search with filter:media (/search/rss)
//
// Pictures are rewritten from the server's /pic/ proxy to their twimg.com
// originals. Nitter RSS shows only a video's thumbnail, so a video post
// links to id:<id>, which loads the MP4.

var nitterPostLink = regexp.MustCompile(`^https?://[^/\s]+/([A-Za-z0-9_]{1,15})/status/([0-9]{1,19})(?:[/?#].*)?$`)

var nitterImage = regexp.MustCompile(`(?i)<(?:img|source)\b[^>]*?\bsrc="([^"]+)"`)

var nitterHashtag = regexp.MustCompile(`#([\pL\pN_]{1,100})`)

const fxTwitterURL = "https://api.fxtwitter.com/i/status/"

type nitterFeed struct {
	XMLName xml.Name `xml:"rss"`
	Items   []struct {
		Title       string `xml:"title"`
		Creator     string `xml:"http://purl.org/dc/elements/1.1/ creator"`
		Description string `xml:"description"`
		PubDate     string `xml:"pubDate"`
		Link        string `xml:"link"`
		GUID        string `xml:"guid"`
	} `xml:"channel>item"`
}

func (c *Client) searchNitter(ctx context.Context, s Source, query string, page, limit int, options SearchOptions) (Result, error) {
	result := Result{SourceID: s.ID, Page: page, Limit: limit, Posts: []Post{}, FetchedAt: time.Now().UTC()}
	if !options.Validate() || options.Rating != "" || (options.Sort != "" && options.Sort != "newest") {
		return result, &Error{Code: "unsupported-filter", Message: "Nitter lists newest posts first and has no rating filter. Clear sort/rating controls."}
	}
	query = strings.TrimSpace(query)
	if match := twitterPostLink.FindStringSubmatch(query); match != nil {
		query = "id:" + match[1]
	} else if match := nitterPostLink.FindStringSubmatch(query); match != nil {
		query = "id:" + match[2]
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var endpoint string
	params := url.Values{}
	switch {
	case strings.HasPrefix(query, "id:"):
		if page > 1 {
			return result, nil
		}
		return c.twitterPublicPost(ctx, s, strings.TrimPrefix(query, "id:"), result)
	case query == "" || query == "*":
		return result, &Error{Code: "invalid-query", Message: "Enter @handle, id:123 or search words. Nitter has no general recent feed."}
	case strings.HasPrefix(query, "user:"):
		return result, &Error{Code: "invalid-query", Message: "Nitter browses accounts by @handle, not numeric ID."}
	case strings.HasPrefix(query, "@") && !strings.Contains(query, " "):
		match := twitterHandle.FindStringSubmatch(query)
		if match == nil {
			return result, &Error{Code: "invalid-query", Message: "X handles have 1-15 letters, digits or underscores."}
		}
		endpoint = "/" + match[1] + "/media/rss"
	default:
		endpoint = "/search/rss"
		params.Set("f", "tweets")
		params.Set("q", query+" filter:media")
	}
	// Nitter pages by cursor (the Min-Id header); page numbers map to
	// cursors remembered per query, as with the X API.
	token, from := "", 1
	for p := page; p > 1; p-- {
		if cursor, ok := c.twitter.get(twitterCursorKey(s, endpoint, query, 0, p)); ok {
			token, from = cursor, p
			break
		}
	}
	if page-from > twitterMaxWalk {
		return result, &Error{Code: "invalid-page", Message: "Nitter pages by cursor. Open the earlier pages first."}
	}
	for p := from; ; p++ {
		pageParams := cloneValues(params)
		if token != "" {
			pageParams.Set("cursor", token)
		}
		feed, next, err := c.nitterRequest(ctx, s, endpoint, pageParams)
		if err != nil {
			return result, err
		}
		if next != "" && next != token {
			c.twitter.set(twitterCursorKey(s, endpoint, query, 0, p+1), next)
		} else {
			next = ""
		}
		if p == page {
			result.Posts = parseNitterFeed(s, feed)
			result.Limit = max(len(feed.Items), 1)
			result.HasMore = next != "" && len(feed.Items) > 0 && page < MaxPage
			if endpoint == "/search/rss" {
				result.SearchNotice = "Nitter searches what X search shows its signed-in accounts."
			}
			return result, nil
		}
		if next == "" {
			return result, nil
		}
		token = next
	}
}

func (c *Client) nitterRequest(ctx context.Context, s Source, endpoint string, params url.Values) (nitterFeed, string, error) {
	var feed nitterFeed
	target := strings.TrimRight(s.URL, "/") + endpoint
	if len(params) > 0 {
		target += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return feed, "", fmt.Errorf("invalid provider request")
	}
	req.Header.Set("Accept", "application/rss+xml, application/xml;q=0.9")
	req.Header.Set("User-Agent", "StashBooru/1.0 (https://github.com/Dusky-dev/StashBooru)")
	data, header, err := c.fetchProviderResponse(ctx, s, req, responseLimit, false)
	var failure *Error
	if errors.As(err, &failure) && failure.Code == "provider-error" {
		return feed, "", &Error{Code: "provider-error", Message: "The Nitter server could not show this feed: the account may not exist or be protected, RSS may be turned off in its settings, or its X sessions may have run out. " + failure.Message}
	}
	if err != nil {
		return feed, "", err
	}
	if xml.Unmarshal(data, &feed) != nil || len(feed.Items) > 200 {
		return feed, "", &Error{Code: "invalid-response", Message: "The Nitter server did not answer with an RSS feed. Check this source's URL, and that RSS is turned on in its settings."}
	}
	next := strings.TrimSpace(header.Get("Min-Id"))
	if len(next) > 512 || strings.ContainsAny(next, "\r\n") {
		next = ""
	}
	return feed, next, nil
}

func parseNitterFeed(s Source, feed nitterFeed) []Post {
	posts := []Post{}
	for _, item := range feed.Items {
		link := strings.TrimSpace(item.GUID)
		if link == "" {
			link = strings.TrimSpace(item.Link)
		}
		match := nitterPostLink.FindStringSubmatch(link)
		if match == nil || !ValidPostID(match[2]) {
			continue
		}
		handle, id := match[1], match[2]
		if creator := strings.TrimPrefix(strings.TrimSpace(item.Creator), "@"); twitterHandle.MatchString(creator) {
			handle = creator
		}
		title := strings.Join(strings.Fields(html.UnescapeString(item.Title)), " ")
		if r := []rune(title); len(r) > 200 {
			title = string(r[:200])
		}
		created := ""
		if when, err := time.Parse(time.RFC1123Z, strings.TrimSpace(item.PubDate)); err == nil {
			created = when.UTC().Format(time.RFC3339)
		} else if when, err := time.Parse(time.RFC1123, strings.TrimSpace(item.PubDate)); err == nil {
			created = when.UTC().Format(time.RFC3339)
		}
		p := Post{ID: id, RemoteID: id, SourceID: s.ID, PostURL: "https://x.com/" + handle + "/status/" + id, Title: title,
			Author: "@" + handle, CreatedAt: created, Position: 1, Rating: "safe",
			Tags: []Tag{{Name: "@" + handle, Label: "@" + handle, Category: "artist"}}}
		for _, hashtag := range nitterHashtag.FindAllStringSubmatch(title, 50) {
			if validTagText(hashtag[1]) && len(p.Tags) < 200 {
				p.Tags = append(p.Tags, Tag{Name: hashtag[1], Category: "unknown"})
			}
		}
		var assets []Post
		seen := map[string]bool{}
		for _, img := range nitterImage.FindAllStringSubmatch(item.Description, 40) {
			asset, ok := nitterAsset(s, html.UnescapeString(img[1]), id)
			if !ok || seen[asset.PreviewURL] || len(assets) >= 20 {
				continue
			}
			seen[asset.PreviewURL] = true
			assets = append(assets, asset)
		}
		if len(assets) == 0 {
			continue
		}
		first := assets[0]
		p.OriginalURL, p.PreviewURL, p.SampleURL, p.Format, p.Filename, p.MediaNotice = first.OriginalURL, first.PreviewURL, first.SampleURL, first.Format, first.Filename, first.MediaNotice
		p.DownloadAvailable = p.OriginalURL != ""
		for i, asset := range assets[1:] {
			file := p
			file.Attachments, file.Tags = nil, nil
			file.ID = stableAssetID("p", "x:"+id+":"+strconv.Itoa(i+1))
			file.Position = i + 2
			file.OriginalURL, file.PreviewURL, file.SampleURL, file.Format, file.Filename, file.MediaNotice = asset.OriginalURL, asset.PreviewURL, asset.SampleURL, asset.Format, asset.Filename, asset.MediaNotice
			file.DownloadAvailable = file.OriginalURL != ""
			p.Attachments = append(p.Attachments, file)
		}
		posts = append(posts, p)
	}
	return posts
}

// nitterTwimgURL turns a Nitter /pic/ proxy address (plain, orig/ or
// base64 enc/) back into its twimg.com original, without its query.
func nitterTwimgURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if host := strings.ToLower(u.Hostname()); host == "twimg.com" || strings.HasSuffix(host, ".twimg.com") {
		u.RawQuery, u.Fragment = "", ""
		return "https://" + host + u.EscapedPath()
	}
	rest, ok := strings.CutPrefix(u.EscapedPath(), "/pic/")
	if !ok {
		return ""
	}
	rest = strings.TrimPrefix(rest, "orig/")
	if encoded, ok := strings.CutPrefix(rest, "enc/"); ok {
		decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(encoded, "="))
		if err != nil {
			return ""
		}
		rest = string(decoded)
	} else if rest, err = url.PathUnescape(rest); err != nil {
		return ""
	}
	rest, _, _ = strings.Cut(rest, "?")
	rest = strings.TrimPrefix(strings.TrimPrefix(rest, "https://"), "http://")
	host, _, _ := strings.Cut(rest, "/")
	if !strings.HasSuffix(strings.ToLower(host), "twimg.com") {
		rest = "pbs.twimg.com/" + rest
	}
	if strings.ContainsAny(rest, " \\\"<>") || strings.Contains(rest, "..") {
		return ""
	}
	return "https://" + rest
}

func nitterAsset(s Source, raw, id string) (Post, bool) {
	original := nitterTwimgURL(raw)
	if original == "" {
		return Post{}, false
	}
	u, _ := url.Parse(original)
	ext := strings.TrimPrefix(path.Ext(u.Path), ".")
	asset := Post{Filename: path.Base(u.Path)}
	switch {
	case strings.HasSuffix(strings.ToLower(u.Hostname()), "video.twimg.com") && strings.EqualFold(ext, "mp4"):
		// A GIF, which Nitter RSS serves as its MP4.
		asset.OriginalURL = s.postMediaURL(original)
		asset.Format = "mp4"
		asset.PreviewURL = asset.OriginalURL
		asset.SampleURL = asset.OriginalURL
	case strings.Contains(u.Path, "_video_thumb/") || strings.Contains(u.Path, "tweet_video_thumb/"):
		asset.PreviewURL = s.postMediaURL(original + "?name=small")
		asset.SampleURL = s.postMediaURL(original)
		asset.Filename = ""
		asset.MediaNotice = "Nitter feeds show only this video's thumbnail. Search id:" + id + " to load the video."
	case ext != "":
		base := strings.TrimSuffix(original, "."+ext)
		asset.OriginalURL = s.postMediaURL(base + "?format=" + url.QueryEscape(ext) + "&name=orig")
		asset.SampleURL = s.postMediaURL(base + "?format=" + url.QueryEscape(ext) + "&name=large")
		asset.PreviewURL = s.postMediaURL(base + "?format=" + url.QueryEscape(ext) + "&name=small")
		asset.Format = strings.ToLower(ext)
	}
	if asset.PreviewURL == "" && asset.OriginalURL == "" {
		return Post{}, false
	}
	return asset, true
}

// twitterPublicPost reads one post without a token: X's embed data first,
// then FxTwitter, which often still shows posts the embed data hides.
func (c *Client) twitterPublicPost(ctx context.Context, s Source, id string, result Result) (Result, error) {
	if !postID.MatchString(id) {
		return result, &Error{Code: "invalid-query", Message: "Use id:123 alone for one X post."}
	}
	found, err := c.twitterSyndicatedPost(ctx, s, id, result)
	if err == nil {
		return found, nil
	}
	if ctx.Err() != nil {
		return result, err
	}
	if fallback, fxErr := c.fxTwitterPost(ctx, s, id, result); fxErr == nil {
		return fallback, nil
	}
	return result, err
}

func (c *Client) fxTwitterPost(ctx context.Context, s Source, id string, result Result) (Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fxTwitterURL+id, nil)
	if err != nil {
		return result, fmt.Errorf("invalid provider request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "StashBooru/1.0 (https://github.com/Dusky-dev/StashBooru)")
	data, err := c.fetchJSON(ctx, s, req, responseLimit)
	if err != nil {
		return result, err
	}
	var answer struct {
		Code  int `json:"code"`
		Tweet struct {
			ID        string `json:"id"`
			Text      string `json:"text"`
			CreatedAt string `json:"created_at"`
			Likes     int64  `json:"likes"`
			Sensitive bool   `json:"possibly_sensitive"`
			Author    struct {
				ID         string `json:"id"`
				Name       string `json:"name"`
				ScreenName string `json:"screen_name"`
			} `json:"author"`
			Media struct {
				All []struct {
					Type      string `json:"type"`
					URL       string `json:"url"`
					Thumbnail string `json:"thumbnail_url"`
					Width     int64  `json:"width"`
					Height    int64  `json:"height"`
					Variants  []struct {
						ContentType string `json:"content_type"`
						Bitrate     int64  `json:"bitrate"`
						URL         string `json:"url"`
					} `json:"variants"`
				} `json:"all"`
			} `json:"media"`
		} `json:"tweet"`
	}
	if json.Unmarshal(data, &answer) != nil || answer.Code != 200 || answer.Tweet.ID != id || len(answer.Tweet.Media.All) > 20 {
		return result, &Error{Code: "invalid-query", Message: "FxTwitter could not show this post."}
	}
	tweet := answer.Tweet
	created := tweet.CreatedAt
	if when, err := time.Parse(time.RubyDate, created); err == nil {
		created = when.UTC().Format(time.RFC3339)
	}
	keys := []string{}
	media := map[string]object{}
	for i, item := range tweet.Media.All {
		key := "f_" + strconv.Itoa(i)
		shaped := map[string]any{"media_key": key, "width": item.Width, "height": item.Height}
		switch item.Type {
		case "photo":
			u, err := url.Parse(item.URL)
			if err != nil {
				continue
			}
			u.RawQuery = ""
			shaped["type"], shaped["url"] = "photo", u.String()
		case "video", "gif":
			variants := make([]map[string]any, 0, len(item.Variants)+1)
			for _, variant := range item.Variants {
				variants = append(variants, map[string]any{"content_type": variant.ContentType, "bit_rate": variant.Bitrate, "url": variant.URL})
			}
			if len(variants) == 0 && strings.Contains(item.URL, ".mp4") {
				variants = append(variants, map[string]any{"content_type": "video/mp4", "bit_rate": 0, "url": item.URL})
			}
			shaped["type"], shaped["preview_image_url"], shaped["variants"] = "video", item.Thumbnail, variants
		default:
			continue
		}
		var asObject object
		if encoded, err := json.Marshal(shaped); err != nil || json.Unmarshal(encoded, &asObject) != nil {
			return result, extendedParseError()
		}
		keys = append(keys, key)
		media[key] = asObject
	}
	raw, err := json.Marshal(map[string]any{
		"id": tweet.ID, "text": tweet.Text, "author_id": tweet.Author.ID, "created_at": created,
		"possibly_sensitive": tweet.Sensitive, "public_metrics": map[string]int64{"like_count": tweet.Likes},
		"attachments": map[string]any{"media_keys": keys},
	})
	var row object
	if err != nil || json.Unmarshal(raw, &row) != nil {
		return result, extendedParseError()
	}
	var user object
	userJSON, err := json.Marshal(map[string]string{"id": tweet.Author.ID, "name": tweet.Author.Name, "username": tweet.Author.ScreenName})
	if err != nil || json.Unmarshal(userJSON, &user) != nil {
		return result, extendedParseError()
	}
	parsed, ok, err := parseTwitterPost(s, row, media, map[string]object{tweet.Author.ID: user})
	if err != nil {
		return result, extendedParseError()
	}
	if !ok {
		result.SearchNotice = "This X post has no images or videos."
		return result, nil
	}
	result.Posts = []Post{parsed}
	result.SearchNotice = "Read without a token from FxTwitter."
	return result, nil
}
