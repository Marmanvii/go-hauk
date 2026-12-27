# Goshawk

Realtime location sharing server you can run on your own machine. Goshawk is a fork of [parkan/go-hauk](https://github.com/parkan/go-hauk), which is a Go port of [Hauk](https://github.com/bilde2910/Hauk) by bilde2910.

This fork is not affiliated with or endorsed by parkan, bilde2910, or the Hauk project. Changes made here are listed under [Fork changes](#fork-changes). Environment variables keep their `HAUK_*` names and the API stays compatible with existing Hauk clients.

## why

The original PHP implementation works fine but has more overhead. The Go port this fork is based on reports:

- 345x higher throughput (45k vs 133 req/s)
- 36x smaller image (16MB vs 578MB)
- 3x lower memory footprint (8MB vs 25MB idle)
- single static binary, no runtime dependencies
- redis only, no memcached

## usage

Run Goshawk and redis together with docker compose:

```
# generate a password hash
export HAUK_PASSWORD_HASH=$(htpasswd -nbBC 10 "" 'your-password' | tr -d ':\n')

docker compose up -d
```

Or copy `.env.example` to `.env`, fill it in, and run `docker compose up -d`.

### persistence

Share data (sessions, links, locations) lives in redis with a TTL per share
(`HAUK_MAX_DURATION`, default 24h). The bundled redis persists to a named volume
by default, so restarts and redeploys keep active shares alive. Set
`REDIS_PERSIST=off` for memory only mode. It is faster, but every share is lost
on restart.

## config

All config is set through environment variables:

| var | default | description |
|-----|---------|-------------|
| HAUK_LISTEN_ADDR | :8080 | listen address |
| HAUK_PUBLIC_URL | http://localhost:8080/ | public url for share links |
| HAUK_REDIS_ADDR | localhost:6379 | redis address (host:port, redis:// url, or `memory` for the built in store) |
| HAUK_AUTH_METHOD | password | auth method (password, htpasswd, ldap) |
| HAUK_PASSWORD_HASH | | bcrypt hash for password auth |
| HAUK_MAX_DURATION | 86400 | max share lifetime in seconds (redis key TTL) |
| HAUK_RATE_LIMIT_AUTH | 10 | max auth requests per minute per ip |
| HAUK_RATE_LIMIT_ADOPT | 10 | max adopt requests per minute per ip |
| HAUK_TRUST_PROXY | true | trust forwarding headers from trusted proxies |
| HAUK_TRUSTED_PROXIES | | extra trusted proxy IPs or CIDRs, comma separated (loopback and private peers are always trusted) |
| HAUK_ALLOW_LINK_REQ | false | allow user chosen share link IDs |
| HAUK_PASSWORD_HASH_B64 | | base64 encoded bcrypt hash, an alternative to `HAUK_PASSWORD_HASH` |

See `config/config.go` for the full list.

## security fixes from go-hauk

- Adopt authorization: only the share owner can adopt a share into a group. This closes an authorization bypass in the PHP backend.
- Rate limiting on the auth and adopt endpoints, 10 requests per minute per IP by default.

## disclaimer

This is a best effort port of the upstream reference backend. The security
surface has been improved where practical, but no independent audit has been
performed. Risks from the upstream protocol (for example 6 digit group PINs and
view links readable by anyone with the URL) remain. Use at your own discretion.

Some proposed hardening lives at https://github.com/parkan/go-hauk/pull/10/changes,
but validating that it does not break existing clients without conformance tests is nontrivial.

## compatibility

Compatible replacement for the PHP backend. It works with the existing Android app and web frontend.

## license

Apache License 2.0, same as upstream. Upstream copyright and license notices remain in [LICENSE](LICENSE).

## fork changes

This fork tracks `parkan/go-hauk` and adds:

- **In memory store.** Set `HAUK_REDIS_ADDR=memory` to run without Redis. Active shares are lost on restart, as with Hauk and memcached. Expired entries are swept every minute.
- **`HAUK_PASSWORD_HASH_B64`.** Optional base64 encoded bcrypt hash. Use this when Compose would interpolate the `$` characters in `HAUK_PASSWORD_HASH`.
- **`CF-Connecting-IP`.** Preferred over `X-Forwarded-For` for the rate limiter when `HAUK_TRUST_PROXY=true` behind Cloudflare.
- **Container image.** Tests run during the build. The container runs as the unprivileged `hauk` user. A `/healthz` endpoint backs a Docker `HEALTHCHECK` that follows `HAUK_LISTEN_ADDR`.
- **HTTP hardening.** Response headers include a CSP, `nosniff`, `X-Frame-Options`, `Referrer-Policy` and `Permissions-Policy`. API and dynamic responses use `Cache-Control: no-store`. Request bodies are capped at 64 KiB. Server read, write and idle timeouts are set. Shutdown waits for active requests to drain.
- **Rate limiter.** Proxy headers are trusted only from loopback or private peers, or from IPs and CIDRs in `HAUK_TRUSTED_PROXIES`. Live counters stay in place when the table is full, so new clients are rejected instead.
- **Input validation.** NaN and Inf values are rejected for interval, coordinates and timestamps. Custom link IDs are capped at 64 characters. Fetch responses use `application/json`.
- **PIN generation.** Group PINs use `crypto/rand.Int`.
- **Config defaults.** `HAUK_ALLOW_LINK_REQ` defaults to false, matching Hauk. Point storage limits are clamped to at least 1.

Images are published to `ghcr.io/marmanvii/goshawk` on `v*` tags.
