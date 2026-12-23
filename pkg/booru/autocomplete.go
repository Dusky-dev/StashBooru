package booru

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type autocompleteEntry struct {
	// scope is the source and account the prefix was asked for.
	scope, prefix string
	items         []Suggestion
	expires       time.Time
}

// A site that just refused suggestions is not asked again for a moment, so
// each pause in typing does not send another request that fails.
const autocompleteFailureExpiry = 30 * time.Second

type autocompleteFailure struct {
	err     error
	expires time.Time
}

func autocompleteScope(source Source) string {
	sum := sha256.Sum256([]byte(source.Instance() + "\x00" + source.APIKey + "\x00" + source.Login + "\x00" + source.UserID + "\x00" + source.Cookies))
	return hex.EncodeToString(sum[:])
}

// RememberedSuggestions answers from recent suggestions of the same source
// without asking it: those for this prefix, or else for its longest known
// beginning, narrowed to the names that start with it.
func (c *Client) RememberedSuggestions(source Source, prefix string) []Suggestion {
	prefix = strings.ToLower(strings.TrimSpace(prefix))
	scope := autocompleteScope(source)
	c.autocompleteMu.Lock()
	defer c.autocompleteMu.Unlock()
	for end := len(prefix); end >= 2; end-- {
		entry, ok := c.autocompleteCache[scope+"\x00"+prefix[:end]]
		if !ok || time.Now().After(entry.expires) {
			continue
		}
		items := []Suggestion{}
		for _, item := range entry.items {
			if end == len(prefix) || strings.HasPrefix(strings.ToLower(item.Name), prefix) {
				items = append(items, item)
			}
		}
		return items
	}
	return []Suggestion{}
}

func ValidatePrefix(prefix string) bool {
	prefix = strings.TrimSpace(prefix)
	return len(prefix) >= 2 && len(prefix) <= 80 && validTagText(prefix) && !strings.ContainsAny(prefix, "*?\\\"")
}

// Autocomplete queries only a configured source. Results and credentials are
// isolated in a bounded, short-lived cache; errors are never cached as success.
func (c *Client) Autocomplete(ctx context.Context, source Source, prefix string) ([]Suggestion, error) {
	if source.Validate() != nil || !ValidatePrefix(prefix) {
		return nil, &Error{Code: "invalid-query", Message: "Enter a tag prefix of 2–80 bytes without query operators."}
	}
	if err := ctx.Err(); err != nil {
		return nil, requestError(ctx)
	}
	if source.isRule34() && (source.APIKey == "" || source.UserID == "") {
		return nil, &Error{Code: "authentication", Message: "Rule34.xxx requires an API key and user ID. Save both in Booru Settings > Sources."}
	}
	if source.Engine == "pixiv" || source.Engine == "twitter" || source.Engine == "nitter" || source.Engine == "xweb" || source.Engine == "pawchive" || source.Engine == "kemono" || source.Engine == "shimmie" {
		return nil, &Error{Code: "autocomplete", Message: "Live completion unavailable for this engine; install an optional CSV database."}
	}
	prefix = strings.ToLower(strings.TrimSpace(prefix))
	if source.Engine == "philomena" && len(prefix) < 3 {
		return []Suggestion{}, nil
	}
	scope := autocompleteScope(source)
	key := scope + "\x00" + prefix
	c.autocompleteMu.Lock()
	entry, found := c.autocompleteCache[key]
	failed := c.autocompleteFailed[scope]
	c.autocompleteMu.Unlock()
	if found && time.Now().Before(entry.expires) {
		return append([]Suggestion{}, entry.items...), nil
	}
	if time.Now().Before(failed.expires) {
		return nil, failed.err
	}
	// A search must never wait for suggestions.
	ctx, cancel := context.WithTimeout(YieldToSearches(ctx), 8*time.Second)
	defer cancel()
	req, err := source.autocompleteRequest(ctx, prefix)
	if err != nil {
		return nil, err
	}
	data, err := c.fetchJSON(ctx, source, req, 512<<10)
	if err != nil {
		if ctx.Err() == nil {
			c.rememberAutocompleteFailure(scope, err)
		}
		return nil, err
	}
	items, err := parseAutocomplete(source.Engine, data)
	if err != nil {
		err = &Error{Code: "invalid-response", Message: "Provider returned unsupported autocomplete data."}
		c.rememberAutocompleteFailure(scope, err)
		return nil, err
	}
	c.autocompleteMu.Lock()
	if c.autocompleteCache == nil {
		c.autocompleteCache = map[string]autocompleteEntry{}
	}
	if len(c.autocompleteCache) >= 512 {
		for old := range c.autocompleteCache {
			delete(c.autocompleteCache, old)
			break
		}
	}
	c.autocompleteCache[key] = autocompleteEntry{scope, prefix, append([]Suggestion{}, items...), time.Now().Add(5 * time.Minute)}
	c.autocompleteMu.Unlock()
	return items, nil
}

func (c *Client) rememberAutocompleteFailure(scope string, err error) {
	c.autocompleteMu.Lock()
	defer c.autocompleteMu.Unlock()
	if c.autocompleteFailed == nil || len(c.autocompleteFailed) >= 64 {
		c.autocompleteFailed = map[string]autocompleteFailure{}
	}
	c.autocompleteFailed[scope] = autocompleteFailure{err, time.Now().Add(autocompleteFailureExpiry)}
}

// isSafebooruOrg matches safebooru.org itself by exact host.
func (s Source) isSafebooruOrg() bool {
	u, err := url.Parse(s.URL)
	return err == nil && s.Engine == "gelbooru" && strings.EqualFold(u.Hostname(), "safebooru.org")
}

func (s Source) autocompleteRequest(ctx context.Context, prefix string) (*http.Request, error) {
	base := strings.TrimRight(s.URL, "/")
	path := "/tags.json"
	values := url.Values{"search[name_matches]": {prefix + "*"}, "search[order]": {"count"}, "limit": {"20"}}
	switch s.Engine {
	case "danbooru":
		path = "/autocomplete.json"
		values = url.Values{"search[type]": {"tag_query"}, "search[query]": {prefix}, "limit": {"20"}}
	case "gelbooru":
		path = "/index.php"
		values = url.Values{"page": {"autocomplete2"}, "term": {prefix}, "type": {"tag_query"}, "limit": {"20"}}
		switch {
		case s.isRule34():
			base, path = s.rule34APIBase(), "/autocomplete.php"
			values = url.Values{"q": {prefix}, "api_key": {s.APIKey}, "user_id": {s.UserID}}
		case s.isSafebooruOrg():
			// It redirects autocomplete2 to its home page.
			path, values = "/autocomplete.php", url.Values{"q": {prefix}}
		case s.APIKey != "":
			values.Set("api_key", s.APIKey)
			values.Set("user_id", s.UserID)
		}
	case "moebooru":
		path = "/tag.json"
		values = url.Values{"name": {prefix + "*"}, "order": {"count"}, "limit": {"20"}}
	case "philomena":
		// The documented tag search. /autocomplete/tags is part of the website
		// and answers apps with a bot check.
		path = "/api/v1/json/search/tags"
		values = url.Values{"q": {philomenaPrefixQuery(prefix)}, "per_page": {"20"}}
		if s.APIKey != "" {
			values.Set("key", s.APIKey)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+values.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("invalid autocomplete request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "StashBooru/1.0 (https://github.com/Dusky-dev/StashBooru)")
	req.Header.Set("Referer", strings.TrimRight(s.URL, "/")+"/")
	if (s.Engine == "danbooru" || s.Engine == "e621") && s.APIKey != "" {
		req.SetBasicAuth(s.Login, s.APIKey)
	}
	return req, nil
}

// philomenaPrefixQuery escapes search syntax so a tag's own characters, such
// as the parentheses in "twilight sparkle (alicorn)", are matched as text.
func philomenaPrefixQuery(prefix string) string {
	var out strings.Builder
	for _, r := range prefix {
		if strings.ContainsRune(`\()!-~^&|,"*?`, r) {
			out.WriteByte('\\')
		}
		out.WriteRune(r)
	}
	return out.String() + "*"
}

func parseAutocomplete(engine string, data []byte) ([]Suggestion, error) {
	var rows []map[string]json.RawMessage
	if engine == "philomena" {
		var envelope struct {
			Tags json.RawMessage `json:"tags"`
		}
		if json.Unmarshal(data, &envelope) != nil {
			return nil, fmt.Errorf("invalid tags")
		}
		data = envelope.Tags
	}
	if json.Unmarshal(data, &rows) != nil || rows == nil {
		return nil, fmt.Errorf("invalid tags")
	}
	if len(rows) > 200 {
		return nil, fmt.Errorf("too many suggestions")
	}
	items := []Suggestion{}
	seen := map[string]bool{}
	for _, row := range rows {
		name := text(row["value"])
		if name == "" {
			name = text(row["name"])
		}
		if !validTagText(name) || (engine != "philomena" && strings.ContainsFunc(name, unicode.IsSpace)) || seen[name] {
			continue
		}
		category := text(row["category"])
		if category == "" {
			category = text(row["type"])
		}
		category = suggestionCategory(engine, category, name)
		count := number(row["post_count"])
		if count == 0 {
			count = number(row["count"])
		}
		if count == 0 {
			count = number(row["images"])
		}
		if engine == "gelbooru" && count == 0 {
			label := text(row["label"])
			if at := strings.LastIndex(label, " ("); at >= 0 {
				count, _ = strconv.ParseInt(strings.TrimSuffix(label[at+2:], ")"), 10, 64)
			}
		}
		if count < 0 {
			count = 0
		}
		seen[name] = true
		items = append(items, Suggestion{Name: name, Category: category, Count: count})
	}
	if len(rows) > 0 && len(items) == 0 {
		return nil, fmt.Errorf("no valid suggestions")
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Count > items[j].Count })
	if len(items) > 20 {
		items = items[:20]
	}
	return items, nil
}

func suggestionCategory(engine, category, name string) string {
	if engine == "philomena" {
		if strings.HasPrefix(name, "artist:") {
			return "artist"
		}
		if strings.HasPrefix(name, "series:") {
			return "copyright"
		}
		if category == "oc" {
			return "character"
		}
	}
	numeric := map[string]string{"0": "general", "1": "artist", "3": "copyright", "4": "character", "5": "meta"}
	if engine == "moebooru" {
		numeric["5"], numeric["6"] = "circle", "faults"
	}
	if engine == "e621" {
		numeric["2"], numeric["5"], numeric["6"], numeric["7"], numeric["8"] = "contributor", "species", "invalid", "meta", "lore"
	}
	if value, ok := numeric[category]; ok {
		return value
	}
	switch category {
	case "artist", "copyright", "character", "general", "meta", "species", "lore", "circle", "faults", "contributor", "invalid":
		return category
	}
	return "unknown"
}
