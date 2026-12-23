package booru

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Twitter / X uses the official X API v2 with the user's own bearer token
// (API key setting). Queries:
//
//	@handle      that account's posts with media (resolved to user:<id>)
//	user:<id>    the same, by the stable numeric account ID
//	id:<id>      one post (a pasted x.com or twitter.com post link too)
//	other text   recent search (X limits it to the last 7 days)
//
// Without a token only id: works, through the public data X's embedded-post
// widget reads (cdn.syndication.twimg.com); it needs no account or credits.
//
// X pages with cursors; the browser's page numbers map to cursors remembered
// per query. Retweets and replies are left out of account timelines.

var twitterHandle = regexp.MustCompile(`^@?([A-Za-z0-9_]{1,15})$`)

// twitterPostLink matches a pasted post link on x.com or twitter.com.
var twitterPostLink = regexp.MustCompile(`^https?://(?:www\.|mobile\.)?(?:x|twitter)\.com/(?:[A-Za-z0-9_]{1,15}|i/web|i)/status(?:es)?/([0-9]{1,19})(?:[/?#].*)?$`)

const twitterSyndicationURL = "https://cdn.syndication.twimg.com/tweet-result"

const (
	twitterMaxWalk   = 5
	twitterMaxCursor = 2048
)

type twitterCursors struct {
	mu     sync.Mutex
	tokens map[string]string
	// users remembers handle → account ID per source: X bills every user
	// lookup, and each page of an @handle search would otherwise repeat it.
	users map[string]string
	// fields is the post-fields parameter name the API accepted: the current
	// docs name it post.fields, older deployments tweet.fields.
	fields string
}

func (t *twitterCursors) get(key string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	token, ok := t.tokens[key]
	return token, ok
}

func (t *twitterCursors) set(key, token string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.tokens == nil || len(t.tokens) >= twitterMaxCursor {
		t.tokens = map[string]string{}
	}
	t.tokens[key] = token
}

func (t *twitterCursors) user(key string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	id, ok := t.users[key]
	return id, ok
}

func (t *twitterCursors) setUser(key, id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.users == nil || len(t.users) >= twitterMaxCursor {
		t.users = map[string]string{}
	}
	t.users[key] = id
}

func (t *twitterCursors) fieldsName() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.fields == "" {
		return "post.fields"
	}
	return t.fields
}

func (t *twitterCursors) swapFieldsName(failed string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fields = "tweet.fields"
	if failed == "tweet.fields" {
		t.fields = "post.fields"
	}
	return t.fields
}

func twitterCursorKey(s Source, endpoint, query string, limit, page int) string {
	sum := sha256.Sum256([]byte(s.Instance() + "\n" + s.Cookies + "\n" + endpoint + "\n" + query + "\n" + strconv.Itoa(limit) + "\n" + strconv.Itoa(page)))
	return hex.EncodeToString(sum[:])
}

func (c *Client) twitterRequest(ctx context.Context, s Source, endpoint string, params url.Values, postFields bool) ([]byte, error) {
	do := func(params url.Values) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.URL, "/")+endpoint+"?"+params.Encode(), nil)
		if err != nil {
			return nil, fmt.Errorf("invalid provider request")
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "StashBooru/1.0 (https://github.com/Dusky-dev/StashBooru)")
		req.Header.Set("Authorization", "Bearer "+s.APIKey)
		return c.fetchJSON(ctx, s, req, responseLimit)
	}
	if !postFields {
		return twitterError(do(params))
	}
	name := c.twitter.fieldsName()
	with := cloneValues(params)
	with.Set(name, "created_at,possibly_sensitive,entities,public_metrics,attachments,author_id")
	data, err := do(with)
	var failure *Error
	if errors.As(err, &failure) && failure.status == http.StatusBadRequest {
		retry := cloneValues(params)
		retry.Set(c.twitter.swapFieldsName(name), with.Get(name))
		data, err = do(retry)
	}
	return twitterError(data, err)
}

func cloneValues(values url.Values) url.Values {
	out := url.Values{}
	for key, list := range values {
		out[key] = append([]string(nil), list...)
	}
	return out
}

// twitterProblem reads X's RFC 7807 problem body: the last segment of its
// type (such as credits-depleted) and a one-line explanation.
func twitterProblem(body []byte) (string, string) {
	var problem struct {
		Type   string `json:"type"`
		Title  string `json:"title"`
		Detail string `json:"detail"`
		Reason string `json:"reason"`
		Errors []struct {
			Detail  string `json:"detail"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(body, &problem) != nil {
		return "", ""
	}
	kind := ""
	if problem.Type != "" && problem.Type != "about:blank" {
		kind = path.Base(problem.Type)
	}
	if problem.Reason != "" {
		kind = problem.Reason
	}
	detail := problem.Detail
	for _, item := range problem.Errors {
		if detail != "" {
			break
		}
		detail = item.Detail
		if detail == "" {
			detail = item.Message
		}
	}
	if detail == "" {
		detail = problem.Title
	}
	detail = strings.Join(strings.Fields(detail), " ")
	if r := []rune(detail); len(r) > 300 {
		detail = string(r[:300]) + "…"
	}
	return kind, detail
}

// twitterResetDelay is the wait until X's x-rate-limit-reset (Unix seconds)
// when a 429 has no retry-after header.
func twitterResetDelay(raw string, now time.Time) int {
	reset, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0
	}
	return max(0, min(int(reset-now.Unix())+1, 3600))
}

func twitterError(data []byte, err error) ([]byte, error) {
	var failure *Error
	if err == nil {
		return data, nil
	}
	if !errors.As(err, &failure) {
		return nil, err
	}
	said := ""
	if failure.detail != "" {
		said = " X said: " + failure.detail
	}
	explain := func(code, message string) ([]byte, error) {
		return nil, &Error{Code: code, Message: message + said, RetryAfter: failure.RetryAfter}
	}
	switch {
	case failure.status == http.StatusUnauthorized:
		return explain("authentication", "X rejected the bearer token. In this source's API key, paste your X app's Bearer Token from console.x.com, not its API key, secret or access token.")
	case failure.status == http.StatusPaymentRequired || failure.problem == "credits-depleted":
		return explain("authentication", "Your X API credits are used up. X charges for each post and account it returns; add credits at console.x.com.")
	case failure.problem == "usage-capped":
		return explain("rate-limited", "Your X API monthly usage cap is reached.")
	case failure.problem == "client-forbidden" || failure.problem == "client-not-enrolled" || failure.problem == "unsupported-authentication":
		return explain("authentication", "Your X developer app cannot read this with a bearer token. Check the app's access in console.x.com.")
	case failure.status == http.StatusForbidden:
		return explain("authentication", "X refused this request: the account may be protected, or your developer account's IP allowlist does not include this server.")
	case failure.status == http.StatusTooManyRequests:
		return explain("rate-limited", "X rate limit reached. Wait before retrying.")
	case said != "":
		return explain(failure.Code, failure.Message)
	}
	return nil, err
}

func (c *Client) searchTwitter(ctx context.Context, s Source, query string, page, limit int, options SearchOptions) (Result, error) {
	result := Result{SourceID: s.ID, Page: page, Limit: limit, Posts: []Post{}, FetchedAt: time.Now().UTC()}
	if !options.Validate() || options.Rating != "" || (options.Sort != "" && options.Sort != "newest") {
		return result, &Error{Code: "unsupported-filter", Message: "X lists newest posts first and has no rating filter. Clear sort/rating controls."}
	}
	query = strings.TrimSpace(query)
	if match := twitterPostLink.FindStringSubmatch(query); match != nil {
		query = "id:" + match[1]
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if s.APIKey == "" {
		if strings.HasPrefix(query, "id:") && page <= 1 {
			return c.twitterPublicPost(ctx, s, strings.TrimPrefix(query, "id:"), result)
		}
		if strings.HasPrefix(query, "id:") {
			return result, nil
		}
		return result, &Error{Code: "authentication", Message: "Without an X API bearer token only single posts work: search id:123 or paste the post's link. @handle, user:123 and word searches need a token with X API credits, added in this source's API key setting."}
	}
	params := url.Values{"expansions": {"attachments.media_keys,author_id"}, "media.fields": {"media_key,type,url,preview_image_url,variants,width,height"}, "user.fields": {"username,name"}}
	if strings.HasPrefix(query, "id:") {
		id := strings.TrimPrefix(query, "id:")
		if !postID.MatchString(id) {
			return result, &Error{Code: "invalid-query", Message: "Use id:123 alone for one X post."}
		}
		if page > 1 {
			return result, nil
		}
		data, err := c.twitterRequest(ctx, s, "/2/tweets/"+id, params, true)
		if err != nil {
			return result, err
		}
		var single struct {
			Data     object `json:"data"`
			Includes object `json:"includes"`
		}
		if json.Unmarshal(data, &single) != nil {
			return result, extendedParseError()
		}
		if single.Data == nil {
			// A deleted, protected or missing post is a 200 with only errors.
			message := "X could not show this post."
			if _, detail := twitterProblem(data); detail != "" {
				message += " X said: " + detail
			}
			return result, &Error{Code: "invalid-query", Message: message}
		}
		posts, err := parseTwitterPosts(s, []object{single.Data}, single.Includes)
		if err != nil {
			return result, extendedParseError()
		}
		result.Posts = posts
		if len(posts) == 0 {
			result.SearchNotice = "This X post has no images or videos."
		}
		return result, nil
	}
	endpoint := "/2/tweets/search/recent"
	size := min(max(limit, 10), 100)
	switch {
	case query == "" || query == "*":
		return result, &Error{Code: "invalid-query", Message: "Enter @handle, user:123, id:123 or search words. X has no general recent feed."}
	case strings.HasPrefix(query, "user:"):
		id := strings.TrimPrefix(query, "user:")
		if !postID.MatchString(id) {
			return result, &Error{Code: "invalid-query", Message: "Use user:123 alone to browse an X account by its numeric ID, or @handle."}
		}
		endpoint = "/2/users/" + id + "/tweets"
		size = min(max(limit, 5), 100)
		params.Set("exclude", "retweets,replies")
	case strings.HasPrefix(query, "@") && !strings.Contains(query, " "):
		match := twitterHandle.FindStringSubmatch(query)
		if match == nil {
			return result, &Error{Code: "invalid-query", Message: "X handles have 1-15 letters, digits or underscores."}
		}
		id, err := c.twitterUserID(ctx, s, match[1])
		if err != nil {
			return result, err
		}
		endpoint = "/2/users/" + id + "/tweets"
		size = min(max(limit, 5), 100)
		params.Set("exclude", "retweets,replies")
		result.SearchNotice = "Showing @" + match[1] + " (user:" + id + ")."
	default:
		params.Set("query", query+" has:media -is:retweet")
		result.SearchNotice = "X searches only cover the last 7 days. Use @handle for an account's older posts."
	}
	params.Set("max_results", strconv.Itoa(size))
	result.Limit = size
	// Find the cursor for this page, walking forward from the nearest known
	// page within a small bound.
	token, from := "", 1
	for p := page; p > 1; p-- {
		if cursor, ok := c.twitter.get(twitterCursorKey(s, endpoint, query, size, p)); ok {
			token, from = cursor, p
			break
		}
	}
	if page-from > twitterMaxWalk {
		return result, &Error{Code: "invalid-page", Message: "X pages by cursor. Open the earlier pages first."}
	}
	for p := from; ; p++ {
		pageParams := cloneValues(params)
		if token != "" {
			pageParams.Set("pagination_token", token)
		}
		data, err := c.twitterRequest(ctx, s, endpoint, pageParams, true)
		if err != nil {
			return result, err
		}
		var envelope struct {
			Data     []object `json:"data"`
			Includes object   `json:"includes"`
			Meta     struct {
				NextToken string `json:"next_token"`
			} `json:"meta"`
		}
		if json.Unmarshal(data, &envelope) != nil || len(envelope.Data) > 100 || len(envelope.Meta.NextToken) > 512 {
			return result, extendedParseError()
		}
		if len(envelope.Data) == 0 {
			// A protected or suspended account is a 200 with only errors.
			if _, detail := twitterProblem(data); detail != "" {
				return result, &Error{Code: "invalid-query", Message: "X could not show these posts. X said: " + detail}
			}
		}
		next := envelope.Meta.NextToken
		if next != "" {
			c.twitter.set(twitterCursorKey(s, endpoint, query, size, p+1), next)
		}
		if p == page {
			posts, err := parseTwitterPosts(s, envelope.Data, envelope.Includes)
			if err != nil {
				return result, extendedParseError()
			}
			result.Posts = posts
			result.HasMore = next != "" && page < MaxPage
			return result, nil
		}
		if next == "" {
			return result, nil
		}
		token = next
	}
}

// twitterSyndicationToken is the token X's embedded-post widget sends:
// (id / 1e15 * pi) in base 36, without zeros or the point.
func twitterSyndicationToken(id string) string {
	n, err := strconv.ParseFloat(id, 64)
	if err != nil {
		return ""
	}
	return strings.NewReplacer("0", "", ".", "").Replace(jsBase36(n / 1e15 * math.Pi))
}

// jsBase36 formats a positive float like JavaScript's toString(36): the
// shortest fraction digits that still identify the value.
func jsBase36(value float64) string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	integer := math.Floor(value)
	fraction := value - integer
	delta := max(0.5*(math.Nextafter(value, math.Inf(1))-value), math.Nextafter(0, 1))
	var frac []byte
	if fraction >= delta {
		for {
			fraction *= 36
			delta *= 36
			digit := int(fraction)
			frac = append(frac, digits[digit])
			fraction -= float64(digit)
			if fraction > 0.5 || (fraction == 0.5 && digit&1 == 1) {
				if fraction+delta > 1 {
					// Round up, carrying into earlier digits or the integer.
					for {
						if len(frac) == 0 {
							integer++
							break
						}
						last := strings.IndexByte(digits, frac[len(frac)-1])
						frac = frac[:len(frac)-1]
						if last+1 < 36 {
							frac = append(frac, digits[last+1])
							break
						}
					}
					break
				}
			}
			if fraction < delta {
				break
			}
		}
	}
	whole := strconv.FormatInt(int64(integer), 36)
	if len(frac) == 0 {
		return whole
	}
	return whole + "." + string(frac)
}

// twitterSyndicatedPost reads one public post without a token. The answer is
// reshaped into the API v2 form so photos, videos, tags and media host
// checks follow the same rules as token searches.
func (c *Client) twitterSyndicatedPost(ctx context.Context, s Source, id string, result Result) (Result, error) {
	if !postID.MatchString(id) {
		return result, &Error{Code: "invalid-query", Message: "Use id:123 alone for one X post."}
	}
	params := url.Values{"id": {id}, "lang": {"en"}, "token": {twitterSyndicationToken(id)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, twitterSyndicationURL+"?"+params.Encode(), nil)
	if err != nil {
		return result, fmt.Errorf("invalid provider request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "StashBooru/1.0 (https://github.com/Dusky-dev/StashBooru)")
	data, err := c.fetchJSON(ctx, s, req, responseLimit)
	var failure *Error
	if errors.As(err, &failure) && failure.status == http.StatusNotFound {
		return result, &Error{Code: "invalid-query", Message: "X shows no public post with this ID. It may be deleted, or need a signed-in account."}
	}
	if err != nil {
		return result, err
	}
	var post struct {
		Type      string `json:"__typename"`
		ID        string `json:"id_str"`
		Text      string `json:"text"`
		CreatedAt string `json:"created_at"`
		Likes     int64  `json:"favorite_count"`
		Sensitive bool   `json:"possibly_sensitive"`
		User      struct {
			ID         string `json:"id_str"`
			Name       string `json:"name"`
			ScreenName string `json:"screen_name"`
		} `json:"user"`
		Entities struct {
			Hashtags []struct {
				Text string `json:"text"`
			} `json:"hashtags"`
		} `json:"entities"`
		Media []struct {
			Type     string `json:"type"`
			URL      string `json:"media_url_https"`
			Original struct {
				Width  int64 `json:"width"`
				Height int64 `json:"height"`
			} `json:"original_info"`
			Video struct {
				Variants []struct {
					ContentType string `json:"content_type"`
					Bitrate     int64  `json:"bitrate"`
					URL         string `json:"url"`
				} `json:"variants"`
			} `json:"video_info"`
		} `json:"mediaDetails"`
	}
	if json.Unmarshal(data, &post) != nil {
		return result, extendedParseError()
	}
	if post.Type != "Tweet" || post.ID != id {
		return result, &Error{Code: "invalid-query", Message: "X does not show this post without signing in. It may be deleted, protected or age-restricted."}
	}
	if len(post.Media) > 20 {
		return result, extendedParseError()
	}
	hashtags := make([]map[string]string, 0, len(post.Entities.Hashtags))
	for _, tag := range post.Entities.Hashtags {
		hashtags = append(hashtags, map[string]string{"tag": tag.Text})
	}
	keys := make([]string, 0, len(post.Media))
	media := map[string]object{}
	for i, item := range post.Media {
		key := "s_" + strconv.Itoa(i)
		variants := make([]map[string]any, 0, len(item.Video.Variants))
		for _, variant := range item.Video.Variants {
			variants = append(variants, map[string]any{"content_type": variant.ContentType, "bit_rate": variant.Bitrate, "url": variant.URL})
		}
		shaped := map[string]any{"media_key": key, "type": item.Type, "width": item.Original.Width, "height": item.Original.Height, "variants": variants}
		if item.Type == "photo" {
			shaped["url"] = item.URL
		} else {
			shaped["preview_image_url"] = item.URL
		}
		var asObject object
		if encoded, err := json.Marshal(shaped); err != nil || json.Unmarshal(encoded, &asObject) != nil {
			return result, extendedParseError()
		}
		keys = append(keys, key)
		media[key] = asObject
	}
	raw, err := json.Marshal(map[string]any{
		"id": post.ID, "text": post.Text, "author_id": post.User.ID, "created_at": post.CreatedAt,
		"possibly_sensitive": post.Sensitive, "public_metrics": map[string]int64{"like_count": post.Likes},
		"entities": map[string]any{"hashtags": hashtags}, "attachments": map[string]any{"media_keys": keys},
	})
	var row object
	if err != nil || json.Unmarshal(raw, &row) != nil {
		return result, extendedParseError()
	}
	var user object
	userJSON, err := json.Marshal(map[string]string{"id": post.User.ID, "name": post.User.Name, "username": post.User.ScreenName})
	if err != nil || json.Unmarshal(userJSON, &user) != nil {
		return result, extendedParseError()
	}
	parsed, ok, err := parseTwitterPost(s, row, media, map[string]object{post.User.ID: user})
	if err != nil {
		return result, extendedParseError()
	}
	if !ok {
		result.SearchNotice = "This X post has no images or videos."
		return result, nil
	}
	result.Posts = []Post{parsed}
	result.SearchNotice = "Read without a token from X's public post data."
	return result, nil
}

func (c *Client) twitterUserID(ctx context.Context, s Source, handle string) (string, error) {
	key := s.Instance() + "\n" + strings.ToLower(handle)
	if id, ok := c.twitter.user(key); ok {
		return id, nil
	}
	data, err := c.twitterRequest(ctx, s, "/2/users/by/username/"+url.PathEscape(handle), url.Values{}, false)
	if err != nil {
		return "", err
	}
	var user struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &user) != nil || !postID.MatchString(user.Data.ID) {
		return "", &Error{Code: "invalid-query", Message: "X has no account @" + handle + "."}
	}
	c.twitter.setUser(key, user.Data.ID)
	return user.Data.ID, nil
}

// twitterIcon is the account's profile picture at 400x400, or
// ErrNoCreatorPicture for X's default avatar.
func (c *Client) twitterIcon(ctx context.Context, s Source, target string) (string, error) {
	id := strings.TrimPrefix(target, "user:")
	if !strings.HasPrefix(target, "user:") || !postID.MatchString(id) {
		return "", fmt.Errorf("profile pictures are available for X accounts (user:123)")
	}
	if s.APIKey == "" {
		return "", &Error{Code: "authentication", Message: "X requires your own API bearer token. Add it in this source's API key setting."}
	}
	data, err := c.twitterRequest(ctx, s, "/2/users/"+id, url.Values{"user.fields": {"profile_image_url"}}, false)
	if err != nil {
		return "", err
	}
	var user struct {
		Data struct {
			ProfileImageURL string `json:"profile_image_url"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &user) != nil {
		return "", extendedParseError()
	}
	raw := user.Data.ProfileImageURL
	if raw == "" || strings.Contains(raw, "default_profile_images") {
		return "", ErrNoCreatorPicture
	}
	raw = strings.Replace(raw, "_normal.", "_400x400.", 1)
	approved := s.mediaURL(raw)
	if approved == "" {
		return "", fmt.Errorf("the profile picture address is not on the source's media hosts")
	}
	return approved, nil
}

func parseTwitterPosts(s Source, rows []object, includes object) ([]Post, error) {
	var media, users []object
	if len(includes["media"]) > 0 && json.Unmarshal(includes["media"], &media) != nil {
		return nil, fmt.Errorf("invalid media")
	}
	if len(includes["users"]) > 0 && json.Unmarshal(includes["users"], &users) != nil {
		return nil, fmt.Errorf("invalid users")
	}
	mediaByKey := map[string]object{}
	for _, item := range media {
		mediaByKey[text(item["media_key"])] = item
	}
	usersByID := map[string]object{}
	for _, user := range users {
		usersByID[text(user["id"])] = user
	}
	posts := []Post{}
	for _, raw := range rows {
		post, ok, err := parseTwitterPost(s, raw, mediaByKey, usersByID)
		if err != nil {
			return nil, err
		}
		if ok {
			posts = append(posts, post)
		}
	}
	return posts, nil
}

func parseTwitterPost(s Source, raw object, media map[string]object, users map[string]object) (Post, bool, error) {
	id := text(raw["id"])
	if !postID.MatchString(id) || !ValidPostID(id) {
		return Post{}, false, fmt.Errorf("invalid X post ID")
	}
	uid := text(raw["author_id"])
	user := users[uid]
	handle := text(user["username"])
	postURL := "https://x.com/i/web/status/" + id
	if twitterHandle.MatchString(handle) {
		postURL = "https://x.com/" + handle + "/status/" + id
	}
	title := strings.Join(strings.Fields(text(raw["text"])), " ")
	if r := []rune(title); len(r) > 200 {
		title = string(r[:200])
	}
	p := Post{ID: id, RemoteID: id, SourceID: s.ID, PostURL: postURL, Title: title, Author: text(user["name"]), AuthorID: uid, CreatedAt: text(raw["created_at"]), Tags: []Tag{}, Position: 1, Rating: "safe"}
	if handle != "" {
		p.Author = "@" + handle
	}
	if string(raw["possibly_sensitive"]) == "true" {
		p.Rating = "explicit"
	}
	p.Score = number(child(raw["public_metrics"])["like_count"])
	if postID.MatchString(uid) {
		p.Tags = append(p.Tags, Tag{Name: "user:" + uid, Label: p.Author, Category: "artist"})
	}
	var hashtags []object
	_ = json.Unmarshal(child(raw["entities"])["hashtags"], &hashtags)
	for _, tag := range hashtags {
		if name := text(tag["tag"]); validTagText(name) && len(p.Tags) < 200 {
			p.Tags = append(p.Tags, Tag{Name: name, Category: "unknown"})
		}
	}
	var keys []string
	_ = json.Unmarshal(child(raw["attachments"])["media_keys"], &keys)
	if len(keys) > 20 {
		return Post{}, false, fmt.Errorf("too many media")
	}
	var assets []Post
	for _, key := range keys {
		item, found := media[key]
		if !found {
			continue
		}
		asset := twitterAsset(s, item)
		if asset.OriginalURL == "" && asset.PreviewURL == "" {
			continue
		}
		assets = append(assets, asset)
	}
	if len(assets) == 0 {
		return Post{}, false, nil
	}
	first := assets[0]
	p.OriginalURL, p.PreviewURL, p.SampleURL, p.Format, p.Filename, p.Width, p.Height, p.MediaNotice = first.OriginalURL, first.PreviewURL, first.SampleURL, first.Format, first.Filename, first.Width, first.Height, first.MediaNotice
	p.DownloadAvailable = p.OriginalURL != ""
	for i, asset := range assets[1:] {
		file := p
		file.Attachments, file.Tags = nil, nil
		file.ID = stableAssetID("p", "x:"+id+":"+strconv.Itoa(i+1))
		file.Position = i + 2
		file.OriginalURL, file.PreviewURL, file.SampleURL, file.Format, file.Filename, file.Width, file.Height, file.MediaNotice = asset.OriginalURL, asset.PreviewURL, asset.SampleURL, asset.Format, asset.Filename, asset.Width, asset.Height, asset.MediaNotice
		file.DownloadAvailable = file.OriginalURL != ""
		p.Attachments = append(p.Attachments, file)
	}
	return p, true, nil
}

// twitterAsset maps one X media item: photos at original size, videos and
// GIFs as their highest-bitrate MP4.
func twitterAsset(s Source, item object) Post {
	asset := Post{Width: number(item["width"]), Height: number(item["height"])}
	switch text(item["type"]) {
	case "photo":
		raw := text(item["url"])
		u, err := url.Parse(raw)
		if err != nil || raw == "" {
			return asset
		}
		ext := strings.TrimPrefix(path.Ext(u.Path), ".")
		base := strings.TrimSuffix(raw, "."+ext)
		if ext == "" {
			return asset
		}
		asset.OriginalURL = s.postMediaURL(base + "?format=" + url.QueryEscape(ext) + "&name=orig")
		asset.SampleURL = s.postMediaURL(base + "?format=" + url.QueryEscape(ext) + "&name=large")
		asset.PreviewURL = s.postMediaURL(base + "?format=" + url.QueryEscape(ext) + "&name=small")
		asset.Format = strings.ToLower(ext)
		asset.Filename = path.Base(u.Path)
	case "video", "animated_gif":
		var variants []object
		_ = json.Unmarshal(item["variants"], &variants)
		best, rate := "", int64(-1)
		for _, variant := range variants {
			if text(variant["content_type"]) == "video/mp4" && number(variant["bit_rate"]) > rate {
				best, rate = text(variant["url"]), number(variant["bit_rate"])
			}
		}
		asset.PreviewURL = s.postMediaURL(text(item["preview_image_url"]))
		asset.SampleURL = asset.PreviewURL
		asset.OriginalURL = s.postMediaURL(best)
		if asset.OriginalURL != "" {
			asset.Format = "mp4"
			u, _ := url.Parse(asset.OriginalURL)
			asset.Filename = path.Base(u.Path)
		} else {
			asset.MediaNotice = "X did not offer an MP4 for this video. Open the post on X."
		}
	}
	return asset
}
