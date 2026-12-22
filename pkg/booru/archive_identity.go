package booru

import (
	"net/url"
	"path"
	"regexp"
	"strings"
)

// Kemono-style archives store files under /xx/yy/<sha256>.ext, where xx and
// yy are the first four hex digits of the content hash. In December 2026
// Pawchive added a storage-shard digit to the first folder (/2f4/be/f4be...)
// and the digit can differ between files. Only a path whose folders really are
// the hash's first four digits is rewritten. The old layout still redirects to
// the new one, so both name the same file.
var shardedArchivePath = regexp.MustCompile(`/([0-9]+)([0-9a-f]{2})/([0-9a-f]{2})/([0-9a-f]{64})(\.[0-9A-Za-z]+)?(?:$|[?#])`)

// canonicalArchiveFilePath rewrites a sharded archive file path to the legacy
// /xx/yy/<sha256>.ext layout. Anything else is returned unchanged.
func canonicalArchiveFilePath(value string) string {
	match := shardedArchivePath.FindStringSubmatchIndex(value)
	if match == nil {
		return value
	}
	hash := value[match[8]:match[9]]
	first, second := value[match[4]:match[5]], value[match[6]:match[7]]
	if first != hash[:2] || second != hash[2:4] {
		return value
	}
	// Drop only the shard digit.
	return value[:match[2]] + value[match[3]:]
}

// MediaIdentityURL returns the URL used to recognise an already downloaded
// asset. It equals the original URL except for archive layouts that changed
// without the file changing: Pawchive's sharded paths and its numbered file
// servers (n1.pawchive.pw, ...) map to the file.pawchive.pw legacy URL that
// earlier downloads recorded.
func MediaIdentityURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return raw
	}
	host := strings.ToLower(u.Hostname())
	if !strings.HasSuffix(host, ".pawchive.pw") && host != "pawchive.pw" {
		return raw
	}
	canonical := canonicalArchiveFilePath(u.EscapedPath())
	if canonical == u.EscapedPath() {
		// Legacy layout already, or not a content-addressed archive file.
		return raw
	}
	if pawchiveFileServer.MatchString(host) {
		u.Host = "file.pawchive.pw"
	}
	parsed, err := url.Parse(canonical)
	if err != nil {
		return raw
	}
	u.Path, u.RawPath = parsed.Path, parsed.RawPath
	return u.String()
}

var pawchiveFileServer = regexp.MustCompile(`^(?:file|n[0-9]+)\.pawchive\.pw$`)

// IsContentAddressedMediaURL reports whether a URL is a Pawchive archive file
// named by its content hash, in either path layout.
func IsContentAddressedMediaURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !pawchiveFileServer.MatchString(strings.ToLower(u.Hostname())) {
		return false
	}
	return contentAddressedPath.MatchString(u.EscapedPath())
}

var contentAddressedPath = regexp.MustCompile(`/[0-9]*[0-9a-f]{2}/[0-9a-f]{2}/[0-9a-f]{64}(\.[0-9A-Za-z]+)?$`)

// MediaIdentityURLVariants lists the addresses one Pawchive file may have been
// recorded under: the legacy URL and each sharded form (the shard digit is not
// known from the legacy URL). Other URLs give only themselves.
func MediaIdentityURLVariants(raw string) []string {
	legacy := MediaIdentityURL(raw)
	ret := []string{legacy}
	if raw != legacy {
		ret = append(ret, raw)
	}
	if !IsContentAddressedMediaURL(legacy) {
		return ret
	}
	u, err := url.Parse(legacy)
	if err != nil {
		return ret
	}
	dir, file := path.Split(u.Path)
	dir = strings.TrimSuffix(dir, "/")
	second := path.Base(dir)
	first := path.Base(path.Dir(dir))
	prefix := path.Dir(path.Dir(dir))
	if len(first) != 2 {
		return ret
	}
	for digit := '0'; digit <= '9'; digit++ {
		variant := *u
		variant.Path = path.Join(prefix, string(digit)+first, second, file)
		variant.RawPath = ""
		if value := variant.String(); value != raw {
			ret = append(ret, value)
		}
	}
	return ret
}
