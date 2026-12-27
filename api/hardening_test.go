package api

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func TestSecurityHeaders(t *testing.T) {
	srv, _ := testServer()

	w := getPath(srv, "/")
	if w.Code != 200 {
		t.Fatalf("root status = %d", w.Code)
	}
	h := w.Header()
	checks := map[string]string{
		"Content-Security-Policy": "",
		"X-Content-Type-Options":  "nosniff",
		"X-Frame-Options":         "DENY",
		"Referrer-Policy":         "strict-origin-when-cross-origin",
		"Permissions-Policy":      "geolocation=(self), camera=(), microphone=()",
		"Cache-Control":           "no-cache",
	}
	for k, want := range checks {
		got := h.Get(k)
		if got == "" {
			t.Errorf("missing header %s", k)
			continue
		}
		if want != "" && got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if !strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Errorf("CSP missing frame-ancestors: %q", h.Get("Content-Security-Policy"))
	}
	if !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Errorf("CSP missing default-src: %q", h.Get("Content-Security-Policy"))
	}

	// API responses must not be cached.
	w = getPath(srv, "/api/fetch.php?id=doesnotexist")
	if w.Code != 404 {
		t.Fatalf("unknown share status = %d", w.Code)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("api Cache-Control = %q, want no-store", got)
	}

	w = getPath(srv, "/dynamic.js.php")
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("dynamic.js.php Cache-Control = %q, want no-store", got)
	}
}

func TestHealthEndpoint(t *testing.T) {
	srv, _ := testServer()
	w := getPath(srv, "/healthz")
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != "OK" {
		t.Fatalf("healthz = %d %q", w.Code, w.Body.String())
	}
}

func TestRejectsNonFiniteInputs(t *testing.T) {
	srv, _ := testServer()

	for _, iv := range []string{"NaN", "Inf", "+Inf", "-Inf"} {
		w := postForm(srv, "/api/create.php", url.Values{
			"dur": {"3600"}, "int": {iv}, "pwd": {"test"},
		})
		if !strings.Contains(w.Body.String(), "Invalid interval!") {
			t.Errorf("interval %s: got %q", iv, w.Body.String())
		}
	}

	w := postForm(srv, "/api/create.php", url.Values{
		"dur": {"3600"}, "int": {"5"}, "pwd": {"test"}, "mod": {"0"},
	})
	lines := strings.Split(strings.TrimSpace(w.Body.String()), "\n")
	if len(lines) < 4 || lines[0] != "OK" {
		t.Fatalf("create failed: %q", w.Body.String())
	}
	sid := lines[1]
	for _, v := range []string{"NaN", "Inf", "-Inf"} {
		w := postForm(srv, "/api/post.php", url.Values{
			"sid": {sid}, "lat": {v}, "lon": {"-70.6693"}, "time": {"1700000000"},
		})
		if !strings.Contains(w.Body.String(), "Invalid location!") {
			t.Errorf("lat %s: got %q", v, w.Body.String())
		}
		w = postForm(srv, "/api/post.php", url.Values{
			"sid": {sid}, "lat": {"-33.4489"}, "lon": {"-70.6693"}, "time": {v},
		})
		if !strings.Contains(w.Body.String(), "Invalid location!") {
			t.Errorf("time %s: got %q", v, w.Body.String())
		}
	}
}

func TestCustomLinkLengthLimit(t *testing.T) {
	srv, _ := testServer()
	long := strings.Repeat("a", maxCustomLinkLength+1)
	w := postForm(srv, "/api/create.php", url.Values{
		"dur": {"3600"}, "int": {"5"}, "pwd": {"test"}, "mod": {"0"}, "lid": {long},
	})
	lines := strings.Split(strings.TrimSpace(w.Body.String()), "\n")
	if len(lines) < 4 || lines[0] != "OK" {
		t.Fatalf("create failed: %q", w.Body.String())
	}
	if lines[3] == long {
		t.Fatal("oversized custom link was accepted")
	}
	if len(lines[3]) > maxCustomLinkLength {
		t.Fatalf("generated link unexpectedly long: %q", lines[3])
	}
}

func TestOversizedBodyRejected(t *testing.T) {
	srv, _ := testServer()
	w := postForm(srv, "/api/create.php", url.Values{
		"dur": {"3600"}, "int": {"5"}, "pwd": {"test"}, "pad": {strings.Repeat("a", maxBodyBytes+1024)},
	})
	if w.Code != 400 {
		t.Fatalf("oversized body status = %d, want 400 (body: %q)", w.Code, w.Body.String())
	}
}

func TestFetchContentTypeJSON(t *testing.T) {
	srv, _ := testServer()
	w := postForm(srv, "/api/create.php", url.Values{
		"dur": {"3600"}, "int": {"5"}, "pwd": {"test"}, "mod": {"0"},
	})
	lines := strings.Split(strings.TrimSpace(w.Body.String()), "\n")
	if len(lines) < 4 {
		t.Fatalf("create failed: %q", w.Body.String())
	}
	w = getPath(srv, "/api/fetch.php?id="+url.QueryEscape(lines[3]))
	if w.Code != 200 {
		t.Fatalf("fetch status = %d", w.Code)
	}
	if got := w.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var payload map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Errorf("fetch body is not JSON: %v", err)
	}
}

func TestBodyLimitLeavesSmallRequestsWorking(t *testing.T) {
	srv, _ := testServer()
	w := postForm(srv, "/api/create.php", url.Values{
		"dur": {"3600"}, "int": {"5"}, "pwd": {"test"},
	})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "OK") {
		t.Fatalf("small request failed: %d %q", w.Code, w.Body.String())
	}
}

