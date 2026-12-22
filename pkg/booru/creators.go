package booru

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Creator struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Service    string `json:"service"`
	searchName string
}
type CreatorResult struct {
	Creators []Creator `json:"creators"`
	Page     int       `json:"page"`
	HasMore  bool      `json:"hasMore"`
}
type creatorEntry struct {
	items   []Creator
	byKey   map[string]string // "service:id" → display name
	expires time.Time
}

func ValidateCreatorQuery(query string, page int) bool {
	return len(strings.TrimSpace(query)) >= 2 && len(query) <= 128 && validTagText(query) && page >= 1 && page <= 1000
}

// Creator directories are public API indexes, not post-query autocomplete.
// Two bounded indexes are retained for ten minutes; identical concurrent loads
// share one request. The normal DNS, redirect and host-rate limits still apply.
func (c *Client) SearchCreators(ctx context.Context, source Source, query string, page int) (CreatorResult, error) {
	result := CreatorResult{Creators: []Creator{}, Page: page}
	if source.Validate() != nil || !ValidateCreatorQuery(query, page) {
		return result, &Error{Code: "invalid-query", Message: "Enter an artist name of 2–128 bytes and a page from 1–1000."}
	}
	if source.Engine != "pawchive" && source.Engine != "kemono" {
		return result, &Error{Code: "unsupported-query", Message: "Artist directory search is available for Pawchive and Kemono."}
	}
	if service, id, ok := ParseCreatorReference(query); ok {
		// A creator tag or profile link names one account exactly: look it
		// up by key instead of matching display names.
		if page > 1 {
			return result, nil
		}
		creator, found, err := c.exactCreator(ctx, source, service, id)
		if err != nil {
			return result, err
		}
		if found {
			result.Creators = append(result.Creators, creator)
		}
		return result, nil
	}
	items, err := c.creatorIndex(ctx, source)
	if err != nil {
		return result, err
	}
	query = strings.ToLower(strings.TrimSpace(query))
	skip := (page - 1) * 50
	for _, creator := range items {
		if ctx.Err() != nil {
			return result, requestError(ctx)
		}
		if !strings.Contains(creator.searchName, query) {
			continue
		}
		if skip > 0 {
			skip--
			continue
		}
		if len(result.Creators) == 50 {
			result.HasMore = page < 1000
			break
		}
		result.Creators = append(result.Creators, creator)
	}
	return result, nil
}

// creatorProfilePath matches an archive profile link's path, such as
// /patreon/user/194961034 or /api/v1/patreon/user/194961034/profile.
var creatorProfilePath = regexp.MustCompile(`^(?:/api/v1)?/([^/]+)/user/([^/]+)(?:/profile|/post/[^/]+)?/?$`)

// archiveServices are the services a bare service:id pair may name. Other
// words before a colon are more likely part of a name, such as "Re:Zero".
var archiveServices = map[string]bool{
	"patreon": true, "fanbox": true, "fantia": true, "gumroad": true,
	"subscribestar": true, "boosty": true, "dlsite": true, "discord": true,
	"afdian": true, "onlyfans": true, "fansly": true, "candfans": true,
}

// ParseCreatorReference reads an archive creator account from a creator tag
// (creator:patreon:194961034), a bare service:id pair (patreon:194961034) or
// a profile link (https://pawchive.example/patreon/user/194961034).
func ParseCreatorReference(value string) (service, id string, ok bool) {
	value = strings.TrimSpace(value)
	if strings.Contains(value, "://") {
		u, err := url.Parse(value)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "", "", false
		}
		match := creatorProfilePath.FindStringSubmatch(u.Path)
		if match == nil {
			return "", "", false
		}
		service, id = match[1], match[2]
	} else {
		parts := strings.Split(value, ":")
		switch {
		case len(parts) == 3 && strings.EqualFold(strings.TrimSpace(parts[0]), "creator"):
			parts = parts[1:]
		case len(parts) == 2 && archiveServices[strings.ToLower(strings.TrimSpace(parts[0]))]:
		default:
			return "", "", false
		}
		service, id = parts[0], parts[1]
	}
	service = strings.ToLower(strings.TrimSpace(service))
	id = strings.TrimSpace(id)
	if !safeProviderPart(service) || !safeProviderPart(id) || !validTagText(service) || !validTagText(id) ||
		len(service) > 64 || strings.ContainsAny(service+id, ":?#") || !creatorServicePattern.MatchString(service) {
		return "", "", false
	}
	return service, id, true
}

// Archive service names are short lowercase words (patreon, fanbox,
// subscribestar, gumroad, discord, fantia, afdian, boosty, dlsite).
var creatorServicePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// exactCreator resolves one creator account by key. A known directory entry
// or cached name answers without network access; otherwise the profile
// endpoint is asked. found is false only when the archive says the creator
// does not exist. When the name cannot be loaded for another reason the
// creator is still returned, with no name, so it can be linked anyway; only
// rate limits are passed on so the caller can say when to retry.
func (c *Client) exactCreator(ctx context.Context, source Source, service, id string) (Creator, bool, error) {
	creator := Creator{ID: id, Service: service}
	name, err := c.LookupCreatorName(ctx, source, service, id)
	if err != nil {
		var failure *Error
		switch {
		case ctx.Err() != nil:
			return creator, false, requestError(ctx)
		case errors.As(err, &failure) && failure.Code == "provider-error" && strings.Contains(failure.Message, "HTTP 404"):
			return creator, false, nil
		case errors.As(err, &failure) && failure.Code == "rate-limited":
			return creator, false, err
		}
		return creator, true, nil
	}
	if name == "" && c.knownMiss(source, service, id) {
		return creator, false, nil
	}
	creator.Name = name
	creator.searchName = strings.ToLower(name)
	return creator, true, nil
}

func (c *Client) creatorIndex(ctx context.Context, source Source) ([]Creator, error) {
	key := source.Instance()
	for {
		if ctx.Err() != nil {
			return nil, requestError(ctx)
		}
		c.creatorMu.Lock()
		if entry, ok := c.creatorCache[key]; ok && time.Now().Before(entry.expires) {
			c.creatorMu.Unlock()
			return entry.items, nil
		}
		if pending := c.creatorPending[key]; pending != nil {
			c.creatorMu.Unlock()
			select {
			case <-pending:
				continue
			case <-ctx.Done():
				return nil, requestError(ctx)
			}
		}
		if c.creatorPending == nil {
			c.creatorPending = map[string]chan struct{}{}
		}
		pending := make(chan struct{})
		c.creatorPending[key] = pending
		c.creatorMu.Unlock()

		items, err := c.fetchCreators(ctx, source)
		c.creatorMu.Lock()
		if err == nil {
			if c.creatorCache == nil {
				c.creatorCache = map[string]creatorEntry{}
			}
			if len(c.creatorCache) >= 2 {
				oldestKey := ""
				var oldest time.Time
				for id, entry := range c.creatorCache {
					if oldestKey == "" || entry.expires.Before(oldest) {
						oldestKey, oldest = id, entry.expires
					}
				}
				delete(c.creatorCache, oldestKey)
			}
			byKey := make(map[string]string, len(items))
			for _, creator := range items {
				byKey[creator.Service+":"+creator.ID] = creator.Name
			}
			c.creatorCache[key] = creatorEntry{items: items, byKey: byKey, expires: time.Now().Add(10 * time.Minute)}
		}
		delete(c.creatorPending, key)
		close(pending)
		c.creatorMu.Unlock()
		return items, err
	}
}

func (c *Client) fetchCreators(ctx context.Context, source Source) ([]Creator, error) {
	endpoint := "/api/v1/creators"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(source.URL, "/")+endpoint, nil)
	if err != nil {
		return nil, extendedParseError()
	}
	req.Header.Set("Accept", "application/json")
	if source.Engine == "kemono" {
		req.Header.Set("Accept", "text/css")
	}
	req.Header.Set("User-Agent", "StashBooru/1.0 (https://github.com/Dusky-dev/StashBooru)")
	data, err := c.fetchJSON(ctx, source, req, 64<<20)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	opening, err := decoder.Token()
	if err != nil || opening != json.Delim('[') {
		return nil, extendedParseError()
	}
	items := []Creator{}
	seen := map[string]bool{}
	for count := 0; decoder.More(); count++ {
		if ctx.Err() != nil {
			return nil, requestError(ctx)
		}
		if count >= 500000 {
			return nil, extendedParseError()
		}
		var row struct {
			ID      json.RawMessage `json:"id"`
			Name    string          `json:"name"`
			Service string          `json:"service"`
		}
		if decoder.Decode(&row) != nil {
			return nil, extendedParseError()
		}
		id := text(row.ID)
		if !safeProviderPart(id) || !safeProviderPart(row.Service) || !validTagText(id) || !validTagText(row.Service) || strings.Contains(id+row.Service, ":") || len(row.Service) > 64 || !validTagText(row.Name) || len(row.Name) > 200 {
			continue
		}
		key := row.Service + ":" + id
		if seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, Creator{ID: id, Name: row.Name, Service: row.Service, searchName: strings.ToLower(row.Name)})
	}
	if _, err = decoder.Token(); err != nil {
		return nil, extendedParseError()
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		return nil, extendedParseError()
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].searchName != items[j].searchName {
			return items[i].searchName < items[j].searchName
		}
		if items[i].Service != items[j].Service {
			return items[i].Service < items[j].Service
		}
		return items[i].ID < items[j].ID
	})
	return items, nil
}
