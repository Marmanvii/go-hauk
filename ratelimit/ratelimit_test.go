package ratelimit

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLimiterAllow(t *testing.T) {
	l := New(2, time.Minute, false, "")
	if !l.Allow("1.2.3.4") || !l.Allow("1.2.3.4") {
		t.Fatal("first two requests should be allowed")
	}
	if l.Allow("1.2.3.4") {
		t.Fatal("third request should be rate limited")
	}
	if !l.Allow("5.6.7.8") {
		t.Fatal("other clients should not be limited")
	}
}

func TestLimiterDisabled(t *testing.T) {
	l := New(0, time.Minute, false, "")
	for i := 0; i < 100; i++ {
		if !l.Allow("1.2.3.4") {
			t.Fatal("limit <= 0 must disable limiting")
		}
	}
}

func TestLimiterRejectsNewAtCapacity(t *testing.T) {
	l := New(1, time.Minute, false, "")
	for i := 0; i < maxEntries; i++ {
		key := fmt.Sprintf("10.%d.%d.%d", (i>>16)&0xff, (i>>8)&0xff, i&0xff)
		if !l.Allow(key) {
			t.Fatalf("unexpected denial while filling table at %d", i)
		}
	}
	if len(l.entries) != maxEntries {
		t.Fatalf("expected full table of %d entries, got %d", maxEntries, len(l.entries))
	}
	if l.Allow("192.0.2.1") {
		t.Fatal("new client should be rejected while the table is full of live entries")
	}
	if len(l.entries) > maxEntries {
		t.Fatalf("table grew past capacity: %d", len(l.entries))
	}
}

func TestClientIPTrustProxyOnlyFromTrustedPeer(t *testing.T) {
	l := New(10, time.Minute, true, "")

	// Public peer: forwarding headers must be ignored (cannot be spoofed).
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "203.0.113.9:4321"
	r.Header.Set("CF-Connecting-IP", "198.51.100.1")
	r.Header.Set("X-Forwarded-For", "198.51.100.2")
	if got := l.clientIP(r); got != "203.0.113.9" {
		t.Fatalf("public peer headers trusted: got %q", got)
	}

	// Loopback proxy with Cloudflare header.
	r = httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:4321"
	r.Header.Set("CF-Connecting-IP", " 198.51.100.1 ")
	r.Header.Set("X-Forwarded-For", "198.51.100.2")
	if got := l.clientIP(r); got != "198.51.100.1" {
		t.Fatalf("expected CF-Connecting-IP, got %q", got)
	}

	// Private proxy (docker bridge/nginx) with X-Forwarded-For.
	r = httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "172.18.0.1:4321"
	r.Header.Set("X-Forwarded-For", "198.51.100.2, 172.18.0.1")
	if got := l.clientIP(r); got != "198.51.100.2" {
		t.Fatalf("expected first X-Forwarded-For IP, got %q", got)
	}

	// trustProxy disabled: headers ignored even from loopback.
	l2 := New(10, time.Minute, false, "")
	r = httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:4321"
	r.Header.Set("CF-Connecting-IP", "198.51.100.1")
	if got := l2.clientIP(r); got != "127.0.0.1" {
		t.Fatalf("trustProxy=false used header: got %q", got)
	}
}

func TestClientIPTrustedProxyCIDRs(t *testing.T) {
	// Cloudflare edge range configured explicitly for direct-to-origin access.
	l := New(10, time.Minute, true, "203.0.113.0/24, 198.51.100.7")
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "203.0.113.9:4321"
	r.Header.Set("CF-Connecting-IP", "198.51.100.1")
	if got := l.clientIP(r); got != "198.51.100.1" {
		t.Fatalf("configured CIDR proxy not trusted: got %q", got)
	}
	r = httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "198.51.100.7:4321"
	r.Header.Set("X-Forwarded-For", "198.51.100.42")
	if got := l.clientIP(r); got != "198.51.100.42" {
		t.Fatalf("configured single-IP proxy not trusted: got %q", got)
	}
	// Peer outside configured ranges is still untrusted.
	r = httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "198.51.100.8:4321"
	r.Header.Set("CF-Connecting-IP", "198.51.100.1")
	if got := l.clientIP(r); got != "198.51.100.8" {
		t.Fatalf("unconfigured public peer trusted: got %q", got)
	}
}
