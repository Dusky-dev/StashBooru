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
	ID      string `json:"id"`
	Name    string `json:"name"`
	Service string `json:"service"`
	// Favorited is how many archive users favorited the creator. It is the
	// only popularity signal the Pawchive/Kemono directory exposes.
	Favorited int `json:"favorited"`
	// Updated and Indexed are Unix seconds (0 when the archive omits them).
	Updated    int64 `json:"updated,omitempty"`
	Indexed    int64 `json:"indexed,omitempty"`
	searchName string
}
type CreatorResult struct {
	Creators []Creator `json:"creators"`
	// Services lists every service in the directory, for a filter menu.
	Services []string `json:"services,omitempty"`
	Page     int      `json:"page"`
	HasMore  bool     `json:"hasMore"`
}
type creatorEntry struct {
	items       []Creator         // sorted by name
	byFavorites []int             // indexes into items, most favorited first
	byUpdated   []int             // indexes into items, most recently updated first
	byKey       map[string]string // "service:id" → display name
	favorites   map[string]int    // "service:id" → favorited count
	services    []string
	expires     time.Time
}

// CreatorListOptions selects a page of an archive's artist directory. An
// empty Query lists every artist; Service narrows to one service.
type CreatorListOptions struct {
	Query   string
	Service string
	// Sort is "favorites", "updated", "name" or "relevance" (the default
	// with a query: exact name, then prefix, then substring; ties by
	// favorites). Without a query the default is "favorites".
	Sort string
	Page int
}

// CreatorDirectoryTTL is how long a loaded directory is reused. The archive
// list is about 16 MB and favorite counts change slowly.
const CreatorDirectoryTTL = time.Hour

// CreatorBrowseMaxPage bounds directory paging (50 per page). It covers
// 250,000 artists; Pawchive lists about 101,000. Name searches keep the
// older 1,000-page bound.
const CreatorBrowseMaxPage = 5000

func ValidCreatorSort(sort string) bool {
	return sort == "" || sort == "favorites" || sort == "updated" || sort == "name" || sort == "relevance"
}

// ValidateCreatorList accepts an empty query (browse every artist) or a
// 2–128 byte name search.
func ValidateCreatorList(options CreatorListOptions) bool {
	query := strings.TrimSpace(options.Query)
	if query != "" && !ValidateCreatorQuery(options.Query, min(options.Page, 1000)) {
		return false
	}
	return len(options.Service) <= 64 && (options.Service == "" || safeProviderPart(options.Service)) &&
		ValidCreatorSort(options.Sort) && options.Page >= 1 && options.Page <= CreatorBrowseMaxPage
}

func ValidateCreatorQuery(query string, page int) bool {
	return len(strings.TrimSpace(query)) >= 2 && len(query) <= 128 && validTagText(query) && page >= 1 && page <= 1000
}

// Creator directories are public API indexes, not post-query autocomplete.
// Two bounded indexes are retained for an hour; identical concurrent loads
// share one request. The normal DNS, redirect and host-rate limits still apply.
func (c *Client) SearchCreators(ctx context.Context, source Source, query string, page int) (CreatorResult, error) {
	if !ValidateCreatorQuery(query, page) {
		return CreatorResult{Creators: []Creator{}, Page: page}, &Error{Code: "invalid-query", Message: "Enter an artist name of 2–128 bytes and a page from 1–1000."}
	}
	return c.ListCreators(ctx, source, CreatorListOptions{Query: query, Sort: "name", Page: page})
}

// ListCreators pages through an archive's artist directory, optionally
// filtered by name and service and sorted by favorites, update time or name.
func (c *Client) ListCreators(ctx context.Context, source Source, options CreatorListOptions) (CreatorResult, error) {
	page := options.Page
	result := CreatorResult{Creators: []Creator{}, Page: page}
	if source.Validate() != nil || !ValidateCreatorList(options) {
		return result, &Error{Code: "invalid-query", Message: "Enter an artist name of 2–128 bytes (or none), a known sort and a page from 1–5000."}
	}
	if !ArchiveCreatorEngine(source.Engine) {
		return result, &Error{Code: "unsupported-query", Message: "Artist directory search is available for Pawchive and Kemono."}
	}
	if service, id, ok := ParseCreatorReference(options.Query); ok {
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
	entry, err := c.creatorDirectory(ctx, source)
	if err != nil {
		return result, err
	}
	result.Services = entry.services
	query := strings.ToLower(strings.TrimSpace(options.Query))
	sortBy := options.Sort
	if sortBy == "" {
		sortBy = "favorites"
		if query != "" {
			sortBy = "relevance"
		}
	}
	if sortBy == "relevance" && query == "" {
		sortBy = "favorites"
	}
	matches := func(creator *Creator) bool {
		return (options.Service == "" || creator.Service == options.Service) &&
			(query == "" || strings.Contains(creator.searchName, query))
	}
	maxPage := CreatorBrowseMaxPage
	if query != "" {
		maxPage = 1000
	}
	skip := (page - 1) * 50
	take := func(creator Creator) bool {
		if skip > 0 {
			skip--
			return true
		}
		if len(result.Creators) == 50 {
			result.HasMore = page < maxPage
			return false
		}
		result.Creators = append(result.Creators, creator)
		return true
	}
	if sortBy == "relevance" {
		// Rank the (usually small) match set: exact, prefix, then substring.
		ranked := []int{}
		for i := range entry.items {
			if i%4096 == 0 && ctx.Err() != nil {
				return result, requestError(ctx)
			}
			if matches(&entry.items[i]) {
				ranked = append(ranked, i)
			}
		}
		rank := func(name string) int {
			switch {
			case name == query:
				return 0
			case strings.HasPrefix(name, query):
				return 1
			}
			return 2
		}
		sort.SliceStable(ranked, func(a, b int) bool {
			x, y := &entry.items[ranked[a]], &entry.items[ranked[b]]
			if rx, ry := rank(x.searchName), rank(y.searchName); rx != ry {
				return rx < ry
			}
			return x.Favorited > y.Favorited
		})
		for _, i := range ranked {
			if !take(entry.items[i]) {
				break
			}
		}
		return result, nil
	}
	var order []int
	switch sortBy {
	case "favorites":
		order = entry.byFavorites
	case "updated":
		order = entry.byUpdated
	}
	for n := range entry.items {
		if n%4096 == 0 && ctx.Err() != nil {
			return result, requestError(ctx)
		}
		i := n
		if order != nil {
			i = order[n]
		}
		if !matches(&entry.items[i]) {
			continue
		}
		if !take(entry.items[i]) {
			break
		}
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

// CachedCreatorFavorites returns a creator's favorite count from an already
// loaded directory, without network access.
func (c *Client) CachedCreatorFavorites(source Source, service, id string) (int, bool) {
	c.creatorMu.Lock()
	defer c.creatorMu.Unlock()
	entry, ok := c.creatorCache[source.Instance()]
	if !ok || !time.Now().Before(entry.expires) {
		return 0, false
	}
	favorites, ok := entry.favorites[service+":"+id]
	return favorites, ok
}

// LoadCreatorDirectory makes sure the archive's artist directory is cached,
// so CachedCreatorFavorites can answer. It shares any load in progress.
func (c *Client) LoadCreatorDirectory(ctx context.Context, source Source) error {
	if !ArchiveCreatorEngine(source.Engine) || source.Validate() != nil {
		return &Error{Code: "unsupported-query", Message: "Artist favorites are available for Pawchive and Kemono."}
	}
	_, err := c.creatorDirectory(ctx, source)
	return err
}

func (c *Client) creatorDirectory(ctx context.Context, source Source) (creatorEntry, error) {
	key := source.Instance()
	for {
		if ctx.Err() != nil {
			return creatorEntry{}, requestError(ctx)
		}
		c.creatorMu.Lock()
		if entry, ok := c.creatorCache[key]; ok && time.Now().Before(entry.expires) {
			c.creatorMu.Unlock()
			return entry, nil
		}
		if pending := c.creatorPending[key]; pending != nil {
			c.creatorMu.Unlock()
			select {
			case <-pending:
				continue
			case <-ctx.Done():
				return creatorEntry{}, requestError(ctx)
			}
		}
		if c.creatorPending == nil {
			c.creatorPending = map[string]chan struct{}{}
		}
		pending := make(chan struct{})
		c.creatorPending[key] = pending
		c.creatorMu.Unlock()

		items, err := c.fetchCreators(ctx, source)
		var loaded creatorEntry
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
			loaded = newCreatorEntry(items)
			c.creatorCache[key] = loaded
		}
		delete(c.creatorPending, key)
		close(pending)
		c.creatorMu.Unlock()
		return loaded, err
	}
}

func newCreatorEntry(items []Creator) creatorEntry {
	entry := creatorEntry{
		items:       items,
		byFavorites: make([]int, len(items)),
		byUpdated:   make([]int, len(items)),
		byKey:       make(map[string]string, len(items)),
		favorites:   make(map[string]int, len(items)),
		expires:     time.Now().Add(CreatorDirectoryTTL),
	}
	services := map[string]bool{}
	for i, creator := range items {
		entry.byFavorites[i], entry.byUpdated[i] = i, i
		key := creator.Service + ":" + creator.ID
		entry.byKey[key] = creator.Name
		entry.favorites[key] = creator.Favorited
		services[creator.Service] = true
	}
	for service := range services {
		entry.services = append(entry.services, service)
	}
	sort.Strings(entry.services)
	// items are name-sorted, so stable sorts keep name order for ties.
	sort.SliceStable(entry.byFavorites, func(a, b int) bool {
		return items[entry.byFavorites[a]].Favorited > items[entry.byFavorites[b]].Favorited
	})
	sort.SliceStable(entry.byUpdated, func(a, b int) bool {
		return items[entry.byUpdated[a]].Updated > items[entry.byUpdated[b]].Updated
	})
	return entry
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
			ID        json.RawMessage `json:"id"`
			Name      string          `json:"name"`
			Service   string          `json:"service"`
			Favorited json.RawMessage `json:"favorited"`
			Updated   json.RawMessage `json:"updated"`
			Indexed   json.RawMessage `json:"indexed"`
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
		favorited := number(row.Favorited)
		if favorited < 0 || favorited > 1<<30 {
			favorited = 0
		}
		items = append(items, Creator{ID: id, Name: row.Name, Service: row.Service, Favorited: int(favorited), Updated: creatorTime(row.Updated), Indexed: creatorTime(row.Indexed), searchName: strings.ToLower(row.Name)})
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

// creatorTime reads a directory timestamp: Unix seconds (Pawchive, Kemono's
// list) or an ISO time (Kemono profiles). Anything else is 0.
func creatorTime(raw json.RawMessage) int64 {
	if len(raw) == 0 || string(raw) == "null" {
		return 0
	}
	if seconds := number(raw); seconds > 0 && seconds < 1<<40 {
		return seconds
	}
	var value string
	if json.Unmarshal(raw, &value) == nil {
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "Mon, 02 Jan 2006 15:04:05 GMT"} {
			if t, err := time.Parse(layout, value); err == nil {
				return t.Unix()
			}
		}
	}
	return 0
}
