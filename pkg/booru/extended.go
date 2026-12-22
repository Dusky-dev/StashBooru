package booru

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var assetID = regexp.MustCompile(`^(?:[1-9][0-9]{0,19}|[ap][a-f0-9]{32})$`)

// Asset IDs retain existing numeric identities and give archive/gallery files a
// bounded filesystem-safe identity independent of display names and pagination.
func ValidPostID(id string) bool {
	if !assetID.MatchString(id) {
		return false
	}
	if id[0] == 'a' || id[0] == 'p' {
		return true
	}
	_, err := strconv.ParseUint(id, 10, 64)
	return err == nil
}
func stableAssetID(prefix, identity string) string {
	sum := sha256.Sum256([]byte(identity))
	return prefix + hex.EncodeToString(sum[:16])
}

func (c *Client) extendedRequest(ctx context.Context, source Source, endpoint string, params url.Values) ([]byte, error) {
	if source.Engine == "pawchive" && endpoint == "/api/v1/posts" && params.Has("q") {
		return c.pawchiveCachedSearch(ctx, source, params)
	}
	return c.extendedRequestUncached(ctx, source, endpoint, params)
}

func (c *Client) extendedRequestUncached(ctx context.Context, source Source, endpoint string, params url.Values) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(source.URL, "/")+endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("invalid provider request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "StashBooru/1.0 (https://github.com/Dusky-dev/StashBooru)")
	if source.Engine == "pixiv" {
		req.Header.Set("Authorization", "Bearer "+source.APIKey)
	}
	if source.Engine == "kemono" {
		req.Header.Set("Accept", "text/css")
	}
	if source.Engine == "shimmie" {
		req.Header.Set("Accept", "application/xml")
	}
	return c.fetchJSON(ctx, source, req, responseLimit)
}
func (c *Client) searchExtended(ctx context.Context, s Source, query string, page, limit int, options SearchOptions) (Result, error) {
	result := Result{SourceID: s.ID, Page: page, Limit: limit, Posts: []Post{}, FetchedAt: time.Now().UTC()}
	if !options.Validate() || options.Rating != "" || (options.Sort != "" && options.Sort != "newest") {
		return result, &Error{Code: "unsupported-filter", Message: "This engine supports provider ordering without a rating filter. Clear sort/rating controls."}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if s.Engine == "shimmie" {
		return c.searchShimmie(ctx, s, query, page, limit)
	}
	if s.Engine == "pixiv" && strings.TrimSpace(query) == "" && options.Sort != "" {
		return result, &Error{Code: "unsupported-filter", Message: "Blank Pixiv browsing uses daily rankings. Choose provider default ordering."}
	}
	if s.Engine == "pixiv" && s.APIKey == "" {
		return result, &Error{Code: "authentication", Message: "Pixiv requires an OAuth access token. Add it in this source's API key setting."}
	}
	block := 50
	endpoint := "/api/v1/posts"
	params := url.Values{}
	if s.Engine == "pixiv" {
		block = 30
		endpoint = "/v1/search/illust"
		params = url.Values{"word": {query}, "search_target": {"partial_match_for_tags"}, "sort": {"date_desc"}, "filter": {"for_android"}}
		if strings.TrimSpace(query) == "" {
			endpoint = "/v1/illust/ranking"
			params = url.Values{"mode": {"day"}, "filter": {"for_android"}}
		}
		if strings.HasPrefix(query, "user:") {
			id := strings.TrimPrefix(query, "user:")
			if !postID.MatchString(id) {
				return result, &Error{Code: "invalid-query", Message: "Use user:123 alone to browse a Pixiv artist."}
			}
			endpoint = "/v1/user/illusts"
			params = url.Values{"user_id": {id}, "filter": {"for_android"}}
		}
		if strings.HasPrefix(query, "id:") {
			id := strings.TrimPrefix(query, "id:")
			if !postID.MatchString(id) {
				return result, &Error{Code: "invalid-query", Message: "Use id:123 alone for a Pixiv work."}
			}
			if page > 1 {
				return result, nil
			}
			data, err := c.extendedRequest(ctx, s, "/v1/illust/detail", url.Values{"illust_id": {id}})
			if err != nil {
				return result, err
			}
			var envelope struct {
				Illust object `json:"illust"`
			}
			if json.Unmarshal(data, &envelope) != nil || envelope.Illust == nil {
				return result, extendedParseError()
			}
			post, err := parsePixivPost(s, envelope.Illust)
			if err != nil {
				return result, extendedParseError()
			}
			result.Posts = append(result.Posts, post)
			return result, nil
		}
	} else {
		if strings.HasPrefix(query, "creator:") {
			// The first token identifies the creator; remaining words are a
			// provider-side keyword search scoped to that creator's posts.
			fields := strings.Fields(query)
			parts := strings.Split(fields[0], ":")
			if len(parts) != 3 || !safeProviderPart(parts[1]) || !safeProviderPart(parts[2]) {
				return result, &Error{Code: "invalid-query", Message: "Use creator:service:id followed by optional search keywords."}
			}
			endpoint = "/api/v1/" + url.PathEscape(parts[1]) + "/user/" + url.PathEscape(parts[2])
			if s.Engine == "kemono" {
				endpoint += "/posts"
			}
			if len(fields) > 1 {
				keywords := strings.TrimSpace(strings.TrimPrefix(query, fields[0]))
				if len([]rune(keywords)) < 3 {
					return result, &Error{Code: "invalid-query", Message: "Creator post searches need at least three characters after creator:service:id."}
				}
				params.Set("q", keywords)
			}
		} else if query != "*" && strings.TrimSpace(query) != "" {
			if len([]rune(strings.TrimSpace(query))) < 3 {
				return result, &Error{Code: "invalid-query", Message: "Archive text searches need at least three characters; use * for recent posts."}
			}
			// Pawchive's own /posts?q= search spans the provider archive.
			// Fetch the matching API page directly instead of scanning the
			// last 250 unfiltered posts (which excluded older matches).
			params.Set("q", query)
		}
	}
	// Both API families have fixed upstream page sizes. Slice offset-aligned
	// blocks, rather than dropping records or pretending the API honors limit.
	start := (page - 1) * limit
	end := start + limit
	skipped := 0
	for offset := (start / block) * block; offset < end; offset += block {
		key := "o"
		if s.Engine == "pixiv" {
			key = "offset"
		}
		params.Set(key, strconv.Itoa(offset))
		data, err := c.extendedRequest(ctx, s, endpoint, params)
		if err != nil {
			return result, err
		}
		rows, err := extendedRows(s.Engine, data)
		if err != nil {
			if s.Engine == "pawchive" && pawchiveProviderError(data) {
				return result, &Error{Code: "provider-error", Message: "Pawchive rejected the search. Try a different keyword or browse recent posts."}
			}
			return result, extendedParseError()
		}
		if len(rows) > block {
			return result, extendedParseError()
		}
		// Avoid another provider request to compare every q result with an
		// unfiltered page. Pawchive can rate limit those extra reads.
		// Some deployments may ignore q, while others index creator data
		// not visible in a post's title/body; disclose that ambiguity.
		if s.Engine == "pawchive" && params.Has("q") && len(rows) > 0 {
			allVisibleMatches := true
			needle := strings.ToLower(strings.TrimSpace(params.Get("q")))
			for _, raw := range rows {
				if !strings.Contains(strings.ToLower(text(raw["title"])+" "+text(raw["content"])), needle) {
					allVisibleMatches = false
					break
				}
			}
			if !allVisibleMatches {
				result.SearchNotice = "Some Pawchive results lack visible title/text matches. They may match creator metadata, or this API version may ignore search filters. Verify the results on Pawchive."
			}
		}
		for i, raw := range rows {
			at := offset + i
			if at < start || at >= end {
				continue
			}
			var post Post
			if s.Engine == "pixiv" {
				post, err = parsePixivPost(s, raw)
			} else {
				post, err = parseArchivePost(s, raw)
			}
			if err != nil {
				if s.Engine == "pawchive" {
					// An isolated corrupt upstream post must not hide every
					// other valid result. Do not shift provider offsets.
					skipped++
					continue
				}
				return result, extendedParseError()
			}
			if s.Engine != "pixiv" {
				c.withCreatorFavorites(s, &post)
			}
			result.Posts = append(result.Posts, post)
		}
		result.HasMore = len(rows) == block || offset+len(rows) > end
		if len(rows) < block {
			break
		}
	}
	if skipped > 0 {
		if len(result.Posts) == 0 {
			return result, &Error{Code: "invalid-response", Message: "Pawchive returned only malformed posts on this page. Try a different search or open the source website."}
		}
		if result.SearchNotice != "" {
			result.SearchNotice += " "
		}
		result.SearchNotice += fmt.Sprintf("Pawchive omitted %d malformed post(s) from this page.", skipped)
	}
	result.HasMore = result.HasMore && page < MaxPage
	return result, nil
}

func extendedParseError() error {
	return &Error{Code: "invalid-response", Message: "Provider returned unsupported data or exceeded its bounds. Check API access and source settings."}
}
func safeProviderPart(value string) bool {
	return value != "" && len(value) <= 256 && value != "." && value != ".." && !strings.ContainsAny(value, "/\\\r\n\x00 ")
}

// Some Pawchive API failures are JSON objects sent with HTTP 200. Never
// interpret these as empty searches, and do not expose arbitrary remote text.
func pawchiveProviderError(data []byte) bool {
	var envelope object
	return json.Unmarshal(data, &envelope) == nil && providerEnvelopeError(envelope)
}
func providerEnvelopeError(envelope object) bool {
	raw := envelope["error"]
	return len(raw) > 0 && string(raw) != "null" && string(raw) != "false" && string(raw) != "\"\""
}
func extendedRows(engine string, data []byte) ([]object, error) {
	var rows []object
	if json.Unmarshal(data, &rows) == nil && rows != nil {
		return rows, nil
	}
	var envelope object
	if json.Unmarshal(data, &envelope) != nil || providerEnvelopeError(envelope) {
		return nil, fmt.Errorf("invalid envelope")
	}
	key := "posts"
	if engine == "pixiv" {
		key = "illusts"
	}
	if json.Unmarshal(envelope[key], &rows) != nil || rows == nil {
		return nil, fmt.Errorf("missing records")
	}
	return rows, nil
}
func mediaExtension(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(path.Ext(u.Path), "."))
}
func supportedArchiveFile(ext string) bool {
	switch ext {
	case "jpg", "jpeg", "png", "webp", "gif", "apng", "avif", "jxl", "bmp", "tiff", "mp4", "webm", "swf", "zip", "cbz", "7z", "rar", "cbr":
		return true
	}
	return false
}
func parsePixivPost(s Source, raw object) (Post, error) {
	id := text(raw["id"])
	if !ValidPostID(id) || !postID.MatchString(id) {
		return Post{}, fmt.Errorf("invalid Pixiv ID")
	}
	user := child(raw["user"])
	uid := text(user["id"])
	p := Post{ID: id, RemoteID: id, SourceID: s.ID, PostURL: "https://www.pixiv.net/artworks/" + id, Title: text(raw["title"]), Author: text(user["name"]), AuthorID: uid, Width: number(raw["width"]), Height: number(raw["height"]), CreatedAt: text(raw["create_date"]), Score: number(raw["total_bookmarks"]), Tags: []Tag{}, Position: 1}
	p.Rating = "safe"
	if number(raw["x_restrict"]) > 0 {
		p.Rating = "explicit"
	}
	if postID.MatchString(uid) {
		p.Tags = append(p.Tags, Tag{Name: "user:" + uid, Label: p.Author, Category: "artist"})
	}
	var tags []object
	if json.Unmarshal(raw["tags"], &tags) != nil || len(tags) > 2000 {
		return p, fmt.Errorf("invalid tags")
	}
	for _, tag := range tags {
		name := text(tag["name"])
		if validTagText(name) {
			p.Tags = append(p.Tags, Tag{Name: name, Category: "unknown"})
		}
	}
	images := child(raw["image_urls"])
	original := text(child(raw["meta_single_page"])["original_image_url"])
	var pages []object
	_ = json.Unmarshal(raw["meta_pages"], &pages)
	if len(pages) > 200 {
		return p, fmt.Errorf("too many pages")
	}
	p.PreviewURL = s.postMediaURL(text(images["square_medium"]))
	if p.PreviewURL == "" {
		p.PreviewURL = s.postMediaURL(text(images["medium"]))
	}
	p.SampleURL = s.postMediaURL(text(images["large"]))
	if len(pages) > 0 {
		original = text(child(pages[0]["image_urls"])["original"])
	}
	if text(raw["type"]) == "ugoira" {
		original = ""
		p.MediaNotice = "Ugoira frame ZIPs are not supported for download. Open the remote work."
	} // Frame ZIPs require a separate conversion/import workflow.
	p.OriginalURL = s.postMediaURL(original)
	p.DownloadAvailable = p.OriginalURL != ""
	p.Format = mediaExtension(original)
	p.Filename = path.Base(original)
	for i, row := range pages {
		if i == 0 {
			continue
		}
		asset := p
		asset.Attachments = nil
		asset.Tags = nil
		asset.ID = stableAssetID("p", id+":"+strconv.Itoa(i))
		asset.Position = i + 1
		urls := child(row["image_urls"])
		asset.OriginalURL = s.postMediaURL(text(urls["original"]))
		asset.PreviewURL = s.postMediaURL(text(urls["medium"]))
		asset.SampleURL = s.postMediaURL(text(urls["large"]))
		asset.Format = mediaExtension(asset.OriginalURL)
		asset.DownloadAvailable = asset.OriginalURL != ""
		asset.Filename = path.Base(asset.OriginalURL)
		p.Attachments = append(p.Attachments, asset)
	}
	return p, nil
}
func parseArchivePost(s Source, raw object) (Post, error) {
	service, user, id := text(raw["service"]), text(raw["user"]), text(raw["id"])
	if !safeProviderPart(service) || !safeProviderPart(user) || !safeProviderPart(id) {
		return Post{}, fmt.Errorf("invalid archive identity")
	}
	identity := service + "\x00" + user + "\x00" + id
	p := Post{ID: stableAssetID("a", identity), RemoteID: id, SourceID: s.ID, PostURL: strings.TrimRight(s.URL, "/") + "/" + url.PathEscape(service) + "/user/" + url.PathEscape(user) + "/post/" + url.PathEscape(id), Title: text(raw["title"]), Author: service + "/" + user, AuthorID: user, CreatedAt: text(raw["published"]), Tags: []Tag{{Name: "creator:" + service + ":" + user, Label: service + "/" + user, Category: "artist"}}, Position: 1}
	p.AIDisclosed = ArchiveAIDisclosed(text(raw["title"]), text(raw["substring"]), text(raw["content"]), text(raw["description"]))
	files := []object{}
	if file := child(raw["file"]); text(file["path"]) != "" {
		files = append(files, file)
	}
	var attachments []object
	_ = json.Unmarshal(raw["attachments"], &attachments)
	if len(attachments) > 200 {
		return p, fmt.Errorf("too many attachments")
	}
	files = append(files, attachments...)
	seen := map[string]bool{}
	omitted := 0
	for _, file := range files {
		filePath := text(file["path"])
		// Asset identity uses the archive's legacy path layout, so a post keeps
		// the IDs (and download receipts) it had before Pawchive added its
		// storage-shard digit to file paths.
		identityPath := canonicalArchiveFilePath(filePath)
		ext := mediaExtension(filePath)
		if ext == "" {
			ext = mediaExtension(text(file["name"]))
		}
		if filePath == "" || seen[identityPath] {
			continue
		}
		if !supportedArchiveFile(ext) {
			omitted++
			continue
		}
		seen[identityPath] = true
		asset := p
		asset.Attachments = nil
		asset.Tags = nil
		if len(seen) > 1 {
			asset.ID = stableAssetID("a", identity+"\x00"+identityPath)
			if identityPath != filePath {
				// Attachments first downloaded with the sharded layout were
				// recorded under this ID.
				asset.PreviousIDs = []string{stableAssetID("a", identity+"\x00"+filePath)}
			}
		}
		base := strings.TrimRight(s.URL, "/")
		u, _ := url.Parse(base)
		if s.Engine == "pawchive" && u.Hostname() == "pawchive.pw" {
			base = "https://file.pawchive.pw"
		}
		original := filePath
		if !strings.HasPrefix(original, "https://") {
			original = base + "/data/" + strings.TrimPrefix(strings.TrimPrefix(original, "/data/"), "/")
		}
		asset.OriginalURL = s.postMediaURL(original)
		asset.DownloadAvailable = asset.OriginalURL != ""
		if string(file["preview_only"]) == "true" || string(file["deferred"]) == "true" || string(raw["has_full"]) == "false" {
			asset.OriginalURL = ""
			asset.DownloadAvailable = false
		}
		asset.Format = ext
		asset.Filename = text(file["name"])
		asset.Bytes = number(file["size"])
		asset.Position = len(seen)
		preview := strings.Replace(original, "/data/", "/thumbnail/data/", 1)
		if s.Engine == "pawchive" {
			preview = strings.Replace(preview, "https://file.pawchive.pw/", "https://img.pawchive.pw/", 1)
		}
		asset.PreviewURL = s.postMediaURL(preview)
		asset.SampleURL = asset.PreviewURL
		if ext == "zip" || ext == "cbz" || ext == "7z" || ext == "rar" || ext == "cbr" || ext == "swf" {
			// Archives use the entry inspector. Flash originals are downloads,
			// and this attachment feed does not supply a still preview for them.
			asset.PreviewURL, asset.SampleURL = "", ""
		}
		if len(seen) == 1 {
			p.OriginalURL, p.DownloadAvailable, p.Format, p.Filename, p.Bytes, p.PreviewURL, p.SampleURL = asset.OriginalURL, asset.DownloadAvailable, asset.Format, asset.Filename, asset.Bytes, asset.PreviewURL, asset.SampleURL
		} else {
			p.Attachments = append(p.Attachments, asset)
		}
	}
	if omitted > 0 {
		p.MediaNotice = fmt.Sprintf("%d unsupported attachments omitted (documents and unsupported archives).", omitted)
	}
	if s.Engine == "pawchive" {
		// The public archive API embeds external links directly in post content.
		// Discover their identities without issuing new network requests.
		links, unsupportedFolders := LinkedMediaFromPawchiveContent(
			text(raw["content"])+" "+text(raw["description"])+" "+
				text(child(raw["embed"])["url"]), p.PostURL)
		if available := 200 - len(p.Attachments); len(links) > available {
			links = links[:available]
		}
		p.Attachments = append(p.Attachments, links...)
		// MEGA folders are now visible as linked cards, not invisible counters.
		p.LinkedFolderCount = 0
		if len(links) > 0 {
			p.MediaNotice += fmt.Sprintf(" %d Dropbox/MEGA shared link(s) found in this Pawchive post.", len(links))
		}
		if unsupportedFolders > 0 {
			p.MediaNotice += " MEGA folders open in the provider's file browser for thumbnails and downloads."
		}
	}
	if !p.DownloadAvailable {
		p.MediaNotice += " Full media is unavailable; previews are not substituted for originals."
	}
	return p, nil
}

// Paheal's original CDN uses the hash-sharded path /aa/bb/<md5>
// without an extension, not the old website's /_images/<name>.<ext>.
// Only rewrite official Paheal original links when a full MD5 can be
// established from the post metadata or the legacy filename. Never
// synthesize a CDN URL from an unverified/partial filename.
func pahealOriginalMediaURL(s Source, raw, providerMD5 string) string {
	if !s.isPaheal() {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil ||
		(u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https") ||
		(u.Port() != "" && u.Port() != "80" && u.Port() != "443") ||
		!strings.HasPrefix(u.Path, "/_images/") ||
		strings.EqualFold(u.Path, "/_images/") {
		return raw
	}
	if host := u.Hostname(); host != "" && !strings.EqualFold(host, "rule34.paheal.net") {
		return raw
	}
	if u.Hostname() == "" && u.Scheme != "" {
		return raw
	}
	hash := strings.ToLower(providerMD5)
	if !md5Hash.MatchString(hash) {
		name := path.Base(u.Path)
		hash = strings.ToLower(strings.TrimSuffix(name, path.Ext(name)))
	}
	if !md5Hash.MatchString(hash) {
		return raw
	}
	u.Scheme = "https"
	u.Host = "r34i.paheal-cdn.net"
	u.Path = "/" + hash[:2] + "/" + hash[2:4] + "/" + hash
	u.RawPath = ""
	return u.String()
}

func (c *Client) searchShimmie(ctx context.Context, s Source, query string, page, limit int) (Result, error) {
	result := Result{SourceID: s.ID, Page: page, Limit: limit, Posts: []Post{}, FetchedAt: time.Now().UTC()}
	// Modern Shimmie (including Paheal) exposes this route without
	// /index.xml. The old suffix can return an HTML page with HTTP 200,
	// which the XML parser correctly rejects as an unsupported response.
	data, err := c.extendedRequest(ctx, s, "/api/danbooru/find_posts", url.Values{"tags": {query}, "page": {strconv.Itoa(page)}, "limit": {strconv.Itoa(limit)}})
	if err != nil {
		return result, err
	}
	var envelope struct {
		XMLName xml.Name `xml:"posts"`
		Count   *int64   `xml:"count,attr"`
		Posts   []struct {
			Attrs []xml.Attr `xml:",any,attr"`
		} `xml:"post"`
	}
	if xml.Unmarshal(data, &envelope) != nil || len(envelope.Posts) > limit || (envelope.Count != nil && *envelope.Count < 0) {
		return result, extendedParseError()
	}
	for _, row := range envelope.Posts {
		raw := object{}
		for _, attr := range row.Attrs {
			v, err := json.Marshal(attr.Value)
			if err != nil {
				return result, extendedParseError()
			}
			raw[attr.Name.Local] = v
		}
		original := text(raw["file_url"])
		originalFormat := mediaExtension(original)
		if rewritten := pahealOriginalMediaURL(s, original, text(raw["md5"])); rewritten != original {
			encoded, err := json.Marshal(rewritten)
			if err != nil {
				return result, extendedParseError()
			}
			raw["file_url"] = encoded
		}
		post, err := parsePost(s, raw)
		if err != nil {
			return result, extendedParseError()
		}
		post.PostURL = strings.TrimRight(s.URL, "/") + "/post/view/" + post.ID
		post.RemoteID = post.ID
		if ext := mediaExtension(post.OriginalURL); ext != "" {
			post.Format = ext
		} else if post.Format == "" {
			post.Format = originalFormat
			if post.Format == "" {
				post.Format = mediaExtension(post.Filename)
			}
		}
		// Legacy Paheal find_posts XML commonly has only preview_url and
		// file_url, not a medium-sized sample. Keep thumbnails for the grid
		// but show the original in inspection when within its proxy limit.
		if s.isPaheal() && text(raw["sample_url"]) == "" &&
			text(raw["large_file_url"]) == "" && post.OriginalURL != "" &&
			(post.Bytes == 0 || post.Bytes <= 24<<20) {
			switch post.Format {
			case "jpg", "jpeg", "png", "webp", "gif", "bmp", "avif", "jxl", "tiff":
				post.SampleURL = post.OriginalURL
			}
		}
		result.Posts = append(result.Posts, post)
	}
	result.Total = envelope.Count
	result.HasMore = page < MaxPage && len(result.Posts) == limit
	if envelope.Count != nil {
		result.HasMore = page < MaxPage && int64(page*limit) < *envelope.Count
	}
	return result, nil
}
