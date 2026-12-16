package scraper

import (
	"bufio"
	"compress/flate"
	"compress/gzip"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
	utls "github.com/refraction-networking/utls"
	"golang.org/x/net/http2"
	"golang.org/x/net/proxy"
)

// The browser identity sent by Surf scrapers. The TLS ClientHello, the
// User-Agent and the client hints all name the same Chrome release, since
// sites that check fingerprints compare them.
var browserHello = utls.HelloChrome_133

const (
	browserUserAgent      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/133.0.0.0 Safari/537.36"
	browserSecCHUA        = `"Not(A:Brand";v="99", "Google Chrome";v="133", "Chromium";v="133"`
	browserAccept         = "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7"
	browserAcceptEncoding = "gzip, deflate, br, zstd"
	browserAcceptLanguage = "en-US,en;q=0.9"
	browserDialTimeout    = 30 * time.Second
)

// browserTransport fetches pages with a Chrome TLS fingerprint and Chrome
// request headers. HTTPS hosts get HTTP/2 or HTTP/1.1, whichever the server
// picks from Chrome's ALPN list.
type browserTransport struct {
	proxyURL *url.URL
	insecure bool

	plain  *http.Transport  // http:// requests, through the proxy if any
	h1     *http.Transport  // https:// hosts that chose HTTP/1.1
	h2     *http2.Transport // https:// hosts that chose HTTP/2
	dialer net.Dialer

	mu      sync.Mutex
	alpn    map[string]string   // host:port -> negotiated protocol
	pending map[string]net.Conn // first connection to a host, kept for its transport
}

func newBrowserTransport(proxyURL string, certCheck bool) (*browserTransport, error) {
	t := &browserTransport{
		insecure: !certCheck,
		dialer:   net.Dialer{Timeout: browserDialTimeout, KeepAlive: 30 * time.Second},
		alpn:     map[string]string{},
		pending:  map[string]net.Conn{},
	}

	if proxyURL != "" {
		u, err := url.Parse(proxyURL)
		if err != nil {
			return nil, fmt.Errorf("parsing proxy url: %w", err)
		}
		switch u.Scheme {
		case "http", "https", "socks5", "socks5h":
		default:
			return nil, fmt.Errorf("unsupported proxy scheme %q", u.Scheme)
		}
		t.proxyURL = u
	}

	t.plain = &http.Transport{
		Proxy:               http.ProxyURL(t.proxyURL),
		DialContext:         t.dialer.DialContext,
		MaxIdleConnsPerHost: maxIdleConnsPerHost,
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  true,
	}
	if t.proxyURL != nil && strings.HasPrefix(t.proxyURL.Scheme, "socks5") {
		// net/http dials SOCKS proxies itself; route plain requests the same way
		t.plain.Proxy = nil
		t.plain.DialContext = t.dialTCP
	}
	t.h1 = &http.Transport{
		DialTLSContext:      t.dialTLSForTransport,
		MaxIdleConnsPerHost: maxIdleConnsPerHost,
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  true,
	}
	t.h2 = &http2.Transport{
		DialTLSContext: func(ctx context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
			return t.dialTLSForTransport(ctx, network, addr)
		},
		DisableCompression:        true,
		MaxHeaderListSize:         262144,
		MaxDecoderHeaderTableSize: 65536,
		IdleConnTimeout:           90 * time.Second,
	}
	return t, nil
}

func (t *browserTransport) CloseIdleConnections() {
	t.plain.CloseIdleConnections()
	t.h1.CloseIdleConnections()
	t.h2.CloseIdleConnections()

	t.mu.Lock()
	defer t.mu.Unlock()
	for addr, c := range t.pending {
		_ = c.Close()
		delete(t.pending, addr)
	}
}

func (t *browserTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	setBrowserHeaders(req)

	resp, err := t.roundTrip(req)
	if err != nil {
		return nil, err
	}
	if err := decodeBrowserBody(resp); err != nil {
		resp.Body.Close()
		return nil, err
	}
	return resp, nil
}

func (t *browserTransport) roundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" {
		return t.plain.RoundTrip(req)
	}

	addr := hostPort(req.URL)
	t.mu.Lock()
	proto, known := t.alpn[addr]
	t.mu.Unlock()

	if !known {
		conn, err := t.dialTLS(req.Context(), addr)
		if err != nil {
			return nil, err
		}
		proto = conn.ConnectionState().NegotiatedProtocol

		t.mu.Lock()
		t.alpn[addr] = proto
		if old := t.pending[addr]; old != nil {
			_ = old.Close()
		}
		t.pending[addr] = conn
		t.mu.Unlock()
	}

	if proto == http2.NextProtoTLS {
		return t.h2.RoundTrip(req)
	}
	return t.h1.RoundTrip(req)
}

// dialTLSForTransport hands a transport the connection made while learning a
// host's protocol, or dials a new one.
func (t *browserTransport) dialTLSForTransport(ctx context.Context, _ string, addr string) (net.Conn, error) {
	t.mu.Lock()
	conn := t.pending[addr]
	delete(t.pending, addr)
	t.mu.Unlock()
	if conn != nil {
		return conn, nil
	}
	return t.dialTLS(ctx, addr)
}

func (t *browserTransport) dialTLS(ctx context.Context, addr string) (*utls.UConn, error) {
	raw, err := t.dialTCP(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}

	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		raw.Close()
		return nil, err
	}

	conn := utls.UClient(raw, &utls.Config{
		ServerName:         host,
		InsecureSkipVerify: t.insecure, //nolint:gosec // follows the scraper certificate check setting
	}, browserHello)

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(browserDialTimeout))
	}
	if err := conn.HandshakeContext(ctx); err != nil {
		raw.Close()
		return nil, fmt.Errorf("tls handshake with %s: %w", addr, err)
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

// dialTCP opens a TCP connection to addr, through the proxy if one is set.
func (t *browserTransport) dialTCP(ctx context.Context, network, addr string) (net.Conn, error) {
	if t.proxyURL == nil {
		return t.dialer.DialContext(ctx, network, addr)
	}

	switch t.proxyURL.Scheme {
	case "socks5", "socks5h":
		d, err := proxy.FromURL(t.proxyURL, &t.dialer)
		if err != nil {
			return nil, err
		}
		if cd, ok := d.(proxy.ContextDialer); ok {
			return cd.DialContext(ctx, network, addr)
		}
		return d.Dial(network, addr)
	default:
		return t.dialConnect(ctx, addr)
	}
}

// dialConnect opens a tunnel to addr through an HTTP(S) proxy.
func (t *browserTransport) dialConnect(ctx context.Context, addr string) (net.Conn, error) {
	proxyAddr := hostPort(t.proxyURL)
	conn, err := t.dialer.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, fmt.Errorf("connecting to proxy: %w", err)
	}

	if t.proxyURL.Scheme == "https" {
		tlsConn := tls.Client(conn, &tls.Config{
			ServerName:         t.proxyURL.Hostname(),
			InsecureSkipVerify: t.insecure, //nolint:gosec // follows the scraper certificate check setting
		})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			conn.Close()
			return nil, fmt.Errorf("tls handshake with proxy: %w", err)
		}
		conn = tlsConn
	}

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(browserDialTimeout))
	}

	connectReq := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Opaque: addr},
		Host:   addr,
		Header: http.Header{},
	}
	if u := t.proxyURL.User; u != nil {
		pass, _ := u.Password()
		creds := base64.StdEncoding.EncodeToString([]byte(u.Username() + ":" + pass))
		connectReq.Header.Set("Proxy-Authorization", "Basic "+creds)
	}
	if err := connectReq.Write(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("writing proxy CONNECT: %w", err)
	}

	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, connectReq)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("reading proxy CONNECT response: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		conn.Close()
		return nil, fmt.Errorf("proxy CONNECT to %s: %s", addr, resp.Status)
	}
	if br.Buffered() > 0 {
		conn.Close()
		return nil, errors.New("proxy sent data before the tunnel was used")
	}

	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

func hostPort(u *url.URL) string {
	port := u.Port()
	if port == "" {
		switch u.Scheme {
		case "https":
			port = "443"
		case "socks5", "socks5h":
			port = "1080"
		default:
			port = "80"
		}
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// setBrowserHeaders adds Chrome's navigation headers that the request does not
// already carry.
func setBrowserHeaders(req *http.Request) {
	defaults := [...][2]string{
		{"sec-ch-ua", browserSecCHUA},
		{"sec-ch-ua-mobile", "?0"},
		{"sec-ch-ua-platform", `"Windows"`},
		{"Upgrade-Insecure-Requests", "1"},
		{"User-Agent", browserUserAgent},
		{"Accept", browserAccept},
		{"Sec-Fetch-Site", "none"},
		{"Sec-Fetch-Mode", "navigate"},
		{"Sec-Fetch-User", "?1"},
		{"Sec-Fetch-Dest", "document"},
		{"Accept-Encoding", browserAcceptEncoding},
		{"Accept-Language", browserAcceptLanguage},
	}
	for _, h := range defaults {
		if req.Header.Get(h[0]) == "" {
			req.Header.Set(h[0], h[1])
		}
	}
}

// decodeBrowserBody undoes the content encodings Chrome asks for.
func decodeBrowserBody(resp *http.Response) error {
	encoding := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding")))
	if encoding == "" || encoding == "identity" {
		return nil
	}

	var (
		r   io.Reader
		err error
		cl  func()
	)
	switch encoding {
	case "gzip", "x-gzip":
		var gz *gzip.Reader
		gz, err = gzip.NewReader(resp.Body)
		if gz != nil {
			r, cl = gz, func() { gz.Close() }
		}
	case "deflate":
		fr := flate.NewReader(resp.Body)
		r, cl = fr, func() { fr.Close() }
	case "br":
		r = brotli.NewReader(resp.Body)
	case "zstd":
		var zr *zstd.Decoder
		zr, err = zstd.NewReader(resp.Body)
		if zr != nil {
			r, cl = zr, zr.Close
		}
	default:
		return nil
	}
	if err != nil {
		return fmt.Errorf("decoding %s response: %w", encoding, err)
	}

	resp.Body = &decodedBody{Reader: r, closeDecoder: cl, raw: resp.Body}
	resp.Header.Del("Content-Encoding")
	resp.Header.Del("Content-Length")
	resp.ContentLength = -1
	resp.Uncompressed = true
	return nil
}

type decodedBody struct {
	io.Reader
	closeDecoder func()
	raw          io.ReadCloser
}

func (b *decodedBody) Close() error {
	if b.closeDecoder != nil {
		b.closeDecoder()
	}
	return b.raw.Close()
}
