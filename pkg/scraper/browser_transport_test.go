package scraper

import (
	"bytes"
	"compress/gzip"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
)

func newTLSTestServer(t *testing.T, h2 bool, handler http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(handler)
	srv.EnableHTTP2 = h2
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

func TestBrowserTransportNegotiatesProtocol(t *testing.T) {
	for _, tc := range []struct {
		name  string
		h2    bool
		proto string
	}{
		{"http2", true, "HTTP/2.0"},
		{"http1", false, "HTTP/1.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gotUA, gotCHUA string
			srv := newTLSTestServer(t, tc.h2, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotUA = r.UserAgent()
				gotCHUA = r.Header.Get("sec-ch-ua")
				_, _ = io.WriteString(w, r.Proto)
			}))

			tr, err := newBrowserTransport("", false)
			if err != nil {
				t.Fatal(err)
			}
			defer tr.CloseIdleConnections()
			client := &http.Client{Transport: tr}

			for i := 0; i < 3; i++ {
				resp, err := client.Get(srv.URL + "/page")
				if err != nil {
					t.Fatalf("request %d: %v", i, err)
				}
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				if string(body) != tc.proto {
					t.Fatalf("request %d: server saw %q, want %q", i, body, tc.proto)
				}
			}
			if gotUA != browserUserAgent {
				t.Errorf("User-Agent = %q", gotUA)
			}
			if gotCHUA != browserSecCHUA {
				t.Errorf("sec-ch-ua = %q", gotCHUA)
			}
		})
	}
}

func TestBrowserTransportCertCheck(t *testing.T) {
	srv := newTLSTestServer(t, true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	tr, err := newBrowserTransport("", true)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.CloseIdleConnections()
	resp, err := (&http.Client{Transport: tr}).Get(srv.URL)
	if err == nil {
		resp.Body.Close()
		t.Fatal("self-signed certificate accepted with the certificate check on")
	}
}

func TestBrowserTransportDecodesBodies(t *testing.T) {
	const text = "<html>decoded</html>"
	encoders := map[string]func(io.Writer) io.WriteCloser{
		"gzip": func(w io.Writer) io.WriteCloser { return gzip.NewWriter(w) },
		"br":   func(w io.Writer) io.WriteCloser { return brotli.NewWriter(w) },
		"zstd": func(w io.Writer) io.WriteCloser { z, _ := zstd.NewWriter(w); return z },
	}
	srv := newTLSTestServer(t, true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		enc := r.URL.Query().Get("enc")
		var buf bytes.Buffer
		wc := encoders[enc](&buf)
		_, _ = io.WriteString(wc, text)
		wc.Close()
		w.Header().Set("Content-Encoding", enc)
		_, _ = w.Write(buf.Bytes())
	}))

	tr, err := newBrowserTransport("", false)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr}
	for enc := range encoders {
		resp, err := client.Get(srv.URL + "/?enc=" + enc)
		if err != nil {
			t.Fatalf("%s: %v", enc, err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || string(body) != text {
			t.Errorf("%s: body %q, err %v", enc, body, err)
		}
	}
}

// connectProxy is a minimal HTTP CONNECT proxy that requires basic auth.
func connectProxy(t *testing.T, tunnels *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "CONNECT only", http.StatusMethodNotAllowed)
			return
		}
		if user, pass, ok := parseProxyAuth(r.Header.Get("Proxy-Authorization")); !ok || user != "u" || pass != "p" {
			w.WriteHeader(http.StatusProxyAuthRequired)
			return
		}
		upstream, err := net.Dial("tcp", r.Host)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		tunnels.Add(1)
		w.WriteHeader(http.StatusOK)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			upstream.Close()
			return
		}
		go func() { _, _ = io.Copy(upstream, conn); upstream.Close() }()
		go func() { _, _ = io.Copy(conn, upstream); conn.Close() }()
	}))
	t.Cleanup(srv.Close)
	return srv
}

func parseProxyAuth(h string) (string, string, bool) {
	r := &http.Request{Header: http.Header{"Authorization": {h}}}
	return r.BasicAuth()
}

func TestBrowserTransportHTTPProxy(t *testing.T) {
	var tunnels atomic.Int32
	proxySrv := connectProxy(t, &tunnels)
	target := newTLSTestServer(t, true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))

	u, _ := url.Parse(proxySrv.URL)
	u.User = url.UserPassword("u", "p")
	tr, err := newBrowserTransport(u.String(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.CloseIdleConnections()

	resp, err := (&http.Client{Transport: tr}).Get(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "ok" || tunnels.Load() != 1 {
		t.Fatalf("body %q through %d tunnels", body, tunnels.Load())
	}

	bad, _ := url.Parse(proxySrv.URL)
	bad.User = url.UserPassword("u", "wrong")
	tr2, err := newBrowserTransport(bad.String(), false)
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := (&http.Client{Transport: tr2}).Get(target.URL); err == nil {
		resp.Body.Close()
		t.Fatal("request succeeded with wrong proxy credentials")
	}
}
