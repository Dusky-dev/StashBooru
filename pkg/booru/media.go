package booru

import (
	"context"
	"crypto/md5" //nolint:gosec // Provider content checksum, not authentication.
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MediaRequest can only use a provider URL validated against the source's CDN
// allowlist. Callers must obtain it from a server-owned search snapshot.
type MediaRequest struct {
	URL           string
	Limit         int64
	ExpectedBytes int64
	ExpectedMD5   string
	ImagesOnly    bool
	AllowZIP      bool // Only for bounded, server-owned ZIP/CBZ/7z/RAR inspection.
	AllowSWF      bool // Only for downloading an original as an attachment.
}

type MediaInfo struct {
	ContentType, Extension, MD5 string
	Bytes                       int64
}

func (c *Client) FetchMedia(ctx context.Context, source Source, input MediaRequest, output io.Writer) (MediaInfo, error) {
	var ret MediaInfo
	isMega := source.ID == SharedLinkSource().ID && source.Instance() == SharedLinkSource().Instance() && ValidMegaSharedFileURL(input.URL)
	if err := ctx.Err(); err != nil {
		return ret, err
	}
	if source.Validate() != nil || input.URL == "" || (!isMega && source.mediaURL(input.URL) != input.URL) || input.Limit < 1 || input.Limit > 512<<20 || input.ExpectedBytes > input.Limit {
		return ret, fmt.Errorf("media is unavailable, unsafe or exceeds the download limit")
	}
	timeout := 2 * time.Minute
	if isMega {
		// A bounded large video transfer may take longer than a thumbnail.
		// The owning download job has a separate 30-minute cancellation.
		timeout = 15 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	select {
	case c.media <- struct{}{}:
		defer func() { <-c.media }()
	case <-ctx.Done():
		return ret, ctx.Err()
	}
	if isMega {
		return fetchMegaMedia(ctx, c.http, input, output)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, input.URL, nil)
	if err != nil {
		return ret, fmt.Errorf("invalid media request")
	}
	headers := func(req *http.Request) {
		req.Header.Set("User-Agent", "StashBooru/1.0 (https://github.com/Dusky-dev/StashBooru)")
		referer := strings.TrimRight(source.URL, "/") + "/"
		if source.Engine == "pixiv" {
			referer = "https://www.pixiv.net/"
		}
		req.Header.Set("Referer", referer)
		req.Header.Del("Cookie")
		if source.Engine == "pawchive" && source.APIKey != "" && strings.EqualFold(req.URL.Hostname(), "file.pawchive.pw") {
			req.AddCookie(&http.Cookie{Name: "session", Value: source.APIKey})
		}
		source.addCookies(req)
		req.Header.Del("Authorization")
		base, _ := url.Parse(source.URL)
		if strings.EqualFold(req.URL.Hostname(), base.Hostname()) && (source.Engine == "danbooru" || source.Engine == "e621") && source.APIKey != "" {
			req.SetBasicAuth(source.Login, source.APIKey)
		}
	}
	headers(req)
	client := *c.http
	client.Timeout = 2 * time.Minute
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 3 || source.mediaURL(next.URL.String()) != next.URL.String() {
			return fmt.Errorf("unsafe media redirect")
		}
		headers(next)
		return nil
	}
	res, err := client.Do(req)
	if err != nil {
		return ret, fmt.Errorf("media could not be reached; check source CDN hosts and server connectivity")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		if source.Cookies != "" && res.Request != nil && res.Request.Header.Get("Cookie") != "" && (res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden) {
			return ret, fmt.Errorf("media provider returned HTTP %d; the cookies saved for this source may have expired", res.StatusCode)
		}
		return ret, fmt.Errorf("media provider returned HTTP %d", res.StatusCode)
	}
	if res.ContentLength > input.Limit {
		return ret, fmt.Errorf("media exceeds the size limit")
	}
	return readValidatedMedia(res.Body, input, output, res.ContentLength)
}

// readValidatedMedia enforces the same MIME, length and checksum policy for
// HTTPS providers and explicitly opted-in MEGA decryption streams.
func readValidatedMedia(body io.Reader, input MediaRequest, output io.Writer, contentLength int64) (MediaInfo, error) {
	var ret MediaInfo
	prefix := make([]byte, 512)
	n, err := io.ReadFull(body, prefix)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return ret, fmt.Errorf("cannot read media")
	}
	if int64(n) > input.Limit {
		return ret, fmt.Errorf("media exceeds size limit")
	}
	prefix = prefix[:n]
	ret.ContentType = http.DetectContentType(prefix)
	if input.AllowZIP && len(prefix) >= 4 && string(prefix[:4]) == "PK\x03\x04" {
		ret.ContentType = "application/zip"
	}
	if input.AllowZIP && len(prefix) >= 6 && string(prefix[:6]) == "7z\xbc\xaf\x27\x1c" {
		ret.ContentType = "application/x-7z-compressed"
	}
	if input.AllowZIP && len(prefix) >= 7 && string(prefix[:6]) == "Rar!\x1a\x07" &&
		(prefix[6] == 0x00 || (prefix[6] == 0x01 && len(prefix) >= 8 && prefix[7] == 0x00)) {
		ret.ContentType = "application/vnd.rar"
	}
	switch ret.ContentType {
	case "application/zip":
		if !input.AllowZIP {
			return ret, fmt.Errorf("unsupported media type")
		}
		ret.Extension = "zip"
	case "application/x-7z-compressed":
		if !input.AllowZIP {
			return ret, fmt.Errorf("unsupported media type")
		}
		ret.Extension = "7z"
	case "application/vnd.rar", "application/x-rar-compressed":
		if !input.AllowZIP {
			return ret, fmt.Errorf("unsupported media type")
		}
		ret.Extension = "rar"
	case "image/jpeg":
		ret.Extension = "jpg"
	case "image/png":
		ret.Extension = "png"
	case "image/gif":
		ret.Extension = "gif"
	case "image/webp":
		ret.Extension = "webp"
	case "image/bmp":
		ret.Extension = "bmp"
	case "image/tiff":
		ret.Extension = "tiff"
	case "video/mp4":
		ret.Extension = "mp4"
	case "video/webm":
		ret.Extension = "webm"
	default:
		switch {
		case input.AllowSWF && !input.ImagesOnly && validFlashHeader(prefix):
			ret.ContentType, ret.Extension = "application/octet-stream", "swf"
		case len(prefix) >= 2 && prefix[0] == 0xff && prefix[1] == 0x0a:
			ret.ContentType, ret.Extension = "image/jxl", "jxl"
		case len(prefix) >= 12 && string(prefix[4:12]) == "JXL \r\n\x87\n":
			ret.ContentType, ret.Extension = "image/jxl", "jxl"
		case len(prefix) >= 12 && string(prefix[4:8]) == "ftyp" && (string(prefix[8:12]) == "avif" || string(prefix[8:12]) == "avis"):
			ret.ContentType, ret.Extension = "image/avif", "avif"
		default:
			return ret, fmt.Errorf("provider did not return a supported image or video; HTML and SVG are refused")
		}
	}
	if input.ImagesOnly && !strings.HasPrefix(ret.ContentType, "image/") {
		return ret, fmt.Errorf("preview is not an image")
	}
	h := md5.New() //nolint:gosec // Provider content identity.
	dest := io.MultiWriter(output, h)
	if _, err = dest.Write(prefix); err != nil {
		return ret, err
	}
	count, err := io.Copy(dest, io.LimitReader(body, input.Limit-int64(n)+1))
	ret.Bytes = int64(n) + count
	if err != nil || ret.Bytes > input.Limit || (contentLength >= 0 && contentLength != ret.Bytes) || (input.ExpectedBytes > 0 && input.ExpectedBytes != ret.Bytes) {
		return ret, fmt.Errorf("media was truncated or exceeded the size limit")
	}
	if ret.Extension == "swf" && string(prefix[:3]) == "FWS" &&
		ret.Bytes != int64(binary.LittleEndian.Uint32(prefix[4:8])) {
		return ret, fmt.Errorf("uncompressed SWF length does not match its header")
	}
	ret.MD5 = fmt.Sprintf("%x", h.Sum(nil))
	if input.ExpectedMD5 != "" && ret.MD5 != input.ExpectedMD5 {
		return ret, fmt.Errorf("original checksum does not match the reviewed post; refresh the search")
	}
	return ret, nil
}

func validFlashHeader(prefix []byte) bool {
	if len(prefix) < 10 || prefix[3] == 0 || binary.LittleEndian.Uint32(prefix[4:8]) < 16 {
		return false
	}
	switch string(prefix[:3]) {
	case "FWS":
		return len(prefix) >= 16
	case "CWS":
		return len(prefix) >= 15
	case "ZWS":
		return len(prefix) > 17
	default:
		return false
	}
}
