package ratelimit

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const maxEntries = 10000

type entry struct {
	count   int
	resetAt time.Time
}

type Limiter struct {
	mu          sync.Mutex
	entries     map[string]*entry
	limit       int
	window      time.Duration
	lastSweep   time.Time
	trustProxy  bool
	trustedNets []*net.IPNet
}

func New(limit int, window time.Duration, trustProxy bool, trustedProxies string) *Limiter {
	l := &Limiter{
		entries:    make(map[string]*entry),
		limit:      limit,
		window:     window,
		lastSweep:  time.Now(),
		trustProxy: trustProxy,
	}
	// Extra trusted proxy addresses/CIDRs beyond loopback/private peers.
	for _, part := range strings.Split(trustedProxies, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			ip := net.ParseIP(part)
			if ip == nil {
				continue
			}
			if v4 := ip.To4(); v4 != nil {
				l.trustedNets = append(l.trustedNets, &net.IPNet{IP: v4, Mask: net.CIDRMask(32, 32)})
			} else {
				l.trustedNets = append(l.trustedNets, &net.IPNet{IP: ip, Mask: net.CIDRMask(128, 128)})
			}
			continue
		}
		if _, n, err := net.ParseCIDR(part); err == nil {
			l.trustedNets = append(l.trustedNets, n)
		}
	}
	return l
}

// Allow checks if request from key should be allowed
func (l *Limiter) Allow(key string) bool {
	// limit <= 0 means disabled
	if l.limit <= 0 {
		return true
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()

	// cleanup stale entries periodically or when approaching cap
	if time.Since(l.lastSweep) > l.window*2 || len(l.entries) >= maxEntries {
		for k, e := range l.entries {
			if now.After(e.resetAt) {
				delete(l.entries, k)
			}
		}
		l.lastSweep = now
	}

	e, ok := l.entries[key]
	if !ok || now.After(e.resetAt) {
		// new entry - keep live entries intact; reject new keys when full
		if len(l.entries) >= maxEntries {
			return false
		}
		l.entries[key] = &entry{
			count:   1,
			resetAt: now.Add(l.window),
		}
		return true
	}

	// existing entry - always allow through rate limit check
	if e.count >= l.limit {
		return false
	}
	e.count++
	return true
}

// Middleware wraps an http.Handler with rate limiting
func (l *Limiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := l.clientIP(r)
		if !l.Allow(key) {
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// WrapFunc wraps an http.HandlerFunc with rate limiting
func (l *Limiter) WrapFunc(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := l.clientIP(r)
		if !l.Allow(key) {
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next(w, r)
	}
}

func (l *Limiter) clientIP(r *http.Request) string {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")

	// Only trust forwarding headers from a local reverse proxy/tunnel or an
	// explicitly configured proxy address, never from arbitrary peers.
	if l.trustProxy && l.isTrustedProxy(host) {
		// Cloudflare sets CF-Connecting-IP and overwrites client-supplied values.
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
			return cf
		}
		// check X-Forwarded-For (railway, nginx, etc)
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if idx := strings.Index(xff, ","); idx != -1 {
				return strings.TrimSpace(xff[:idx])
			}
			return strings.TrimSpace(xff)
		}
		// check X-Real-IP
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}
	return host
}

// isTrustedProxy reports whether peer is a loopback/private address or matches
// one of the configured HAUK_TRUSTED_PROXIES entries.
func (l *Limiter) isTrustedProxy(peer string) bool {
	ip := net.ParseIP(peer)
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return true
	}
	for _, n := range l.trustedNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
