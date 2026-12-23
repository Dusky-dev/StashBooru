// Package booru provides bounded read-only searches across booru API families.
// Remote post identity never substitutes for a native catalogue media ID.
package booru

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const MaxPage = 750
const MaxLimit = 50

var sourceID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// Source is server-owned configuration. Credentials must never be serialized
// into the public Sources response, browser URLs, or transport errors.
type Source struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Engine        string   `json:"engine"`
	URL           string   `json:"url"`
	MediaHosts    []string `json:"mediaHosts,omitempty"`
	BlacklistTags []string `json:"blacklistTags,omitempty"`
	Login         string   `json:"login,omitempty"`
	APIKey        string   `json:"apiKey,omitempty"`
	UserID        string   `json:"userID,omitempty"`
	// Cookies is a "name=value; name=value" header for the site itself.
	Cookies  string `json:"cookies,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

type PublicSource struct {
	Instance              string `json:"instance"`
	ID                    string `json:"id"`
	Name                  string `json:"name"`
	Engine                string `json:"engine"`
	URL                   string `json:"url"`
	QueryHelp             string `json:"queryHelp"`
	CredentialsConfigured bool   `json:"credentialsConfigured"`
	Authentication        string `json:"authentication"`
	CategorizedTags       bool   `json:"categorizedTags"`
	AccountFavorites      bool   `json:"accountFavorites"`
}

func Defaults() []Source {
	return []Source{
		{ID: "danbooru", Name: "Danbooru", Engine: "danbooru", URL: "https://danbooru.donmai.us", MediaHosts: []string{"donmai.us"}},
		{ID: "safebooru-donmai", Name: "Safebooru (Danbooru)", Engine: "danbooru", URL: "https://safebooru.donmai.us", MediaHosts: []string{"donmai.us"}},
		{ID: "gelbooru", Name: "Gelbooru", Engine: "gelbooru", URL: "https://gelbooru.com"},
		{ID: "safebooru", Name: "Safebooru", Engine: "gelbooru", URL: "https://safebooru.org"},
		{ID: "rule34", Name: "Rule34", Engine: "gelbooru", URL: "https://rule34.xxx"},
		{ID: "yandere", Name: "Yande.re", Engine: "moebooru", URL: "https://yande.re"},
		{ID: "konachan", Name: "Konachan", Engine: "moebooru", URL: "https://konachan.com"},
		{ID: "e621", Name: "e621", Engine: "e621", URL: "https://e621.net"},
		{ID: "e926", Name: "e926", Engine: "e621", URL: "https://e926.net", MediaHosts: []string{"e621.net"}},
		{ID: "derpibooru", Name: "Derpibooru", Engine: "philomena", URL: "https://derpibooru.org", MediaHosts: []string{"derpicdn.net"}},
		{ID: "paheal", Name: "Paheal", Engine: "shimmie", URL: "https://rule34.paheal.net", MediaHosts: []string{"paheal.net"}},
		{ID: "pixiv", Name: "Pixiv", Engine: "pixiv", URL: "https://app-api.pixiv.net", MediaHosts: []string{"pximg.net"}},
		{ID: "pawchive", Name: "Pawchive", Engine: "pawchive", URL: "https://pawchive.pw", MediaHosts: []string{"file.pawchive.pw", "img.pawchive.pw"}},
		{ID: "kemono", Name: "Kemono", Engine: "kemono", URL: "https://kemono.cr", MediaHosts: []string{"kemono.su"}},
		{ID: "twitter", Name: "Twitter / X", Engine: "twitter", URL: "https://api.x.com", MediaHosts: []string{"twimg.com"}},
	}
}

// Configure overlays complete source definitions on presets. An ID-only disabled
// entry removes a preset. No arbitrary scripts, HTML scraping or browser secrets.
func Configure(data []byte) ([]Source, error) {
	sources := Defaults()
	if len(data) > 0 {
		var configured []Source
		decoder := json.NewDecoder(strings.NewReader(string(data)))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&configured); err != nil {
			return nil, fmt.Errorf("invalid booru-browser.json: %w", err)
		}
		if configured == nil || decoder.Decode(new(any)) != io.EOF {
			return nil, fmt.Errorf("booru-browser.json must contain one source array")
		}
		if len(configured) > 64 {
			return nil, fmt.Errorf("booru-browser.json supports at most 64 entries")
		}
		seen := map[string]bool{}
		for _, source := range configured {
			if !sourceID.MatchString(source.ID) || seen[source.ID] {
				return nil, fmt.Errorf("source IDs must be unique lowercase letters, digits, underscores or hyphens")
			}
			seen[source.ID] = true
			sources = slices.DeleteFunc(sources, func(existing Source) bool { return existing.ID == source.ID })
			if !source.Disabled {
				sources = append(sources, source)
			}
		}
	}
	for _, source := range sources {
		if err := source.Validate(); err != nil {
			return nil, fmt.Errorf("source %s: %w", source.ID, err)
		}
	}
	return sources, nil
}

func (s Source) Validate() error {
	if !sourceID.MatchString(s.ID) || strings.TrimSpace(s.Name) == "" || len(s.Name) > 120 {
		return fmt.Errorf("invalid source ID or name")
	}
	if !slices.Contains([]string{"danbooru", "gelbooru", "moebooru", "e621", "philomena", "shimmie", "pixiv", "pawchive", "kemono", "twitter", "nitter", "xweb"}, s.Engine) {
		return fmt.Errorf("unsupported API engine")
	}
	if err := validateBlacklistTags(s.BlacklistTags); err != nil {
		return err
	}
	if len(s.URL) > 2048 || len(s.MediaHosts) > 64 {
		return fmt.Errorf("source URL is limited to 2048 bytes and at most 64 image hosts")
	}
	u, err := url.Parse(s.URL)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !publicHostname(u.Hostname()) || (u.Port() != "" && u.Port() != "443") {
		return fmt.Errorf("source URL must be public HTTPS without credentials, query, fragment or custom port")
	}
	for _, host := range s.MediaHosts {
		if len(host) > 253 || !publicHostname(host) || strings.ContainsAny(host, "/:@*?#") {
			return fmt.Errorf("mediaHosts must contain public hostnames without wildcards")
		}
	}
	for _, credential := range []string{s.APIKey, s.Login, s.UserID} {
		if len(credential) > 4096 || strings.ContainsAny(credential, "\r\n\x00") {
			return fmt.Errorf("credentials must be at most 4096 bytes without control characters")
		}
	}
	if s.Cookies != "" {
		if !CookiesSupported(s.Engine) {
			return fmt.Errorf("this engine does not use site cookies")
		}
		if err := validateCookies(s.Cookies); err != nil {
			return err
		}
	}
	if (s.Engine == "gelbooru" && s.Login != "") || (s.Engine != "gelbooru" && s.UserID != "") || (s.Engine == "philomena" && s.Login != "") {
		return fmt.Errorf("credentials do not match the selected engine")
	}
	if slices.Contains([]string{"shimmie", "kemono", "nitter"}, s.Engine) && (s.APIKey != "" || s.Login != "" || s.UserID != "") {
		return fmt.Errorf("this engine supports anonymous API access only")
	}
	if slices.Contains([]string{"pixiv", "pawchive", "twitter", "xweb"}, s.Engine) && s.Login != "" {
		return fmt.Errorf("this engine does not use a login field")
	}
	if s.Engine == "xweb" {
		if u.Hostname() != "x.com" {
			return fmt.Errorf("the X login cookies engine uses https://x.com")
		}
		if _, _, ok := xwebCookies(s.APIKey); s.APIKey != "" && !ok {
			return fmt.Errorf("enter the auth_token and ct0 cookies as auth_token=…; ct0=…")
		}
	}
	if s.Engine == "pawchive" && s.APIKey != "" && (&http.Cookie{Name: "session", Value: s.APIKey}).Valid() != nil {
		return fmt.Errorf("enter only the session cookie value")
	}
	if s.Engine == "moebooru" && (s.Login != "" || s.APIKey != "" || s.UserID != "") {
		return fmt.Errorf("moebooru supports anonymous search only in this version")
	}
	if s.Engine == "gelbooru" && ((s.APIKey == "") != (s.UserID == "")) {
		return fmt.Errorf("DAPI credentials need both apiKey and userID")
	}
	if (s.Engine == "danbooru" || s.Engine == "e621") && ((s.APIKey == "") != (s.Login == "")) {
		return fmt.Errorf("API credentials need both apiKey and login")
	}
	return nil
}

// isRule34 matches the provider's own two public hosts, never arbitrary DAPI
// clones or similarly named third-party hosts.
func (s Source) isRule34() bool {
	if s.Engine != "gelbooru" {
		return false
	}
	u, err := url.Parse(s.URL)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "rule34.xxx", "www.rule34.xxx", "api.rule34.xxx":
		return true
	}
	return false
}

// IsRule34 identifies the official Rule34.xxx API and web host aliases.
func (s Source) IsRule34() bool { return s.isRule34() }

// isPaheal matches only the official Paheal Shimmie site. Its original
// images may live on a separate CDN even for saved source configurations
// predating the updated default MediaHosts list.
func (s Source) isPaheal() bool {
	if s.Engine != "shimmie" {
		return false
	}
	u, err := url.Parse(s.URL)
	return err == nil && strings.EqualFold(u.Hostname(), "rule34.paheal.net") && strings.TrimRight(u.Path, "/") == ""
}

// rule34APIBase routes API requests to the documented API host without
// changing the site's configured URL (or the instance identity and post links).
func (s Source) rule34APIBase() string {
	if !s.isRule34() {
		return strings.TrimRight(s.URL, "/")
	}
	u, _ := url.Parse(s.URL)
	u.Host = "api.rule34.xxx"
	return strings.TrimRight(u.String(), "/")
}

func (s Source) Public() PublicSource {
	help := "Space-separated tags; underscores inside names. Native provider syntax and account search limits apply."
	auth := "Optional login and API key, configured in Source settings."
	switch s.Engine {
	case "pixiv":
		help = "Pixiv tag/title search; user:123 for an artist, id:123 for one work. Account restrictions apply."
		auth = "Pixiv OAuth access token required in API key. Expired tokens must be replaced; this browser does not perform account login."
	case "twitter":
		help = "@handle or user:123 for an account's posts with images or videos, id:123 or a pasted post link for one post, or words for a recent search (X only searches the last 7 days). Retweets and replies are left out."
		auth = "Single posts (id:123 or a pasted link) work without a token. Accounts and searches need your own X API bearer token in API key; X charges for those reads with credits. This browser does not sign in to X."
	case "nitter":
		help = "Experimental. @handle for an account's posts with images or videos, id:123 or a pasted post link for one post, or words to search. Reads the RSS feeds of the Nitter server in Site URL; videos load with id:123."
		auth = "No key. Uses the Nitter server in Site URL, which needs its own X accounts; public Nitter servers shut down in 2026. Single posts come from X's public embed data or FxTwitter."
	case "xweb":
		help = "Experimental. @handle for an account's media, id:123 or a pasted post link for one post, or words for a Latest search. Uses X's own web app requests with your login cookies."
		auth = "Untested against real X so far. Your X auth_token and ct0 cookies in API key (auth_token=…; ct0=…), copied from a browser signed in to X. Unofficial: X may lock or suspend the account, so use a spare one. It breaks whenever X changes its web app. Cookies go only to x.com."
	case "pawchive":
		help = "Search Pawchive posts with at least three characters using native q= search, or * for recent posts; Find an artist browses a creator. Append keywords after creator:service:id to search that creator's posts only. Pawchive may rate limit API access and some deployments may ignore q filters. StashBooru caches repeated global searches briefly and links to the site when an API request fails."
		auth = "Public API; site access restrictions apply. Optional file-host session cookie value in API key."
	case "kemono":
		help = "Find an artist by name in the sidebar. Append keywords after creator:service:id to search within their posts, or use * for recent posts. Keyword searches need at least three characters. Page size counts posts; inspection exposes every supported attachment."
		auth = "Public API; site access restrictions apply."
	case "shimmie":
		auth = "Anonymous Shimmie/Danbooru XML API; category information may be unavailable."
	case "gelbooru":
		auth = "API key and user ID may be required; configure them in Source settings."
		if s.isRule34() {
			auth = "Rule34.xxx requires an account API key and user ID for searches. Generate them on your Rule34 account Options page, then save both in Source settings. API requests use api.rule34.xxx."
		}
	case "moebooru":
		auth = "Anonymous search; legacy password login is not supported."
	case "philomena":
		help = "Native Philomena syntax: tags may contain spaces; combine tags with commas or AND."
		auth = "Optional API key in Source settings; provider content filters still apply."
	}
	return PublicSource{Instance: s.Instance(), ID: s.ID, Name: s.Name, Engine: s.Engine, URL: s.URL, QueryHelp: help,
		AccountFavorites: s.AccountFavoritesAvailable(), CredentialsConfigured: s.APIKey != "", Authentication: auth, CategorizedTags: s.Engine == "danbooru" || s.Engine == "e621" || s.isRule34()}
}

func publicHostname(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || !strings.Contains(host, ".") {
		return false
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return publicAddress(addr)
	}
	return !strings.ContainsAny(host, " \\%\t\r\n")
}

var reservedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("2002::/16"),
}

func publicAddress(addr netip.Addr) bool {
	addr = addr.Unmap()
	return addr.IsGlobalUnicast() && !addr.IsPrivate() && !addr.IsLoopback() && !addr.IsLinkLocalUnicast() &&
		!slices.ContainsFunc(reservedNetworks, func(prefix netip.Prefix) bool { return prefix.Contains(addr) })
}

// ApprovedMediaURL revalidates a provider-advertised URL against the current
// source configuration, including snapshots restored after CDN settings change.
func (s Source) ApprovedMediaURL(raw string) string { return s.postMediaURL(raw) }

func (s Source) mediaURL(raw string) string {
	if raw == "" || len(raw) > 8192 {
		return ""
	}
	base, _ := url.Parse(strings.TrimRight(s.URL, "/") + "/")
	u, err := base.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || !publicHostname(u.Hostname()) || (u.Port() != "" && u.Port() != "443") {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	hosts := append([]string{base.Hostname()}, s.MediaHosts...)
	if s.Engine == "nitter" || s.Engine == "xweb" {
		// Nitter pictures are rewritten to their twimg.com originals.
		hosts = append(hosts, "twimg.com")
	}
	// The official Paheal CDN is a single hostname, not an allowed
	// domain suffix. This check precedes the general MediaHosts rules
	// even if an older saved configuration explicitly includes the CDN.
	isPahealCDN := s.isPaheal() && (host == "r34i.paheal-cdn.net" ||
		strings.HasSuffix(host, ".r34i.paheal-cdn.net"))
	if isPahealCDN {
		if host != "r34i.paheal-cdn.net" {
			return ""
		}
	} else if !slices.ContainsFunc(hosts, func(allowed string) bool {
		return host == strings.ToLower(allowed) || strings.HasSuffix(host, "."+strings.ToLower(allowed))
	}) {
		return ""
	}
	for _, key := range []string{"api_key", "key", "token", "password", "password_hash", "login", "user_id"} {
		if u.Query().Has(key) {
			return ""
		}
	}
	u.Fragment = ""
	return u.String()
}

// Instance excludes credentials and display IDs. Changing the API engine or URL
// isolates review history; aliases of the same normalized instance share it.
func (s Source) Instance() string {
	u, err := url.Parse(s.URL)
	if err != nil {
		return ""
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if u.Port() != "" && u.Port() != "443" {
		host += ":" + u.Port()
	}
	sum := sha256.Sum256([]byte(s.Engine + "\nhttps://" + host + strings.TrimRight(u.EscapedPath(), "/")))
	return hex.EncodeToString(sum[:])
}
