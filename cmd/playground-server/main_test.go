package main

import "testing"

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
