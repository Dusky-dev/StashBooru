package booru

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// maxCookieBytes keeps the saved cookies within the request header size that
// common web servers accept.
const maxCookieBytes = 8192

// CookiesSupported reports whether the engine's requests go to the website a
// browser session belongs to. Pixiv and the X API take tokens on a separate
// API host, and the X login cookies engine keeps its cookies in the API key.
func CookiesSupported(engine string) bool {
	return !slices.Contains([]string{"pixiv", "twitter", "xweb"}, engine)
}

// SameCredentials reports whether both definitions sign in the same way.
func (s Source) SameCredentials(other Source) bool {
	return s.APIKey == other.APIKey && s.Login == other.Login && s.UserID == other.UserID && s.Cookies == other.Cookies
}

// NormalizeCookies turns pasted cookies into a "name=value; name=value"
// header. It accepts a copied Cookie header, one name=value per line, or a
// cookies.txt export, from which only current cookies that a browser would
// send to the source's own site are kept. Errors never repeat the input.
func (s Source) NormalizeCookies(raw string, now time.Time) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if strings.HasPrefix(raw, "[") || strings.HasPrefix(raw, "{") {
		return "", fmt.Errorf("JSON cookie exports are not supported; paste the Cookie header or a cookies.txt export")
	}
	if strings.Contains(raw, "\t") {
		var err error
		if raw, err = s.cookiesFromFile(raw, now); err != nil {
			return "", err
		}
	} else {
		if len(raw) >= 7 && strings.EqualFold(raw[:7], "cookie:") {
			raw = raw[7:]
		}
		raw = strings.NewReplacer("\r\n", ";", "\n", ";", "\r", ";").Replace(raw)
	}
	pairs := []string{}
	for _, pair := range strings.Split(raw, ";") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		name, value, found := strings.Cut(pair, "=")
		if !found {
			return "", errCookieFormat
		}
		pairs = append(pairs, strings.TrimSpace(name)+"="+strings.TrimSpace(value))
	}
	header := strings.Join(pairs, "; ")
	if err := validateCookies(header); err != nil {
		return "", err
	}
	return header, nil
}

var errCookieFormat = fmt.Errorf("enter cookies as name=value; name=value, or paste a cookies.txt export")

func validateCookies(header string) error {
	if len(header) > maxCookieBytes {
		return fmt.Errorf("cookies are limited to %d bytes; keep only this site's cookies", maxCookieBytes)
	}
	for i := range len(header) {
		if header[i] < 0x20 || header[i] > 0x7e {
			return errCookieFormat
		}
	}
	for _, pair := range strings.Split(header, ";") {
		name, _, found := strings.Cut(strings.TrimSpace(pair), "=")
		if !found || name == "" || strings.ContainsAny(name, " ,\"") {
			return errCookieFormat
		}
	}
	return nil
}

// cookiesFromFile reads the Netscape cookies.txt format: domain, subdomain
// flag, path, secure, expiry, name and value, separated by tabs.
func (s Source) cookiesFromFile(raw string, now time.Time) (string, error) {
	host := s.cookieHost()
	base := "/"
	if u, err := url.Parse(s.URL); err == nil {
		base = strings.TrimRight(u.Path, "/") + "/"
	}
	// One header serves every request, so for a repeated name keep the cookie
	// that covers the whole site over one for a section such as /forum, then
	// the one for the most specific host.
	type entry struct {
		siteWide bool
		domain   string
		value    string
	}
	values := map[string]entry{}
	names := []string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimPrefix(strings.TrimRight(line, "\r"), "#HttpOnly_")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 7 {
			return "", errCookieFormat
		}
		domain := strings.ToLower(strings.TrimPrefix(fields[0], "."))
		subdomains := strings.EqualFold(fields[1], "TRUE") || strings.HasPrefix(fields[0], ".")
		if domain == "" || (host != domain && (!subdomains || !strings.HasSuffix(host, "."+domain))) {
			continue
		}
		// Zero marks a session cookie. Some exports write fractions.
		if expiry, err := strconv.ParseFloat(fields[4], 64); err == nil && expiry > 0 && expiry < float64(now.Unix()) {
			continue
		}
		name, value := fields[5], fields[6]
		if strings.Contains(name, "=") || strings.ContainsAny(name+value, ";") {
			return "", errCookieFormat
		}
		old, exists := values[name]
		if !exists {
			names = append(names, name)
		}
		siteWide := strings.HasPrefix(base, strings.TrimRight(fields[2], "/")+"/")
		if !exists || (siteWide && !old.siteWide) || (siteWide == old.siteWide && len(domain) >= len(old.domain)) {
			values[name] = entry{siteWide, domain, value}
		}
	}
	if len(names) == 0 {
		return "", fmt.Errorf("this cookies.txt has no current cookies for %s", host)
	}
	pairs := make([]string, len(names))
	for i, name := range names {
		pairs[i] = name + "=" + values[name].value
	}
	return strings.Join(pairs, "; "), nil
}

// cookieHost is the site the saved cookies belong to. Rule34's www and API
// addresses share the website's session.
func (s Source) cookieHost() string {
	if s.isRule34() {
		return "rule34.xxx"
	}
	u, err := url.Parse(s.URL)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
}

// addCookies attaches the saved cookies to a request for the source's own
// host or its subdomains, never to a CDN or service on another domain. It
// reports whether any were added.
func (s Source) addCookies(req *http.Request) bool {
	if s.Cookies == "" || !CookiesSupported(s.Engine) || req.URL.Scheme != "https" {
		return false
	}
	site := s.cookieHost()
	host := strings.ToLower(strings.TrimSuffix(req.URL.Hostname(), "."))
	if site == "" || (host != site && !strings.HasSuffix(host, "."+site)) {
		return false
	}
	cookies := s.Cookies
	if existing := req.Header.Get("Cookie"); existing != "" {
		// Pawchive's file-host session, saved as its API key, wins over a
		// session cookie for the main site.
		kept := []string{existing}
		for _, pair := range strings.Split(cookies, ";") {
			pair = strings.TrimSpace(pair)
			if name, _, _ := strings.Cut(pair, "="); name != "session" {
				kept = append(kept, pair)
			}
		}
		cookies = strings.Join(kept, "; ")
	}
	req.Header.Set("Cookie", cookies)
	return true
}
