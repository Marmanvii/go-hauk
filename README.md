# go-hauk

[![Deploy on Railway](https://railway.com/button.svg)](https://railway.com/deploy/sysHvT?referralCode=PNe-Vg)

Go port of the [Hauk](https://github.com/bilde2910/Hauk) location sharing backend.

## why

The original PHP implementation works fine but has some overhead. This port provides:

- 345x higher throughput (45k vs 133 req/s)
- 36x smaller image (16MB vs 578MB)
- 3x lower memory footprint (8MB vs 25MB idle)
- single static binary, no runtime dependencies
- redis only (no memcached)

## usage

run go-hauk and redis together with docker compose:

```
# generate a password hash
export HAUK_PASSWORD_HASH=$(htpasswd -nbBC 10 "" 'your-password' | tr -d ':\n')

docker compose up -d
```

or copy `.env.example` to `.env`, fill it in, and `docker compose up -d`.

### persistence

share data (sessions, links, locations) lives in redis with a per-share TTL
(`HAUK_MAX_DURATION`, default 24h). the bundled redis persists to a named volume
by default, so restarts and redeploys keep active shares alive. set
`REDIS_PERSIST=off` for in-memory only -- faster, but every share is lost on
restart.

### deploy on railway

use the **Deploy on Railway** button above.

## config

all config via environment variables:

| var | default | description |
|-----|---------|-------------|
| HAUK_LISTEN_ADDR | :8080 | listen address |
| HAUK_PUBLIC_URL | http://localhost:8080/ | public url for share links |
| HAUK_REDIS_ADDR | localhost:6379 | redis address (host:port, redis:// url, or `memory` for the built-in in-memory store) |
| HAUK_AUTH_METHOD | password | auth method (password, htpasswd, ldap) |
| HAUK_PASSWORD_HASH | | bcrypt hash for password auth |
| HAUK_MAX_DURATION | 86400 | max share lifetime in seconds (redis key TTL) |
| HAUK_RATE_LIMIT_AUTH | 10 | max auth requests per minute per ip |
| HAUK_RATE_LIMIT_ADOPT | 10 | max adopt requests per minute per ip |
| HAUK_TRUST_PROXY | true | trust forwarding headers from trusted proxies |
| HAUK_TRUSTED_PROXIES | | comma-separated extra trusted proxy IPs/CIDRs (loopback/private peers are always trusted) |
| HAUK_ALLOW_LINK_REQ | false | allow user-chosen share link IDs |
| HAUK_PASSWORD_HASH_B64 | | base64-encoded bcrypt hash (alternative to `HAUK_PASSWORD_HASH`) |

see `config/config.go` for full list.

## security improvements over upstream

- adopt authorization: only share owner can adopt into groups (fixes CVE-like auth bypass in upstream)
- built-in rate limiting on auth and adopt endpoints (configurable, default 10 req/min/ip)

## disclaimer

this is a best-effort port of the upstream reference backend. the security
surface has been mitigated where practical, but no third-party audit has been
performed, and risks inherent in the upstream protocol (e.g. 6-digit group pins,
view links readable by anyone with the url) are carried forward. use at your own
discretion.

some proposed hardening lives under https://github.com/parkan/go-hauk/pull/10/changes
however validating this not breaking things without conformance tests is nontrivial

## compatibility

drop-in replacement for the php backend. works with the existing android app and web frontend.

## license

same as upstream (apache 2.0).

## fork changes (Marmanvii)

This fork tracks `parkan/go-hauk` and adds:

- **in-memory store** — set `HAUK_REDIS_ADDR=memory` to run without Redis
  (shares reset on restart, same as Hauk's memcached); expired entries are
  swept every minute.
- **`HAUK_PASSWORD_HASH_B64`** — optional base64-encoded bcrypt hash, avoids
  compose interpolating the `$` in the hash.
- **`CF-Connecting-IP`** — preferred over `X-Forwarded-For` for the rate
  limiter when `HAUK_TRUST_PROXY=true` behind Cloudflare.
- **hardened image** — tests run during build, container runs as non-root
  `hauk` user, and a `/healthz` endpoint backs a Docker `HEALTHCHECK`.
- **HTTP hardening** — response security headers (CSP with `frame-ancestors
  'none'`, `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`,
  `Permissions-Policy: geolocation=(self), camera=(), microphone=()`),
  `Cache-Control: no-store` on API/dynamic responses, 64 KiB request-body cap,
  server read/write/idle timeouts, and graceful shutdown that waits for
  in-flight requests to drain.
- **rate limiter** — trusts proxy headers only from loopback/private peers or
  extra `HAUK_TRUSTED_PROXIES` IPs/CIDRs (forwarding headers cannot be spoofed
  directly), and keeps live client entries intact when the table is full.
- **input validation** — rejects NaN/Inf values for interval, coordinates and
  timestamps, caps custom link IDs at 64 characters, and fixes the fetch
  response `Content-Type` to `application/json`.
- **unbiased PIN generation** — group PINs use `crypto/rand.Int`.
- **config** — `HAUK_ALLOW_LINK_REQ` defaults to false (matching Hauk), and
  point-storage limits are clamped to at least 1.

Images: `ghcr.io/marmanvii/go-hauk:<tag>` (published by the release workflow on
`v*` tags).
