package booru

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5" //nolint:gosec // Test checksum.
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// referenceMegaMAC is a whole-buffer version of MEGA's file MAC, written
// independently of the streaming megaMAC.
func referenceMegaMAC(t *testing.T, aesKey []byte, nonce [8]byte, data []byte) [8]byte {
	t.Helper()
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		t.Fatal(err)
	}
	var bounds []int
	pos, size := 0, 128<<10
	for pos < len(data) {
		end := pos + size
		if end > len(data) {
			end = len(data)
		}
		bounds = append(bounds, end)
		pos = end
		if size < 1<<20 {
			size += 128 << 10
		}
	}
	fileMAC := make([]byte, 16)
	start := 0
	for _, end := range bounds {
		chunk := append([]byte(nil), data[start:end]...)
		if rem := len(chunk) % 16; rem != 0 {
			chunk = append(chunk, make([]byte, 16-rem)...)
		}
		iv := append(append([]byte(nil), nonce[:]...), nonce[:]...)
		out := make([]byte, len(chunk))
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, chunk)
		chunkMAC := out[len(out)-16:]
		for i := range fileMAC {
			fileMAC[i] ^= chunkMAC[i]
		}
		block.Encrypt(fileMAC, fileMAC)
		start = end
	}
	var condensed [8]byte
	binary.BigEndian.PutUint32(condensed[0:4], binary.BigEndian.Uint32(fileMAC[0:4])^binary.BigEndian.Uint32(fileMAC[4:8]))
	binary.BigEndian.PutUint32(condensed[4:8], binary.BigEndian.Uint32(fileMAC[8:12])^binary.BigEndian.Uint32(fileMAC[12:16]))
	return condensed
}

func TestMegaMACMatchesReferenceAcrossChunkBoundaries(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	key := make([]byte, 16)
	rng.Read(key)
	var nonce [8]byte
	rng.Read(nonce[:])
	block, _ := aes.NewCipher(key)
	for _, size := range []int{0, 1, 15, 16, 17, 128 << 10, 128<<10 + 1, 3<<20 + 12345, 6 << 20} {
		data := make([]byte, size)
		rng.Read(data)
		want := referenceMegaMAC(t, key, nonce, data)
		for _, step := range []int{1 << 20, 7, 4093, 65536} {
			if step == 7 && size > 200<<10 {
				continue // keep the byte-at-a-time style case quick
			}
			m := newMegaMAC(block, nonce)
			for off := 0; off < len(data); off += step {
				end := off + step
				if end > len(data) {
					end = len(data)
				}
				_, _ = m.Write(data[off:end])
			}
			if got := m.Sum(); got != want {
				t.Fatalf("size %d step %d: MAC %x, want %x", size, step, got, want)
			}
		}
	}
}

type megaFixture struct {
	link      string
	plain     []byte
	api       *httptest.Server
	apiCalls  atomic.Int32
	apiReply  func(call int32) string
	dlStatus  int
	dlHeaders map[string]string
}

// newMegaFixture encrypts plain the way MEGA stores it and serves the API and
// the storage download from one local TLS server.
func newMegaFixture(t *testing.T, plain []byte, corruptData bool) *megaFixture {
	t.Helper()
	rng := rand.New(rand.NewSource(int64(len(plain))))
	aesKey := make([]byte, 16)
	rng.Read(aesKey)
	var nonce [8]byte
	rng.Read(nonce[:])
	mac := referenceMegaMAC(t, aesKey, nonce, plain)
	// A node key is (aesKey XOR nonce||mac) followed by nonce||mac.
	nodeKey := make([]byte, 32)
	copy(nodeKey[16:24], nonce[:])
	copy(nodeKey[24:32], mac[:])
	for i := 0; i < 16; i++ {
		nodeKey[i] = aesKey[i] ^ nodeKey[16+i]
	}
	block, _ := aes.NewCipher(aesKey)
	iv := make([]byte, 16)
	copy(iv, nonce[:])
	encrypted := make([]byte, len(plain))
	cipher.NewCTR(block, iv).XORKeyStream(encrypted, plain)
	if corruptData {
		encrypted[len(encrypted)-3] ^= 0x40 // past the sniffed header
	}
	attrs := []byte(`MEGA{"n":"picture.png"}`)
	attrs = append(attrs, make([]byte, 16-len(attrs)%16)...)
	cipher.NewCBCEncrypter(block, make([]byte, 16)).CryptBlocks(attrs, attrs)

	f := &megaFixture{plain: plain, dlStatus: http.StatusOK}
	f.api = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cs":
			call := f.apiCalls.Add(1)
			if f.apiReply != nil {
				if reply := f.apiReply(call); reply != "" {
					fmt.Fprint(w, reply)
					return
				}
			}
			fmt.Fprintf(w, `[{"s":%d,"at":%q,"g":%q}]`, len(plain),
				base64.RawURLEncoding.EncodeToString(attrs), f.api.URL+"/dl/abc")
		case "/dl/abc":
			if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
				t.Errorf("credentials sent to MEGA storage")
			}
			for k, v := range f.dlHeaders {
				w.Header().Set(k, v)
			}
			w.WriteHeader(f.dlStatus)
			if f.dlStatus == http.StatusOK {
				_, _ = w.Write(encrypted)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.api.Close)
	oldAPI, oldHost, oldDelay := megaAPIURL, megaStorageHost, megaRetryDelay
	megaAPIURL = f.api.URL + "/cs"
	megaStorageHost = func(host string) bool { return host == "127.0.0.1" }
	megaRetryDelay = time.Millisecond
	t.Cleanup(func() { megaAPIURL, megaStorageHost, megaRetryDelay = oldAPI, oldHost, oldDelay })
	f.link = "https://mega.nz/file/AbCdEfGh#" + base64.RawURLEncoding.EncodeToString(nodeKey)
	return f
}

func megaTestPNG(size int) []byte {
	data := make([]byte, size)
	rand.New(rand.NewSource(int64(size))).Read(data)
	copy(data, "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	return data
}

func TestFetchMegaMediaDecryptsAndVerifies(t *testing.T) {
	plain := megaTestPNG(1<<20 + 777777) // crosses the 128 KiB..1 MiB chunk steps
	f := newMegaFixture(t, plain, false)
	sum := md5.Sum(plain) //nolint:gosec // Test checksum.
	var out bytes.Buffer
	info, err := fetchMegaMedia(context.Background(), f.api.Client(), MediaRequest{
		URL: f.link, Limit: 8 << 20, ExpectedBytes: int64(len(plain)), ExpectedMD5: fmt.Sprintf("%x", sum),
	}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), plain) || info.Extension != "png" || info.Bytes != int64(len(plain)) {
		t.Fatalf("unexpected result %+v (%d bytes written)", info, out.Len())
	}

	// The legacy #!ID!KEY form decodes to the same file.
	legacy := "https://mega.nz/#!AbCdEfGh!" + f.link[strings.Index(f.link, "#")+1:]
	out.Reset()
	if _, err = fetchMegaMedia(context.Background(), f.api.Client(), MediaRequest{URL: legacy, Limit: 8 << 20}, &out); err != nil {
		t.Fatalf("legacy link: %v", err)
	}
}

func TestFetchMegaMediaRejectsBadMAC(t *testing.T) {
	f := newMegaFixture(t, megaTestPNG(300000), true)
	_, err := fetchMegaMedia(context.Background(), f.api.Client(), MediaRequest{URL: f.link, Limit: 8 << 20}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "integrity check") {
		t.Fatalf("expected integrity error, got %v", err)
	}
}

func TestFetchMegaMediaWrongKey(t *testing.T) {
	f := newMegaFixture(t, megaTestPNG(4096), false)
	key := []byte(f.link[strings.Index(f.link, "#")+1:])
	if key[0] == 'A' {
		key[0] = 'B'
	} else {
		key[0] = 'A'
	}
	link := f.link[:strings.Index(f.link, "#")+1] + string(key)
	_, err := fetchMegaMedia(context.Background(), f.api.Client(), MediaRequest{URL: link, Limit: 8 << 20}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "decryption key is wrong") {
		t.Fatalf("expected wrong key error, got %v", err)
	}
}

func TestFetchMegaMediaAPIErrors(t *testing.T) {
	f := newMegaFixture(t, megaTestPNG(4096), false)
	f.apiReply = func(call int32) string {
		if call <= 2 {
			return "-3" // temporary; retried
		}
		return ""
	}
	if _, err := fetchMegaMedia(context.Background(), f.api.Client(), MediaRequest{URL: f.link, Limit: 1 << 20}, io.Discard); err != nil {
		t.Fatalf("retry after EAGAIN: %v", err)
	}
	for reply, want := range map[string]string{
		"-9":                "not found",
		"[-16]":             "no longer available",
		"[-17]":             "quota",
		`[{"e":-11,"s":1}]`: "refused access",
	} {
		f.apiReply = func(int32) string { return reply }
		_, err := fetchMegaMedia(context.Background(), f.api.Client(), MediaRequest{URL: f.link, Limit: 1 << 20}, io.Discard)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("reply %s: got %v, want %q", reply, err, want)
		}
	}
}

func TestFetchMegaMediaLimitsAndQuota(t *testing.T) {
	f := newMegaFixture(t, megaTestPNG(8192), false)
	if _, err := fetchMegaMedia(context.Background(), f.api.Client(), MediaRequest{URL: f.link, Limit: 4096}, io.Discard); err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("expected size limit error before download, got %v", err)
	}
	f.dlStatus = 509
	f.dlHeaders = map[string]string{"X-MEGA-Time-Left": "600"}
	if _, err := fetchMegaMedia(context.Background(), f.api.Client(), MediaRequest{URL: f.link, Limit: 1 << 20}, io.Discard); err == nil || !strings.Contains(err.Error(), "about 10 minutes") {
		t.Fatalf("expected quota error, got %v", err)
	}
	f.dlStatus = http.StatusOK
	megaStorageHost = megaDownloadHost // the local server is not a MEGA host
	if _, err := fetchMegaMedia(context.Background(), f.api.Client(), MediaRequest{URL: f.link, Limit: 1 << 20}, io.Discard); err == nil || !strings.Contains(err.Error(), "unexpected download location") {
		t.Fatalf("expected storage host refusal, got %v", err)
	}
}

func TestMegaDownloadHost(t *testing.T) {
	for host, want := range map[string]bool{
		"gfs270n111.userstorage.mega.co.nz": true,
		"mega.nz":                           true,
		"evil.example":                      false,
		"mega.co.nz.evil.example":           false,
		"notmega.co.nz":                     false,
	} {
		if got := megaDownloadHost(host); got != want {
			t.Errorf("%s: got %v", host, got)
		}
	}
}
