// Package main provides a simple HTTP server for the Calcium Web Playground.
// It serves files from the playground/ directory and sets the correct
// Content-Type and COOP/COEP headers required for SharedArrayBuffer (used by
// some Go WASM runtimes).
//
// Usage:
//
//	go run ./cmd/playground-server/
//
// Then open http://127.0.0.1:8080 in your browser.
// To accept connections from other hosts (e.g. behind a reverse proxy in a
// container), pass -addr explicitly, e.g. -addr :8080 or -addr 0.0.0.0:8080.
//
// # Deploying behind a TLS-terminating reverse proxy
//
// This process never terminates TLS itself in that deployment shape, so
// Go's http.Request.TLS is always nil and the Strict-Transport-Security
// (HSTS) header described below is not sent by this process's own
// r.TLS check. Either:
//
//   - have the reverse proxy (nginx, Caddy, a cloud load balancer, etc.)
//     add the Strict-Transport-Security header itself, or
//   - pass -trust-proxy to this binary, and ensure the proxy sets
//     X-Forwarded-Proto: https on requests it forwards (and strips/
//     overwrites any such header set by the client) so this process can
//     add HSTS itself. Only enable -trust-proxy when the proxy in front
//     of this process is trusted to set X-Forwarded-Proto correctly -
//     otherwise a client could spoof that header and trigger HSTS when
//     it shouldn't apply.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// defaultAddr is localhost-only: bind wider explicitly via -addr, e.g. "-addr :8080"
// or "-addr 0.0.0.0:8080", for deployments behind a reverse proxy/container.
const defaultAddr = "127.0.0.1:8080"

// isWildcardAddr reports whether addr listens on all network interfaces
// (an empty host, "0.0.0.0", or "::").
func isWildcardAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	return host == "" || host == "0.0.0.0" || host == "::"
}

// displayAddr turns a listen address into a browsable host:port, substituting
// localhost for an empty/wildcard host (e.g. ":8080" -> "localhost:8080").
func displayAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "localhost" + addr
	}
	return addr
}

func main() {
	addr := flag.String("addr", defaultAddr, "HTTP listen address")
	dir := flag.String("dir", "playground", "Directory to serve (default: playground/)")
	trustProxy := flag.Bool("trust-proxy", false, "Also send Strict-Transport-Security when X-Forwarded-Proto is https. "+
		"Only enable this when the reverse proxy in front of this process is trusted to set that header correctly; "+
		"otherwise a client could spoof it.")
	flag.Parse()

	if isWildcardAddr(*addr) {
		log.Printf("WARNING: listening on all network interfaces (%s); anyone on this network can reach the playground server", *addr)
	}

	// Resolve the playground directory relative to the binary location or cwd.
	playgroundDir := *dir
	if !filepath.IsAbs(playgroundDir) {
		cwd, err := os.Getwd()
		if err != nil {
			log.Fatalf("cannot determine working directory: %v", err)
		}
		playgroundDir = filepath.Join(cwd, playgroundDir)
	}

	if _, err := os.Stat(playgroundDir); os.IsNotExist(err) {
		log.Fatalf("playground directory not found: %s", playgroundDir)
	}

	mux := http.NewServeMux()
	mux.Handle("/", addHeaders(http.FileServer(http.Dir(playgroundDir)), *trustProxy))

	fmt.Printf("Calcium Playground server listening on http://%s\n", displayAddr(*addr))
	fmt.Printf("Serving files from: %s\n", playgroundDir)
	fmt.Println()
	fmt.Println("To build the WASM runtime first, run:")
	fmt.Println("  GOOS=js GOARCH=wasm go build -o playground/calcium.wasm ./cmd/playground-wasm/")
	fmt.Println()
	fmt.Println("Also copy wasm_exec.js from the Go installation:")
	fmt.Println("  cp $(go env GOROOT)/misc/wasm/wasm_exec.js playground/")
	fmt.Println()

	srv := newServer(*addr, mux)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

// newServer builds the HTTP server with timeouts set to guard against
// Slowloris-style resource exhaustion (clients holding connections open
// without ever finishing a request).
func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

// contentSecurityPolicy allows the playground's own assets plus the CDN it
// loads CodeMirror from, and the inline <script>/<style> blocks in
// playground/index.html; 'wasm-unsafe-eval' is required to run the compiled
// WASM runtime.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval' https://cdnjs.cloudflare.com; " +
	"style-src 'self' 'unsafe-inline' https://cdnjs.cloudflare.com; " +
	"object-src 'none'; frame-ancestors 'none'; base-uri 'none'"

// addHeaders wraps a handler to add the necessary HTTP headers for WASM and
// baseline security hardening. When trustProxy is true, HSTS is also sent
// for requests with X-Forwarded-Proto: https, for deployments behind a
// TLS-terminating reverse proxy that sets that header correctly (see the
// package comment above for the spoofing caveat).
func addHeaders(h http.Handler, trustProxy bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Required for SharedArrayBuffer in modern browsers.
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")

		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.TLS != nil || (trustProxy && r.Header.Get("X-Forwarded-Proto") == "https") {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}

		// Set correct MIME type for WASM.
		if filepath.Ext(r.URL.Path) == ".wasm" {
			w.Header().Set("Content-Type", "application/wasm")
		}

		h.ServeHTTP(w, r)
	})
}
