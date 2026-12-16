package booru

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var filenameToken = regexp.MustCompile(`%([a-z_][a-z0-9_]*)%`)
var filenameTokens = map[string]bool{"id": true, "asset_id": true, "md5": true, "ext": true, "artist": true, "copyright": true, "character": true, "filename": true, "rating": true, "website": true, "websitename": true, "width": true, "height": true, "author": true, "authorid": true, "position": true, "score": true, "date": true, "current_date": true, "name": true, "title": true, "num": true}

func ValidateFilenameTemplate(format string) error {
	if format == "" {
		return nil
	}
	if len(format) > 512 || strings.HasPrefix(format, "/") || strings.ContainsAny(format, "\\:") || strings.IndexFunc(format, unicode.IsControl) >= 0 || !strings.HasSuffix(format, ".%ext%") || len(strings.Split(format, "/")) > 8 {
		return fmt.Errorf("use a relative template up to 512 bytes and eight components, ending in .%%ext%%")
	}
	for _, part := range strings.Split(format, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("filename template cannot contain empty or parent path components")
		}
	}
	matches := filenameToken.FindAllStringSubmatch(format, -1)
	for _, m := range matches {
		if !filenameTokens[m[1]] {
			return fmt.Errorf("unsupported filename token: %s", m[1])
		}
	}
	if strings.Contains(filenameToken.ReplaceAllString(format, ""), "%") {
		return fmt.Errorf("invalid filename token; use %%artist%%, %%copyright%%, %%character%%, %%id%%, %%md5%% and %%ext%%")
	}
	return nil
}
func filenameComponent(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, value)
	value = strings.Trim(value, " .")
	if value == "" || value == "." || value == ".." {
		return "unknown"
	}
	stem := strings.ToUpper(strings.Split(value, ".")[0])
	if stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" || (len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '0' && stem[3] <= '9') {
		value = "_" + value
	}
	return value
}

// RenderFilename implements Grabber's common %token% vocabulary. Values never
// introduce directories: only literal template slashes create folder levels.
func RenderFilename(format string, s Source, p Post, md5, extension string, num int) (string, error) {
	return renderFilenameWithSeparator(format, s, p, md5, extension, num, "+")
}

// RenderLegacyFilename reproduces the old category-list separator for a
// verified, opt-in download migration. It must not be used for new downloads.
func RenderLegacyFilename(format string, s Source, p Post, md5, extension string, num int) (string, error) {
	return renderFilenameWithSeparator(format, s, p, md5, extension, num, ", ")
}

func renderFilenameWithSeparator(format string, s Source, p Post, md5, extension string, num int, separator string) (string, error) {
	if err := ValidateFilenameTemplate(format); err != nil {
		return "", err
	}
	if format == "" {
		return "", fmt.Errorf("empty template")
	}
	id := p.RemoteID
	if id == "" {
		id = p.ID
	}
	filename := p.Filename
	if filename == "" {
		if u, e := url.Parse(p.OriginalURL); e == nil {
			filename = path.Base(u.Path)
		}
	}
	filename = strings.TrimSuffix(filename, path.Ext(filename))
	website, _ := url.Parse(s.URL)
	values := map[string]string{"id": id, "asset_id": p.ID, "md5": md5, "ext": extension, "filename": filename, "rating": p.Rating, "website": website.Hostname(), "websitename": s.Name, "width": strconv.FormatInt(p.Width, 10), "height": strconv.FormatInt(p.Height, 10), "author": p.Author, "authorid": p.AuthorID, "position": strconv.Itoa(max(1, p.Position)), "score": strconv.FormatInt(p.Score, 10), "name": p.Title, "title": p.Title, "num": strconv.Itoa(num), "current_date": time.Now().UTC().Format("01-02-2006 15.04")}
	if date, err := time.Parse(time.RFC3339, p.CreatedAt); err == nil {
		values["date"] = date.UTC().Format("01-02-2006 15.04")
	}
	lists := map[string][]string{}
	for _, category := range []string{"artist", "copyright", "character"} {
		tags := []string{}
		for _, tag := range p.Tags {
			if tag.Category == category {
				value := tag.Label
				if value == "" {
					value = tag.Name
				}
				tags = append(tags, value)
			}
		}
		lists[category] = tags
		values[category] = strings.Join(tags, separator)
	}
	parts := strings.Split(format, "/")
	for i, part := range parts {
		parts[i] = renderFilenameComponent(part, values, lists, separator, i == len(parts)-1)
	}
	value := strings.Join(parts, "/")
	if len(value) > 1200 {
		return "", fmt.Errorf("rendered path is too long")
	}
	return value, nil
}

const (
	maxFilenameComponentBytes = 200
	// A shortened file name leaves room for the "_N" suffix that collision
	// handling adds, so the final name still stays at or under 200 bytes.
	shortenedFilenameBytes = 190
)

// Tokens that identify a post or describe the file are never shortened, so a
// shortened name still finds the same post and stays unique.
var fixedFilenameTokens = map[string]bool{"id": true, "asset_id": true, "md5": true, "ext": true, "num": true, "position": true, "width": true, "height": true, "score": true, "date": true, "current_date": true, "authorid": true}

// renderFilenameComponent fills one template component. A component over 200
// bytes is shortened instead of failing the download: the longest text token
// shrinks first (tag lists lose tags from the end and gain a "more" marker,
// other text is cut at a character boundary), and only if the template's own
// text is still too long is the whole name cut, keeping its extension. The
// result is deterministic, because filename migration re-renders templates to
// find saved files. Components that already fit are unchanged.
func renderFilenameComponent(part string, values map[string]string, lists map[string][]string, separator string, last bool) string {
	local := make(map[string]string, len(values))
	for k, v := range values {
		local[k] = v
	}
	render := func() string {
		return filenameComponent(filenameToken.ReplaceAllStringFunc(part, func(token string) string {
			return filenameComponent(local[strings.Trim(token, "%")])
		}))
	}
	rendered := render()
	if len(rendered) <= maxFilenameComponentBytes {
		return rendered
	}
	limit := maxFilenameComponentBytes
	if last {
		limit = shortenedFilenameBytes
	}
	names := []string{}
	seen := map[string]bool{}
	for _, m := range filenameToken.FindAllStringSubmatch(part, -1) {
		if !fixedFilenameTokens[m[1]] && !seen[m[1]] {
			seen[m[1]] = true
			names = append(names, m[1])
		}
	}
	kept := map[string]int{}
	for _, name := range names {
		kept[name] = len(lists[name])
	}
	exhausted := map[string]bool{}
	for len(rendered) > limit {
		best, bestLen := "", 0
		for _, name := range names {
			if n := len(filenameComponent(local[name])); !exhausted[name] && n > bestLen {
				best, bestLen = name, n
			}
		}
		if best == "" {
			break
		}
		if kept[best] > 1 {
			kept[best]--
			local[best] = strings.Join(lists[best][:kept[best]], separator) + separator + "more"
			rendered = render()
			continue
		}
		before := len(rendered)
		current := filenameComponent(local[best])
		cut := truncateUTF8(current, len(current)-(len(rendered)-limit))
		if cut == "" {
			cut = truncateUTF8(current, utf8.RuneLen([]rune(current)[0]))
		}
		local[best] = cut
		rendered = render()
		if len(rendered) >= before {
			exhausted[best] = true
		}
	}
	if len(rendered) <= limit {
		return rendered
	}
	suffix := ""
	if last {
		if ext := "." + filenameComponent(local["ext"]); strings.HasSuffix(rendered, ext) && len(ext) < limit {
			suffix = ext
		}
	}
	stem := strings.TrimRight(truncateUTF8(strings.TrimSuffix(rendered, suffix), limit-len(suffix)), " .")
	if stem == "" {
		stem = "unknown"
	}
	return filenameComponent(stem + suffix)
}

// truncateUTF8 returns at most n bytes of s, cut at a character boundary and
// never between a character and the combining marks or joiners that follow it.
func truncateUTF8(s string, n int) string {
	if n >= len(s) {
		return s
	}
	if n <= 0 {
		return ""
	}
	i := n
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	for i > 0 {
		next, _ := utf8.DecodeRuneInString(s[i:])
		previous, _ := utf8.DecodeLastRuneInString(s[:i])
		if !unicode.Is(unicode.Mn, next) && !unicode.Is(unicode.Me, next) && next != '\u200d' && previous != '\u200d' {
			break
		}
		_, size := utf8.DecodeLastRuneInString(s[:i])
		i -= size
	}
	return strings.TrimRight(s[:i], " .")
}
