package booru

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// X login cookies (experimental, off by default) browse X the way its own
// web app does, with the user's signed-in session: the auth_token and ct0
// cookies, saved in the source's API key. It is free but unofficial: X may
// lock or suspend an account it sees doing this, and X changes these
// internal endpoints every few weeks, which breaks it until StashBooru is
// updated. Queries match the Twitter / X source:
//
//	@handle      that account's media tab
//	id:<id>      one post (a pasted x.com or twitter.com link too)
//	other text   a Latest search with filter:media
//
// The cookies are sent only to x.com; they are never logged or returned.

const (
	xwebAPI    = "https://x.com/i/api"
	xwebBearer = "AAAAAAAAAAAAAAAAAAAAANRILgAAAAAAnNwIzUejRCOuH5E6I8xnZz4puTs%3D1Zv7ttfk8LF81IUq16cHjhLTvJu4FA33AGWWjCpTnA"
	// A desktop browser's User-Agent: X answers its web API differently
	// for unknown clients.
	xwebUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36"

	// Query IDs of X's web GraphQL operations, December 2026.
	xwebUserByScreenName = "/graphql/ck5KkZ8t5cOmoLssopN99Q/UserByScreenName"
	xwebUserMedia        = "/graphql/jCRhbOzdgOHp6u9H4g2tEg/UserMedia"
	xwebSearchTimeline   = "/graphql/4fpceYZ6-YQCx_JSl_Cn_A/SearchTimeline"
)

var xwebUserFeatures = map[string]bool{
	"hidden_profile_subscriptions_enabled":                              true,
	"payments_enabled":                                                  false,
	"rweb_xchat_enabled":                                                false,
	"profile_label_improvements_pcf_label_in_post_enabled":              true,
	"rweb_tipjar_consumption_enabled":                                   true,
	"verified_phone_label_enabled":                                      false,
	"highlights_tweets_tab_ui_enabled":                                  true,
	"responsive_web_twitter_article_notes_tab_enabled":                  true,
	"subscriptions_feature_can_gift_premium":                            true,
	"creator_subscriptions_tweet_preview_api_enabled":                   true,
	"responsive_web_graphql_skip_user_profile_image_extensions_enabled": false,
	"responsive_web_graphql_timeline_navigation_enabled":                true,
	"subscriptions_verification_info_is_identity_verified_enabled":      true,
	"subscriptions_verification_info_verified_since_enabled":            true,
}

var xwebTimelineFeatures = map[string]bool{
	"rweb_video_screen_enabled": false,
	"payments_enabled":          false,
	"rweb_xchat_enabled":        false,
	"profile_label_improvements_pcf_label_in_post_enabled":                    true,
	"rweb_tipjar_consumption_enabled":                                         true,
	"verified_phone_label_enabled":                                            false,
	"creator_subscriptions_tweet_preview_api_enabled":                         true,
	"responsive_web_graphql_timeline_navigation_enabled":                      true,
	"responsive_web_graphql_skip_user_profile_image_extensions_enabled":       false,
	"premium_content_api_read_enabled":                                        false,
	"communities_web_enable_tweet_community_results_fetch":                    true,
	"c9s_tweet_anatomy_moderator_badge_enabled":                               true,
	"responsive_web_grok_analyze_button_fetch_trends_enabled":                 false,
	"responsive_web_grok_analyze_post_followups_enabled":                      true,
	"responsive_web_jetfuel_frame":                                            true,
	"responsive_web_grok_share_attachment_enabled":                            true,
	"articles_preview_enabled":                                                true,
	"responsive_web_edit_tweet_api_enabled":                                   true,
	"graphql_is_translatable_rweb_tweet_is_translatable_enabled":              true,
	"view_counts_everywhere_api_enabled":                                      true,
	"longform_notetweets_consumption_enabled":                                 true,
	"responsive_web_twitter_article_tweet_consumption_enabled":                true,
	"tweet_awards_web_tipping_enabled":                                        false,
	"responsive_web_grok_show_grok_translated_post":                           false,
	"responsive_web_grok_analysis_button_from_backend":                        true,
	"creator_subscriptions_quote_tweet_preview_enabled":                       false,
	"freedom_of_speech_not_reach_fetch_enabled":                               true,
	"standardized_nudges_misinfo":                                             true,
	"tweet_with_visibility_results_prefer_gql_limited_actions_policy_enabled": true,
	"longform_notetweets_rich_text_read_enabled":                              true,
	"longform_notetweets_inline_media_enabled":                                true,
	"responsive_web_grok_image_annotation_enabled":                            true,
	"responsive_web_grok_imagine_annotation_enabled":                          true,
	"responsive_web_grok_community_note_auto_translation_is_enabled":          false,
	"responsive_web_enhance_cards_enabled":                                    false,
}

// xwebState caches the transaction-ID ingredients per cookie set; X
// rotates them, so they are fetched again after three hours or a 404.
type xwebState struct {
	mu           sync.Mutex
	transactions map[string]xwebTransactionEntry
}

type xwebTransactionEntry struct {
	transaction *xTransaction
	fetched     time.Time
}

// xwebCookies reads auth_token and ct0 from the saved API key: either
// "auth_token=…; ct0=…" (a copied Cookie header works too) or the two
// values separated by a space, comma or newline.
func xwebCookies(raw string) (auth, csrf string, ok bool) {
	raw = strings.TrimSpace(raw)
	if strings.Contains(raw, "=") {
		for _, part := range strings.Split(raw, ";") {
			name, value, found := strings.Cut(strings.TrimSpace(part), "=")
			if !found {
				continue
			}
			switch strings.TrimSpace(name) {
			case "auth_token":
				auth = strings.TrimSpace(value)
			case "ct0":
				csrf = strings.TrimSpace(value)
			}
		}
	} else if fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' }); len(fields) == 2 {
		auth, csrf = fields[0], fields[1]
	}
	valid := func(v string) bool {
		if v == "" || len(v) > 512 {
			return false
		}
		for _, r := range v {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
				return false
			}
		}
		return true
	}
	return auth, csrf, valid(auth) && valid(csrf)
}

func (c *Client) xwebTransaction(ctx context.Context, s Source, refresh bool) (*xTransaction, error) {
	auth, csrf, _ := xwebCookies(s.APIKey)
	key := s.Instance() + "\n" + auth
	c.xweb.mu.Lock()
	entry, found := c.xweb.transactions[key]
	c.xweb.mu.Unlock()
	if found && !refresh && time.Since(entry.fetched) < 3*time.Hour {
		return entry.transaction, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://x.com/home", nil)
	if err != nil {
		return nil, fmt.Errorf("invalid provider request")
	}
	xwebHeaders(req, auth, csrf, false)
	page, err := c.fetchHTMLPrefix(ctx, s, req, 4<<20)
	if err != nil {
		return nil, xwebError(err)
	}
	hash := xOndemandHash(string(page))
	if hash == "" {
		return nil, &Error{Code: "authentication", Message: "x.com did not show its signed-in page for these cookies. Copy fresh auth_token and ct0 cookies from a browser signed in to X."}
	}
	scriptReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://abs.twimg.com/responsive-web/client-web/ondemand.s."+url.PathEscape(hash)+"a.js", nil)
	if err != nil {
		return nil, fmt.Errorf("invalid provider request")
	}
	scriptReq.Header.Set("User-Agent", xwebUserAgent)
	script, err := c.fetchJSON(ctx, s, scriptReq, responseLimit)
	if err != nil {
		return nil, &Error{Code: "provider-error", Message: "X's ondemand.s script could not be read, so requests cannot be signed. X may have changed its web app."}
	}
	transaction, err := newXTransaction(string(page), string(script))
	if err != nil {
		return nil, &Error{Code: "provider-error", Message: "X's web app changed (" + err.Error() + "), so requests cannot be signed. StashBooru needs an update."}
	}
	c.xweb.mu.Lock()
	if c.xweb.transactions == nil || len(c.xweb.transactions) > 64 {
		c.xweb.transactions = map[string]xwebTransactionEntry{}
	}
	c.xweb.transactions[key] = xwebTransactionEntry{transaction: transaction, fetched: time.Now()}
	c.xweb.mu.Unlock()
	return transaction, nil
}

func xwebHeaders(req *http.Request, auth, csrf string, api bool) {
	req.Header.Set("User-Agent", xwebUserAgent)
	req.Header.Set("Cookie", "auth_token="+auth+"; ct0="+csrf)
	if !api {
		req.Header.Set("Accept", "text/html")
		return
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Referer", "https://x.com/")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+xwebBearer)
	req.Header.Set("X-Csrf-Token", csrf)
	req.Header.Set("X-Twitter-Auth-Type", "OAuth2Session")
	req.Header.Set("X-Twitter-Active-User", "yes")
	req.Header.Set("X-Twitter-Client-Language", "en")
}

func xwebError(err error) error {
	var failure *Error
	if !errors.As(err, &failure) {
		return err
	}
	switch failure.status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return &Error{Code: "authentication", Message: "X rejected your login cookies: they may have expired or been signed out, or X locked the account. Copy fresh auth_token and ct0 cookies from a signed-in browser."}
	case http.StatusNotFound:
		return &Error{Code: "provider-error", Message: "X did not recognise this request. X changes its web app every few weeks; StashBooru may need an update."}
	case http.StatusTooManyRequests:
		return &Error{Code: "rate-limited", Message: "X rate limit reached for your account. Wait before retrying.", RetryAfter: failure.RetryAfter}
	}
	return err
}

func (c *Client) xwebCall(ctx context.Context, s Source, endpoint string, params url.Values) (object, error) {
	auth, csrf, ok := xwebCookies(s.APIKey)
	if !ok {
		return nil, &Error{Code: "authentication", Message: "Save your X auth_token and ct0 cookies in this source's API key, as auth_token=…; ct0=…"}
	}
	for attempt := 0; ; attempt++ {
		transaction, err := c.xwebTransaction(ctx, s, attempt > 0)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, xwebAPI+endpoint+"?"+params.Encode(), nil)
		if err != nil {
			return nil, fmt.Errorf("invalid provider request")
		}
		xwebHeaders(req, auth, csrf, true)
		req.Header.Set("X-Client-Transaction-Id", transaction.generate(http.MethodGet, "/i/api"+endpoint, time.Now(), rand.IntN(16)))
		data, err := c.fetchJSON(ctx, s, req, responseLimit)
		var failure *Error
		if errors.As(err, &failure) && failure.status == http.StatusNotFound && attempt == 0 {
			// A stale transaction key also answers 404: refetch it once.
			continue
		}
		if err != nil {
			return nil, xwebError(err)
		}
		var answer struct {
			Data   object `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		if json.Unmarshal(data, &answer) != nil {
			return nil, extendedParseError()
		}
		if answer.Data == nil && len(answer.Errors) > 0 {
			message := answer.Errors[0].Message
			if r := []rune(message); len(r) > 200 {
				message = string(r[:200])
			}
			if strings.Contains(message, "temporarily locked") {
				return nil, &Error{Code: "authentication", Message: "X says this account is temporarily locked. Unlock it on x.com before trying again."}
			}
			return nil, &Error{Code: "provider-error", Message: "X could not answer. X said: " + message}
		}
		return answer.Data, nil
	}
}

func xwebJSON(value any) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func (c *Client) xwebUserID(ctx context.Context, s Source, handle string) (string, error) {
	key := s.Instance() + "\nweb\n" + strings.ToLower(handle)
	if id, ok := c.twitter.user(key); ok {
		return id, nil
	}
	data, err := c.xwebCall(ctx, s, xwebUserByScreenName, url.Values{
		"variables":    {xwebJSON(map[string]any{"screen_name": handle, "withGrokTranslatedBio": false})},
		"features":     {xwebJSON(xwebUserFeatures)},
		"fieldToggles": {xwebJSON(map[string]bool{"withAuxiliaryUserLabels": true})},
	})
	if err != nil {
		return "", err
	}
	result := child(child(data["user"])["result"])
	id := text(result["rest_id"])
	if !postID.MatchString(id) {
		if message := text(result["message"]); message != "" {
			return "", &Error{Code: "invalid-query", Message: "X could not show @" + handle + ": " + message}
		}
		return "", &Error{Code: "invalid-query", Message: "X has no account @" + handle + "."}
	}
	c.twitter.setUser(key, id)
	return id, nil
}

func (c *Client) searchXWeb(ctx context.Context, s Source, query string, page, limit int, options SearchOptions) (Result, error) {
	result := Result{SourceID: s.ID, Page: page, Limit: limit, Posts: []Post{}, FetchedAt: time.Now().UTC()}
	if !options.Validate() || options.Rating != "" || (options.Sort != "" && options.Sort != "newest") {
		return result, &Error{Code: "unsupported-filter", Message: "X lists newest posts first and has no rating filter. Clear sort/rating controls."}
	}
	query = strings.TrimSpace(query)
	if match := twitterPostLink.FindStringSubmatch(query); match != nil {
		query = "id:" + match[1]
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	size := min(max(limit, 20), 100)
	var endpoint string
	variables := map[string]any{"count": size}
	path := []string{"user", "result", "timeline", "timeline"}
	switch {
	case strings.HasPrefix(query, "id:"):
		if page > 1 {
			return result, nil
		}
		return c.twitterPublicPost(ctx, s, strings.TrimPrefix(query, "id:"), result)
	case query == "" || query == "*":
		return result, &Error{Code: "invalid-query", Message: "Enter @handle, id:123 or search words."}
	case strings.HasPrefix(query, "@") && !strings.Contains(query, " "):
		match := twitterHandle.FindStringSubmatch(query)
		if match == nil {
			return result, &Error{Code: "invalid-query", Message: "X handles have 1-15 letters, digits or underscores."}
		}
		id, err := c.xwebUserID(ctx, s, match[1])
		if err != nil {
			return result, err
		}
		endpoint = xwebUserMedia
		variables["userId"] = id
		variables["includePromotedContent"] = false
		variables["withClientEventToken"] = false
		variables["withBirdwatchNotes"] = false
		variables["withVoice"] = true
	default:
		endpoint = xwebSearchTimeline
		variables["rawQuery"] = query + " filter:media"
		variables["querySource"] = "typed_query"
		variables["product"] = "Latest"
		variables["withGrokTranslatedBio"] = false
		path = []string{"search_by_raw_query", "search_timeline", "timeline"}
	}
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
		pageVariables := map[string]any{}
		for key, value := range variables {
			pageVariables[key] = value
		}
		if token != "" {
			pageVariables["cursor"] = token
		}
		data, err := c.xwebCall(ctx, s, endpoint, url.Values{
			"variables":    {xwebJSON(pageVariables)},
			"features":     {xwebJSON(xwebTimelineFeatures)},
			"fieldToggles": {xwebJSON(map[string]bool{"withArticlePlainText": false})},
		})
		if err != nil {
			return result, err
		}
		tweets, next, err := xwebTimeline(data, path)
		if err != nil {
			return result, err
		}
		if next == token || len(tweets) == 0 {
			next = ""
		}
		if next != "" {
			c.twitter.set(twitterCursorKey(s, endpoint, query, size, p+1), next)
		}
		if p == page {
			for _, tweet := range tweets {
				if post, ok := xwebPost(s, tweet); ok {
					result.Posts = append(result.Posts, post)
				}
			}
			result.Limit = size
			result.HasMore = next != "" && page < MaxPage
			result.SearchNotice = "Read with your X login cookies (experimental)."
			return result, nil
		}
		if next == "" {
			return result, nil
		}
		token = next
	}
}

// xwebTimeline collects a timeline's tweet results and its bottom cursor.
func xwebTimeline(data object, path []string) ([]object, string, error) {
	timeline := data
	for i, key := range path {
		next := child(timeline[key])
		if next == nil && key == "timeline" && i == 2 {
			next = child(timeline["timeline_v2"])
		}
		if next == nil {
			return nil, "", &Error{Code: "invalid-query", Message: "X did not show these posts: the account may be protected, suspended or blocking you."}
		}
		timeline = next
	}
	var instructions []object
	if json.Unmarshal(timeline["instructions"], &instructions) != nil {
		return nil, "", extendedParseError()
	}
	var entries []object
	cursor := ""
	for _, instruction := range instructions {
		var list []object
		switch text(instruction["type"]) {
		case "TimelineAddEntries":
			_ = json.Unmarshal(instruction["entries"], &list)
		case "TimelineAddToModule":
			_ = json.Unmarshal(instruction["moduleItems"], &list)
		case "TimelineReplaceEntry":
			entry := child(instruction["entry"])
			if strings.HasPrefix(text(entry["entryId"]), "cursor-bottom-") {
				cursor = text(child(entry["content"])["value"])
			}
		}
		entries = append(entries, list...)
	}
	var tweets []object
	for _, entry := range entries {
		id := text(entry["entryId"])
		content := child(entry["content"])
		switch {
		case strings.HasPrefix(id, "cursor-bottom-"):
			if value := text(content["value"]); value != "" {
				cursor = value
			} else {
				cursor = text(child(content["itemContent"])["value"])
			}
		case strings.HasPrefix(id, "profile-grid-") || strings.HasPrefix(id, "search-grid-"):
			if content != nil {
				var items []object
				_ = json.Unmarshal(content["items"], &items)
				for _, item := range items {
					tweets = append(tweets, xwebTweetResult(item))
				}
			} else {
				tweets = append(tweets, xwebTweetResult(entry))
			}
		case strings.HasPrefix(id, "tweet-"):
			tweets = append(tweets, xwebTweetResult(entry))
		}
	}
	out := tweets[:0]
	for _, tweet := range tweets {
		if tweet != nil {
			out = append(out, tweet)
		}
	}
	if len(cursor) > 1024 {
		cursor = ""
	}
	return out, cursor, nil
}

func xwebTweetResult(entry object) object {
	holder := child(entry["content"])
	if holder == nil {
		holder = child(entry["item"])
	}
	item := child(holder["itemContent"])
	if item == nil || item["promotedMetadata"] != nil {
		return nil
	}
	tweet := child(child(item["tweet_results"])["result"])
	if inner := child(tweet["tweet"]); inner != nil {
		tweet = inner
	}
	if child(tweet["legacy"]) == nil {
		return nil
	}
	return tweet
}

// xwebPost reshapes one web tweet into the API v2 form parseTwitterPost
// reads, so media, tags and host checks match the other X sources.
func xwebPost(s Source, tweet object) (Post, bool) {
	legacy := child(tweet["legacy"])
	if child(legacy["retweeted_status_result"]) != nil {
		return Post{}, false
	}
	user := child(child(child(tweet["core"])["user_results"])["result"])
	userID := text(user["rest_id"])
	handle, name := text(child(user["core"])["screen_name"]), text(child(user["core"])["name"])
	if handle == "" {
		handle, name = text(child(user["legacy"])["screen_name"]), text(child(user["legacy"])["name"])
	}
	id := text(legacy["id_str"])
	if id == "" {
		id = text(tweet["rest_id"])
	}
	created := text(legacy["created_at"])
	if when, err := time.Parse(time.RubyDate, created); err == nil {
		created = when.UTC().Format(time.RFC3339)
	}
	var hashtags []struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(child(legacy["entities"])["hashtags"], &hashtags)
	tags := make([]map[string]string, 0, len(hashtags))
	for _, tag := range hashtags {
		tags = append(tags, map[string]string{"tag": tag.Text})
	}
	var media []struct {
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
	}
	_ = json.Unmarshal(child(legacy["extended_entities"])["media"], &media)
	if len(media) > 20 {
		media = media[:20]
	}
	keys := []string{}
	shapedMedia := map[string]object{}
	for i, item := range media {
		key := "w_" + strconv.Itoa(i)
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
		if json.Unmarshal([]byte(xwebJSON(shaped)), &asObject) != nil {
			continue
		}
		keys = append(keys, key)
		shapedMedia[key] = asObject
	}
	var row, author object
	if json.Unmarshal([]byte(xwebJSON(map[string]any{
		"id": id, "text": text(legacy["full_text"]), "author_id": userID, "created_at": created,
		"possibly_sensitive": string(legacy["possibly_sensitive"]) == "true", "public_metrics": map[string]int64{"like_count": number(legacy["favorite_count"])},
		"entities": map[string]any{"hashtags": tags}, "attachments": map[string]any{"media_keys": keys},
	})), &row) != nil || json.Unmarshal([]byte(xwebJSON(map[string]string{"id": userID, "name": name, "username": handle})), &author) != nil {
		return Post{}, false
	}
	post, ok, err := parseTwitterPost(s, row, shapedMedia, map[string]object{userID: author})
	return post, ok && err == nil
}
