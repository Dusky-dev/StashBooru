package booru

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// megaAPIURL is MEGA's public command endpoint. Tests replace it.
var megaAPIURL = "https://g.api.mega.co.nz/cs"

// megaRetryDelay is the first wait after a temporary MEGA API error; it doubles
// on each retry. Tests shorten it.
var megaRetryDelay = time.Second

// megaSequence numbers API requests; MEGA expects it to start at a random
// value and increase.
var megaSequence = func() *atomic.Uint64 {
	var seq atomic.Uint64
	var b [4]byte
	_, _ = rand.Read(b[:])
	seq.Store(uint64(binary.BigEndian.Uint32(b[:])))
	return &seq
}()

// megaStorageHost is replaced by tests that serve the file locally.
var megaStorageHost = megaDownloadHost

// megaDownloadHost limits the storage URL MEGA hands back to its own CDN, so a
// forged API response cannot point the server at another host.
func megaDownloadHost(host string) bool {
	host = strings.ToLower(host)
	return host == "mega.co.nz" || strings.HasSuffix(host, ".mega.co.nz") ||
		host == "mega.nz" || strings.HasSuffix(host, ".mega.nz") ||
		host == "mega.io" || strings.HasSuffix(host, ".mega.io")
}

// megaFileKey is the 256-bit node key of a public file link, split into its
// AES-128 key, CTR nonce and the expected condensed MAC.
type megaFileKey struct {
	aes   [16]byte
	nonce [8]byte
	mac   [8]byte
}

// parseMegaFileLink returns the file handle and key of a link that has already
// passed ValidMegaSharedFileURL.
func parseMegaFileLink(raw string) (string, megaFileKey, error) {
	var key megaFileKey
	u, err := url.Parse(raw)
	if err != nil {
		return "", key, err
	}
	var id, encoded string
	if strings.HasPrefix(u.Path, "/file/") {
		id, encoded = strings.TrimPrefix(u.Path, "/file/"), u.Fragment
	} else {
		parts := strings.Split(u.Fragment, "!")
		if len(parts) != 3 {
			return "", key, fmt.Errorf("unsupported MEGA file link")
		}
		id, encoded = parts[1], parts[2]
	}
	raw32, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(encoded, "="))
	if err != nil || len(raw32) != 32 {
		return "", key, fmt.Errorf("the MEGA link's decryption key is incomplete")
	}
	for i := 0; i < 16; i++ {
		key.aes[i] = raw32[i] ^ raw32[i+16]
	}
	copy(key.nonce[:], raw32[16:24])
	copy(key.mac[:], raw32[24:32])
	return id, key, nil
}

type megaFileInfo struct {
	Size       int64           `json:"s"`
	Attributes string          `json:"at"`
	URL        string          `json:"g"`
	Error      json.RawMessage `json:"e"`
}

// megaAPIError turns MEGA's numeric error codes into messages a person can act
// on. Codes: https://github.com/meganz/sdk/blob/master/include/mega/types.h
func megaAPIError(code int) error {
	switch code {
	case -9, -8:
		return fmt.Errorf("the MEGA file was not found; the link may be wrong or removed")
	case -14:
		return fmt.Errorf("the MEGA link's decryption key is wrong")
	case -11:
		return fmt.Errorf("MEGA refused access to this file")
	case -16:
		return fmt.Errorf("the MEGA file is no longer available (taken down or blocked)")
	case -17:
		return fmt.Errorf("MEGA's transfer quota was exceeded; try again later")
	case -3, -4, -6, -18:
		return fmt.Errorf("MEGA is temporarily busy; try again later")
	default:
		return fmt.Errorf("MEGA returned error %d", code)
	}
}

func megaRetryable(code int) bool {
	return code == -3 || code == -4 || code == -6 || code == -18
}

// megaRequestFile asks MEGA for the size, encrypted attributes and a temporary
// storage URL of a public file, retrying temporary errors with backoff.
func megaRequestFile(ctx context.Context, client *http.Client, id string) (megaFileInfo, error) {
	var info megaFileInfo
	body, err := json.Marshal([]map[string]any{{"a": "g", "g": 1, "ssl": 2, "p": id}})
	if err != nil {
		return info, err
	}
	delay := megaRetryDelay
	var lastErr error
	// A retry of the same command reuses its sequence number.
	endpoint := megaAPIURL + "?id=" + strconv.FormatUint(megaSequence.Add(1), 10)
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return info, ctx.Err()
			case <-time.After(delay):
			}
			delay *= 2
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return info, fmt.Errorf("invalid MEGA request")
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "StashBooru/1.0 (https://github.com/Dusky-dev/StashBooru)")
		res, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return info, ctx.Err()
			}
			lastErr = fmt.Errorf("MEGA could not be reached; check server connectivity")
			continue
		}
		payload, readErr := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		res.Body.Close()
		if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
			lastErr = fmt.Errorf("MEGA is temporarily busy; try again later")
			continue
		}
		if readErr != nil || res.StatusCode != http.StatusOK {
			return info, fmt.Errorf("MEGA returned HTTP %d", res.StatusCode)
		}
		payload = bytes.TrimSpace(payload)
		// Errors arrive as a bare number, or as a number inside the array.
		var code int
		if json.Unmarshal(payload, &code) == nil {
			if megaRetryable(code) {
				lastErr = megaAPIError(code)
				continue
			}
			return info, megaAPIError(code)
		}
		var items []json.RawMessage
		if json.Unmarshal(payload, &items) != nil || len(items) != 1 {
			return info, fmt.Errorf("MEGA returned an unexpected response")
		}
		if json.Unmarshal(items[0], &code) == nil {
			if megaRetryable(code) {
				lastErr = megaAPIError(code)
				continue
			}
			return info, megaAPIError(code)
		}
		info = megaFileInfo{}
		if json.Unmarshal(items[0], &info) != nil {
			return info, fmt.Errorf("MEGA returned an unexpected response")
		}
		if len(info.Error) > 0 && json.Unmarshal(info.Error, &code) == nil && code != 0 {
			if megaRetryable(code) {
				lastErr = megaAPIError(code)
				continue
			}
			return info, megaAPIError(code)
		}
		if info.URL == "" {
			return info, fmt.Errorf("MEGA did not offer a download for this file")
		}
		return info, nil
	}
	return info, lastErr
}

// megaCheckAttributes decrypts the node attributes (AES-CBC, zero IV). They
// begin with "MEGA{" only when the link carries the right key, which catches a
// mistyped key before any file data is transferred.
func megaCheckAttributes(block cipher.Block, encoded string) error {
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(encoded, "="))
	if err != nil || len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return fmt.Errorf("MEGA returned unreadable file details")
	}
	plain := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, make([]byte, aes.BlockSize)).CryptBlocks(plain, data)
	if !bytes.HasPrefix(plain, []byte("MEGA{")) {
		return fmt.Errorf("the MEGA link's decryption key is wrong")
	}
	return nil
}

// megaMAC computes MEGA's file MAC over the plaintext as it streams. The file
// is cut into chunks of 128 KiB, 256 KiB, ... 1 MiB, then 1 MiB each. Each
// chunk is CBC-MACed with IV nonce||nonce; the chunk MACs are CBC-MACed again
// with a zero IV and the result is condensed to 8 bytes.
type megaMAC struct {
	block     cipher.Block
	nonceIV   [16]byte
	chunk     [16]byte // running CBC-MAC of the current chunk
	file      [16]byte // running CBC-MAC over finished chunk MACs
	pending   [16]byte
	pendingN  int
	chunkLeft int64
	chunkNo   int
	inChunk   bool
}

func newMegaMAC(block cipher.Block, nonce [8]byte) *megaMAC {
	m := &megaMAC{block: block}
	copy(m.nonceIV[:8], nonce[:])
	copy(m.nonceIV[8:], nonce[:])
	return m
}

func (m *megaMAC) startChunk() {
	m.chunkNo++
	size := int64(1 << 20)
	if m.chunkNo <= 8 {
		size = int64(m.chunkNo) * 128 << 10
	}
	m.chunkLeft = size
	m.chunk = m.nonceIV
	m.inChunk = true
}

func (m *megaMAC) absorbBlock(b []byte) {
	for i := 0; i < 16; i++ {
		m.chunk[i] ^= b[i]
	}
	m.block.Encrypt(m.chunk[:], m.chunk[:])
}

func (m *megaMAC) finishChunk() {
	if m.pendingN > 0 {
		for i := m.pendingN; i < 16; i++ {
			m.pending[i] = 0
		}
		m.absorbBlock(m.pending[:])
		m.pendingN = 0
	}
	for i := 0; i < 16; i++ {
		m.file[i] ^= m.chunk[i]
	}
	m.block.Encrypt(m.file[:], m.file[:])
	m.inChunk = false
}

func (m *megaMAC) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		if !m.inChunk {
			m.startChunk()
		}
		take := int64(len(p))
		if take > m.chunkLeft {
			take = m.chunkLeft
		}
		part := p[:take]
		p = p[take:]
		m.chunkLeft -= take
		if m.pendingN > 0 {
			c := copy(m.pending[m.pendingN:], part)
			m.pendingN += c
			part = part[c:]
			if m.pendingN == 16 {
				m.absorbBlock(m.pending[:])
				m.pendingN = 0
			}
		}
		for len(part) >= 16 {
			m.absorbBlock(part[:16])
			part = part[16:]
		}
		if len(part) > 0 {
			m.pendingN = copy(m.pending[:], part)
		}
		if m.chunkLeft == 0 {
			m.finishChunk()
		}
	}
	return n, nil
}

// Sum finishes the last chunk and returns the condensed 8-byte MAC.
func (m *megaMAC) Sum() [8]byte {
	if m.inChunk {
		m.finishChunk()
	}
	var out [8]byte
	f := m.file
	binary.BigEndian.PutUint32(out[0:4], binary.BigEndian.Uint32(f[0:4])^binary.BigEndian.Uint32(f[4:8]))
	binary.BigEndian.PutUint32(out[4:8], binary.BigEndian.Uint32(f[8:12])^binary.BigEndian.Uint32(f[12:16]))
	return out
}

// fetchMegaMedia downloads and decrypts a public MEGA single-file link inside
// StashBooru, with no external helper. Folder links are never expanded, no
// credentials are sent, and the decrypted stream passes the same type, size and
// checksum policy as every other provider, plus MEGA's own file MAC.
func fetchMegaMedia(ctx context.Context, httpClient *http.Client, request MediaRequest, output io.Writer) (MediaInfo, error) {
	var empty MediaInfo
	if !ValidMegaSharedFileURL(request.URL) {
		return empty, fmt.Errorf("unsupported MEGA file link")
	}
	id, key, err := parseMegaFileLink(request.URL)
	if err != nil {
		return empty, err
	}
	block, err := aes.NewCipher(key.aes[:])
	if err != nil {
		return empty, fmt.Errorf("unsupported MEGA file link")
	}

	client := *httpClient
	client.Timeout = 0 // The caller's context bounds the whole transfer.
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return fmt.Errorf("unexpected MEGA redirect")
	}
	apiClient := client
	apiClient.Timeout = 30 * time.Second

	info, err := megaRequestFile(ctx, &apiClient, id)
	if err != nil {
		return empty, err
	}
	if err = megaCheckAttributes(block, info.Attributes); err != nil {
		return empty, err
	}
	if info.Size < 0 || info.Size > request.Limit {
		return empty, fmt.Errorf("media exceeds the size limit")
	}
	if request.ExpectedBytes > 0 && info.Size != request.ExpectedBytes {
		return empty, fmt.Errorf("media was truncated or exceeded the size limit")
	}
	storage, err := url.Parse(info.URL)
	if err != nil || storage.Scheme != "https" || storage.User != nil || !megaStorageHost(storage.Hostname()) {
		return empty, fmt.Errorf("MEGA offered an unexpected download location")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, storage.String(), nil)
	if err != nil {
		return empty, fmt.Errorf("invalid MEGA request")
	}
	req.Header.Set("User-Agent", "StashBooru/1.0 (https://github.com/Dusky-dev/StashBooru)")
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return empty, fmt.Errorf("MEGA download timed out")
		}
		return empty, fmt.Errorf("MEGA storage could not be reached; check server connectivity")
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == 509 || res.StatusCode == http.StatusTooManyRequests:
		if wait, convErr := strconv.Atoi(res.Header.Get("X-MEGA-Time-Left")); convErr == nil && wait > 0 {
			return empty, fmt.Errorf("MEGA's transfer quota was exceeded; try again in about %d minutes", (wait+59)/60)
		}
		return empty, fmt.Errorf("MEGA's transfer quota was exceeded; try again later")
	case res.StatusCode != http.StatusOK:
		return empty, fmt.Errorf("MEGA storage returned HTTP %d", res.StatusCode)
	}

	var iv [16]byte
	copy(iv[:8], key.nonce[:])
	mac := newMegaMAC(block, key.nonce)
	plain := io.TeeReader(&cipher.StreamReader{S: cipher.NewCTR(block, iv[:]), R: res.Body}, mac)
	result, err := readValidatedMedia(plain, request, output, info.Size)
	if err != nil {
		if ctx.Err() != nil {
			return empty, fmt.Errorf("MEGA download timed out")
		}
		return empty, err
	}
	if sum := mac.Sum(); subtle.ConstantTimeCompare(sum[:], key.mac[:]) != 1 {
		return empty, errors.New("MEGA file failed its integrity check; the link key may be wrong or the file damaged")
	}
	return result, nil
}
