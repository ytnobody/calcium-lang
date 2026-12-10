package main

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDefaultAddrIsLocalhostOnly(t *testing.T) {
	if defaultAddr != "127.0.0.1:8080" {
		t.Fatalf("defaultAddr = %q, want %q (regression: default must not bind all interfaces)", defaultAddr, "127.0.0.1:8080")
	}
	if isWildcardAddr(defaultAddr) {
		t.Fatalf("default addr %q must not be considered a wildcard bind", defaultAddr)
	}
}

func TestIsWildcardAddr(t *testing.T) {
	cases := map[string]bool{
		":8080":          true, // empty host = all interfaces
		"0.0.0.0:8080":   true, // explicit opt-in to all interfaces
		"[::]:8080":      true,
		"127.0.0.1:8080": false, // localhost-only (default)
		"localhost:8080": false,
	}
	for addr, want := range cases {
		if got := isWildcardAddr(addr); got != want {
			t.Errorf("isWildcardAddr(%q) = %v, want %v", addr, got, want)
		}
	}
}

func TestDisplayAddr(t *testing.T) {
	cases := map[string]string{
		":8080":          "localhost:8080",
		"127.0.0.1:8080": "127.0.0.1:8080",
		"0.0.0.0:8080":   "0.0.0.0:8080",
	}
	for addr, want := range cases {
		if got := displayAddr(addr); got != want {
			t.Errorf("displayAddr(%q) = %q, want %q", addr, got, want)
		}
	}
}

func TestAddHeaders(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	addHeaders(inner, false).ServeHTTP(rec, req)

	want := map[string]string{
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Embedder-Policy": "require-corp",
		"Content-Security-Policy":      contentSecurityPolicy,
		"X-Content-Type-Options":       "nosniff",
		"Referrer-Policy":              "no-referrer",
	}
	for header, expected := range want {
		if got := rec.Header().Get(header); got != expected {
			t.Errorf("header %s = %q, want %q", header, got, expected)
		}
	}

	// HSTS must only be sent over TLS; a plain HTTP request must not get it.
	if got := rec.Header().Get("Strict-Transport-Security"); got != "" {
		t.Errorf("Strict-Transport-Security = %q, want empty on non-TLS request", got)
	}
}

// TestCSPHasNoUnsafeInlineOrCDN guards against regressing the CSP tightening
// done to vendor CodeMirror and externalize the playground's inline
// <script>/<style> blocks (see playground/app.js, playground/app.css,
// playground/vendor/codemirror/).
func TestCSPHasNoUnsafeInlineOrCDN(t *testing.T) {
	if strings.Contains(contentSecurityPolicy, "unsafe-inline") {
		t.Errorf("contentSecurityPolicy must not contain 'unsafe-inline': %q", contentSecurityPolicy)
	}
	if strings.Contains(contentSecurityPolicy, "cdnjs.cloudflare.com") {
		t.Errorf("contentSecurityPolicy must not allow cdnjs.cloudflare.com: %q", contentSecurityPolicy)
	}
	if !strings.Contains(contentSecurityPolicy, "wasm-unsafe-eval") {
		t.Errorf("contentSecurityPolicy must keep 'wasm-unsafe-eval' for the WASM runtime: %q", contentSecurityPolicy)
	}
}

func TestAddHeadersSetsHSTSOverTLS(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.TLS = &tls.ConnectionState{}
	rec := httptest.NewRecorder()

	addHeaders(inner, false).ServeHTTP(rec, req)

	if got := rec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Errorf("Strict-Transport-Security = %q, want %q", got, "max-age=31536000")
	}

	// A direct-TLS request must get HSTS regardless of -trust-proxy.
	rec2 := httptest.NewRecorder()
	addHeaders(inner, true).ServeHTTP(rec2, req)
	if got := rec2.Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Errorf("Strict-Transport-Security (trustProxy=true) = %q, want %q", got, "max-age=31536000")
	}
}

func TestAddHeadersTrustProxyHonorsForwardedProto(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	newReq := func() *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Forwarded-Proto", "https")
		return req
	}

	// With -trust-proxy, X-Forwarded-Proto: https must trigger HSTS even
	// though r.TLS is nil (TLS terminated upstream by the proxy).
	rec := httptest.NewRecorder()
	addHeaders(inner, true).ServeHTTP(rec, newReq())
	if got := rec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Errorf("Strict-Transport-Security (trustProxy=true) = %q, want %q", got, "max-age=31536000")
	}

	// Without -trust-proxy, the same header must be ignored.
	rec2 := httptest.NewRecorder()
	addHeaders(inner, false).ServeHTTP(rec2, newReq())
	if got := rec2.Header().Get("Strict-Transport-Security"); got != "" {
		t.Errorf("Strict-Transport-Security (trustProxy=false) = %q, want empty", got)
	}
}

func TestNewServerTimeouts(t *testing.T) {
	srv := newServer("127.0.0.1:0", http.NewServeMux())

	cases := map[string]time.Duration{
		"ReadHeaderTimeout": srv.ReadHeaderTimeout,
		"ReadTimeout":       srv.ReadTimeout,
		"WriteTimeout":      srv.WriteTimeout,
		"IdleTimeout":       srv.IdleTimeout,
	}
	want := map[string]time.Duration{
		"ReadHeaderTimeout": 5 * time.Second,
		"ReadTimeout":       15 * time.Second,
		"WriteTimeout":      30 * time.Second,
		"IdleTimeout":       60 * time.Second,
	}
	for name, got := range cases {
		if got == 0 {
			t.Errorf("%s = 0, want non-zero (Slowloris protection must be set)", name)
		}
		if got != want[name] {
			t.Errorf("%s = %v, want %v", name, got, want[name])
		}
	}
}

func TestAddHeadersWasmContentType(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/calcium.wasm", nil)
	rec := httptest.NewRecorder()

	addHeaders(inner, false).ServeHTTP(rec, req)

	if got := rec.Header().Get("Content-Type"); got != "application/wasm" {
		t.Errorf("Content-Type = %q, want %q", got, "application/wasm")
	}
}
